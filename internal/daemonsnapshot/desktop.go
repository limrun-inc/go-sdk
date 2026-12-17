package daemonsnapshot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/limrun-inc/go-sdk/internal/direct"
)

// DesktopRequest is the body of a macOS or Windows instance's POST /snapshot.
type DesktopRequest struct {
	Key           string   `json:"key,omitempty"`
	RestoreKeys   []string `json:"restoreKeys,omitempty"`
	EncryptionKey string   `json:"encryptionKey,omitempty"`
	ExcludePaths  []string `json:"excludePaths,omitempty"`
}

// DesktopProgress is a restore's progress, as a macOS or Windows instance
// reports it.
type DesktopProgress struct {
	// Phase is one of "resolving", "downloading", "extracting", "restored",
	// "skipped" or "failed". New values may be added over time. A request with
	// neither Key nor RestoreKeys, to an instance that restores no keys of its
	// own, restores nothing and reports the save the instance runs when it
	// terminates instead: Phase is then the save's, such as "idle".
	Phase string `json:"phase"`
	// Key is the asset name the restore matched.
	Key string `json:"key,omitempty"`
	// MatchKind is "exact_hit" or "prefix_hit".
	MatchKind string `json:"matchKind,omitempty"`
	// Source tells whether the bytes came through the regional accelerator
	// ("tag") or straight from storage ("direct").
	Source     string `json:"source,omitempty"`
	TotalBytes int64  `json:"totalBytes,omitempty"`
	DoneBytes  int64  `json:"doneBytes,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Message    string `json:"message,omitempty"`
}

// desktopReport is the status a macOS or Windows instance answers POST and
// GET /snapshot with.
type desktopReport struct {
	Restore struct {
		Phase     string `json:"phase"`
		Key       string `json:"key"`
		MatchKind string `json:"matchKind"`
		Source    string `json:"source"`
		Bytes     int64  `json:"bytes"`
		DoneBytes int64  `json:"doneBytes"`
		Reason    string `json:"reason"`
		Message   string `json:"message"`
	} `json:"restore"`
	Save struct {
		Phase   string `json:"phase"`
		Key     string `json:"key"`
		Reason  string `json:"reason"`
		Message string `json:"message"`
	} `json:"save"`
}

// progress returns the report in the shape signaling's progress events have. A
// request for no restore reports the save, as signaling does.
func (r desktopReport) progress(restores bool) DesktopProgress {
	if !restores {
		return DesktopProgress{Phase: r.Save.Phase, Key: r.Save.Key, Reason: r.Save.Reason, Message: r.Save.Message}
	}
	return DesktopProgress{
		Phase:      r.Restore.Phase,
		Key:        r.Restore.Key,
		MatchKind:  r.Restore.MatchKind,
		Source:     r.Restore.Source,
		TotalBytes: r.Restore.Bytes,
		DoneBytes:  r.Restore.DoneBytes,
		Reason:     r.Restore.Reason,
		Message:    r.Restore.Message,
	}
}

func isRestoreTerminal(phase string) bool {
	switch phase {
	case "disabled", "restored", "skipped", "failed":
		return true
	}
	return false
}

// RestoreDesktop sends the request with POST /snapshot and follows the status
// stream until the restore ends or timeout passes, calling onProgress once per
// distinct state. It returns ErrUnavailable when the instance has no POST
// /snapshot.
func RestoreDesktop(ctx context.Context, c direct.Client, request DesktopRequest, onProgress func(DesktopProgress), timeout time.Duration) (*DesktopProgress, error) {
	// A request that names no key leaves the choice to the instance, which restores the keys it
	// was created with.
	named := len(request.RestoreKeys) > 0 || request.Key != ""
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var last *DesktopProgress
	err := Follow(waitCtx, c, request, func(report desktopReport) bool {
		// An instance that leaves its restore disabled predates the keys of a create, and reports
		// the save, as signaling does.
		restores := named || report.Restore.Phase != "disabled"
		current := report.progress(restores)
		if (last == nil || *last != current) && onProgress != nil {
			onProgress(current)
		}
		last = &current
		return !restores || isRestoreTerminal(report.Restore.Phase)
	})
	if err != nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		message := fmt.Sprintf("timed out after %.0fs waiting for the disk snapshot restore to finish", timeout.Seconds())
		if last != nil {
			message += " (last phase: " + last.Phase + ")"
		}
		return last, errors.New(message)
	}
	return last, err
}
