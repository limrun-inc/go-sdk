package build

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/limrun-inc/go-sdk/internal/daemonsnapshot"
)

// GradleSnapshotConfigState is the snapshot configuration an instance reports back.
type GradleSnapshotConfigState struct {
	Key         string   `json:"key,omitempty"`
	RestoreKeys []string `json:"restoreKeys,omitempty"`
}

type GradleSnapshotSkippedKey struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

// GradleSnapshotRestoreStatus is how far a restore got. "disabled" and "skipped" are not
// failures: the instance builds cold, which is perfectly usable. Only "failed" means the
// workspace was supposed to be warm and something broke.
type GradleSnapshotRestoreStatus struct {
	// Any of "disabled", "pending", "downloading", "extracting", "restored", "skipped", "failed".
	Phase   string `json:"phase"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Snapshot key the instance restores from.
	MatchedKey string `json:"matchedKey,omitempty"`
	// Any of "exact_hit", "prefix_hit".
	MatchKind   string                     `json:"matchKind,omitempty"`
	SkippedKeys []GradleSnapshotSkippedKey `json:"skippedKeys,omitempty"`
	// Whether the bytes came through the regional accelerator ("tag") or directly from object
	// storage ("direct").
	Source string `json:"source,omitempty"`
	Bytes  *int64 `json:"bytes,omitempty"`
	// How much of the archive the running download has read. Only the instance's own report has
	// it, so RestoreSnapshot shows it and GetSnapshot does not.
	DoneBytes         *int64 `json:"doneBytes,omitempty"`
	UncompressedBytes *int64 `json:"uncompressedBytes,omitempty"`
	StartedAt         string `json:"startedAt,omitempty"`
	FinishedAt        string `json:"finishedAt,omitempty"`
}

// GradleSnapshotSaveStatus is how far the save at termination got.
type GradleSnapshotSaveStatus struct {
	// Any of "disabled", "idle", "requested", "quiescing", "archiving", "uploading",
	// "published", "skipped", "failed", "timed_out".
	Phase   string `json:"phase"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Snapshot key the save publishes under.
	Key               string `json:"key,omitempty"`
	Bytes             *int64 `json:"bytes,omitempty"`
	UncompressedBytes *int64 `json:"uncompressedBytes,omitempty"`
	RequestedAt       string `json:"requestedAt,omitempty"`
	StartedAt         string `json:"startedAt,omitempty"`
	FinishedAt        string `json:"finishedAt,omitempty"`
}

type GradleInstanceSnapshot struct {
	Config  *GradleSnapshotConfigState  `json:"config,omitempty"`
	Restore GradleSnapshotRestoreStatus `json:"restore"`
	Save    GradleSnapshotSaveStatus    `json:"save"`
}

func IsGradleRestoreTerminal(phase string) bool {
	switch phase {
	case "disabled", "restored", "skipped", "failed":
		return true
	}
	return false
}

func IsGradleSaveTerminal(phase string) bool {
	switch phase {
	case "disabled", "published", "skipped", "failed", "timed_out":
		return true
	}
	return false
}

type GradleSnapshotTimeoutError struct {
	Side     string
	Timeout  time.Duration
	Snapshot *GradleInstanceSnapshot
}

func (e *GradleSnapshotTimeoutError) Error() string {
	return fmt.Sprintf("timed out after %.0fs waiting for the disk snapshot %s to finish", e.Timeout.Seconds(), e.Side)
}

// ErrGradleSnapshotRequestUnavailable means the instance answered RestoreSnapshot with 404: its
// image predates snapshot requests, or the instance no longer exists.
var ErrGradleSnapshotRequestUnavailable = daemonsnapshot.ErrUnavailable

// GradleSnapshotRestoreOptions is what RestoreSnapshot tells the instance, and how to watch the
// restore it starts. The keys and the encryption key live only in the instance's memory, never on
// its spec, so the instance's role must allow them: read on each restore key's asset name, and
// create, upload and update on Key's. The asset name of snapshot key k is "shared/k".
type GradleSnapshotRestoreOptions struct {
	// Save under this key at termination. Set once. Defaults to restoring this key too.
	Key string `json:"key,omitempty"`
	// Restore in order, trying an exact match then the newest literal-prefix match for each entry.
	RestoreKeys []string `json:"restoreKeys,omitempty"`
	// A base64 AES-256 key, 32 random bytes, that encrypts the save and decrypts the restore.
	// Limrun stores no copy, so a lost key makes the snapshot unreadable. Generate one with
	// `openssl rand -base64 32`.
	EncryptionKey string `json:"encryptionKey,omitempty"`
	// Called once per distinct restore state, including the state the request answers with, and
	// again as the download progresses.
	OnUpdate func(GradleInstanceSnapshot) `json:"-"`
	// How long to wait for the restore to end. The instance bounds it at fifteen minutes; the
	// default is twenty.
	Timeout time.Duration `json:"-"`
}

// gradleSnapshotReport is the build daemon's own snapshot report: its restore names the key it
// matched Key.
type gradleSnapshotReport struct {
	Restore struct {
		GradleSnapshotRestoreStatus
		Key string `json:"key,omitempty"`
	} `json:"restore"`
	Save GradleSnapshotSaveStatus `json:"save"`
}

func (r gradleSnapshotReport) snapshot() GradleInstanceSnapshot {
	restore := r.Restore.GradleSnapshotRestoreStatus
	// Older images report one phase for download and extraction, which GetSnapshot calls
	// downloading.
	if restore.Phase == "restoring" {
		restore.Phase = "downloading"
	}
	if r.Restore.Key != "" {
		restore.MatchedKey = r.Restore.Key
	}
	return GradleInstanceSnapshot{Restore: restore, Save: r.Save}
}

// RestoreSnapshot tells the instance its disk snapshot keys and encryption key, and waits for the
// restore they start to end. It returns the last state, whose restore phase is terminal. An
// instance whose image predates snapshot requests answers ErrGradleSnapshotRequestUnavailable.
func (c *GradleClient) RestoreSnapshot(ctx context.Context, opts GradleSnapshotRestoreOptions) (*GradleInstanceSnapshot, error) {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 20 * time.Minute
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var last *GradleInstanceSnapshot
	reported := ""
	err := daemonsnapshot.Follow(waitCtx, c.http, opts, func(report gradleSnapshotReport) bool {
		current := report.snapshot()
		last = &current
		seen := current.Restore.Phase + "/" + current.Restore.Reason + "/"
		if current.Restore.DoneBytes != nil {
			seen += fmt.Sprint(*current.Restore.DoneBytes)
		}
		if seen != reported {
			reported = seen
			if opts.OnUpdate != nil {
				opts.OnUpdate(current)
			}
		}
		return IsGradleRestoreTerminal(current.Restore.Phase)
	})
	if err != nil {
		if errors.Is(waitCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return last, &GradleSnapshotTimeoutError{Side: "restore", Timeout: timeout, Snapshot: last}
		}
		return last, err
	}
	return last, nil
}
