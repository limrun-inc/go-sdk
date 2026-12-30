package build

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/limrun-inc/go-sdk/internal/daemonsnapshot"
)

// XcodeSnapshotRestoreStatus is how far an Xcode sandbox's restore got, in the words
// XcodeInstances.GetCache uses. "disabled" and "skipped" are not failures: the sandbox builds cold.
// RestoreSnapshot reports "disabled" when nothing matched the snapshot keys at creation, where
// GetCache reports "skipped" and the reason.
type XcodeSnapshotRestoreStatus struct {
	// Any of "disabled", "pending", "placing", "downloading", "materializing", "restored",
	// "skipped", "failed".
	Phase string `json:"phase"`
	// For "failed", "key_missing" when the snapshot is encrypted and the sandbox holds no key, and
	// "key_mismatch" when the key is a different one.
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Snapshot key the sandbox restores from.
	MatchedKey string `json:"matchedKey,omitempty"`
	// Any of "exact_hit", "prefix_hit".
	MatchKind string `json:"matchKind,omitempty"`
	// Whether the bytes came through the regional accelerator ("tag") or directly from object
	// storage ("tigris").
	Source            string `json:"source,omitempty"`
	Bytes             *int64 `json:"bytes,omitempty"`
	UncompressedBytes *int64 `json:"uncompressedBytes,omitempty"`
	StartedAt         string `json:"startedAt,omitempty"`
	FinishedAt        string `json:"finishedAt,omitempty"`
}

// XcodeSnapshotSaveStatus is how far the save at termination got.
type XcodeSnapshotSaveStatus struct {
	// Any of "disabled", "idle", "quiescing", "archiving", "uploading", "published", "skipped",
	// "failed", "timed_out".
	Phase   string `json:"phase"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Snapshot key the save publishes under.
	SnapshotKey       string `json:"snapshotKey,omitempty"`
	Bytes             *int64 `json:"bytes,omitempty"`
	UncompressedBytes *int64 `json:"uncompressedBytes,omitempty"`
	StartedAt         string `json:"startedAt,omitempty"`
	FinishedAt        string `json:"finishedAt,omitempty"`
}

type XcodeInstanceSnapshot struct {
	Restore XcodeSnapshotRestoreStatus `json:"restore"`
	Save    XcodeSnapshotSaveStatus    `json:"save"`
}

type XcodeSnapshotTimeoutError struct {
	Timeout  time.Duration
	Snapshot *XcodeInstanceSnapshot
}

func (e *XcodeSnapshotTimeoutError) Error() string {
	return fmt.Sprintf("timed out after %.0fs waiting for the disk snapshot restore to finish", e.Timeout.Seconds())
}

// ErrXcodeSnapshotRequestUnavailable means the sandbox answered RestoreSnapshot with 404 or 405:
// its image predates encrypted Xcode snapshots, or the sandbox no longer exists.
var ErrXcodeSnapshotRequestUnavailable = daemonsnapshot.ErrUnavailable

// XcodeSnapshotRestoreOptions gives an Xcode sandbox the key of its encrypted disk snapshot. The
// snapshot keys stay the ones the sandbox was created with in spec.cache.
type XcodeSnapshotRestoreOptions struct {
	// A base64 AES-256 key, 32 random bytes, that encrypts the save and decrypts the restore.
	// Limrun stores no copy, so a lost key makes the snapshot unreadable. Generate one with
	// `openssl rand -base64 32`.
	EncryptionKey string `json:"encryptionKey"`
	// Called once per distinct restore state, including the state the request answers with.
	OnUpdate func(XcodeInstanceSnapshot) `json:"-"`
	// How long to wait for the restore to end. The sandbox bounds it at fifteen minutes; the
	// default is twenty.
	Timeout time.Duration `json:"-"`
}

// xcodeSnapshotReport is the build daemon's own snapshot report, which names some phases,
// reasons and sources differently from GetCache.
type xcodeSnapshotReport struct {
	Restore struct {
		Phase             string `json:"phase"`
		Reason            string `json:"reason"`
		Message           string `json:"message"`
		Key               string `json:"key"`
		MatchKind         string `json:"matchKind"`
		Source            string `json:"source"`
		Bytes             *int64 `json:"bytes"`
		UncompressedBytes *int64 `json:"uncompressedBytes"`
		StartedAt         string `json:"startedAt"`
		FinishedAt        string `json:"finishedAt"`
	} `json:"restore"`
	Save struct {
		Phase             string `json:"phase"`
		Reason            string `json:"reason"`
		Message           string `json:"message"`
		Key               string `json:"key"`
		Bytes             *int64 `json:"bytes"`
		UncompressedBytes *int64 `json:"uncompressedBytes"`
		StartedAt         string `json:"startedAt"`
		FinishedAt        string `json:"finishedAt"`
	} `json:"save"`
}

// Director renames the same values when it mirrors the report onto the instance.
var (
	xcodeDaemonRestorePhases = map[string]string{"restoring": "placing", "extracting": "materializing"}
	xcodeDaemonReasons       = map[string]string{"compat_mismatch": "xcode_version_mismatch", "save_deadline": "publish_deadline"}
)

func renamed(names map[string]string, value string) string {
	if name, ok := names[value]; ok {
		return name
	}
	return value
}

func (r xcodeSnapshotReport) snapshot() XcodeInstanceSnapshot {
	restore, save := r.Restore, r.Save
	source := restore.Source
	if source == "direct" {
		source = "tigris"
	}
	savePhase := save.Phase
	if savePhase == "requested" {
		savePhase = "quiescing"
	}
	return XcodeInstanceSnapshot{
		Restore: XcodeSnapshotRestoreStatus{
			Phase:             renamed(xcodeDaemonRestorePhases, restore.Phase),
			Reason:            renamed(xcodeDaemonReasons, restore.Reason),
			Message:           restore.Message,
			MatchedKey:        restore.Key,
			MatchKind:         restore.MatchKind,
			Source:            source,
			Bytes:             restore.Bytes,
			UncompressedBytes: restore.UncompressedBytes,
			StartedAt:         restore.StartedAt,
			FinishedAt:        restore.FinishedAt,
		},
		Save: XcodeSnapshotSaveStatus{
			Phase:             savePhase,
			Reason:            renamed(xcodeDaemonReasons, save.Reason),
			Message:           save.Message,
			SnapshotKey:       save.Key,
			Bytes:             save.Bytes,
			UncompressedBytes: save.UncompressedBytes,
			StartedAt:         save.StartedAt,
			FinishedAt:        save.FinishedAt,
		},
	}
}

// RestoreSnapshot gives the sandbox the key of its encrypted disk snapshot and waits for the
// restore to end. Call it right after the create, before any sync, build or Xcode selection: a
// restore that failed for want of the key runs again with it only while the sandbox is unused.
// The sandbox then encrypts the snapshot it saves. It returns the last state, whose restore phase
// is terminal. A sandbox whose image predates encrypted Xcode snapshots answers
// ErrXcodeSnapshotRequestUnavailable.
func (c *XcodeClient) RestoreSnapshot(ctx context.Context, opts XcodeSnapshotRestoreOptions) (*XcodeInstanceSnapshot, error) {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 20 * time.Minute
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var last *XcodeInstanceSnapshot
	reported := ""
	err := daemonsnapshot.Follow(waitCtx, c.http, opts, func(report xcodeSnapshotReport) bool {
		current := report.snapshot()
		last = &current
		if seen := current.Restore.Phase + "/" + current.Restore.Reason; seen != reported {
			reported = seen
			if opts.OnUpdate != nil {
				opts.OnUpdate(current)
			}
		}
		switch current.Restore.Phase {
		case "disabled", "unsupported", "restored", "skipped", "failed":
			return true
		}
		return false
	})
	if err != nil {
		if errors.Is(waitCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return last, &XcodeSnapshotTimeoutError{Timeout: timeout, Snapshot: last}
		}
		return last, err
	}
	return last, nil
}
