package ios

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/limrun-inc/go-sdk/internal/daemonsnapshot"
	"github.com/limrun-inc/go-sdk/internal/direct"
)

// RestoreSnapshotOptions is what RestoreSnapshot tells the simulator, and how
// to watch the restore it starts. The key and the encryption key live only in
// the simulator's memory, never on the instance's spec, so the instance's role
// must allow the key: read on its asset name, and create, upload and update to
// save it. The asset name of snapshot key k is "shared/k". Create the instance
// without Spec.Snapshot to use it.
type RestoreSnapshotOptions struct {
	// Key is restored now and saved back to when the instance terminates. It
	// is set once.
	Key string
	// EncryptionKey is a base64 AES-256 key, 32 random bytes, that encrypts the
	// save and decrypts the restore. Limrun stores no copy, so a lost key makes
	// the snapshot unreadable. Generate one with `openssl rand -base64 32`.
	EncryptionKey string
	// OnUpdate is called once per distinct restore state, including the state
	// the request answers with.
	OnUpdate func(SnapshotRequestStatus)
	// Timeout bounds the wait for the restore to end. It defaults to twenty
	// minutes.
	Timeout time.Duration
}

// SnapshotRequestStatus is the simulator's own report of a snapshot request,
// as POST and GET /snapshot answer it.
type SnapshotRequestStatus struct {
	Restore SnapshotRequestRestoreStatus `json:"restore"`
	Save    SnapshotRequestSaveStatus    `json:"save"`
}

// SnapshotRequestRestoreStatus is how far a requested restore got.
type SnapshotRequestRestoreStatus struct {
	// "skipped" found nothing under the key, so the simulator starts clean and
	// the save creates the snapshot. "failed" with Reason "key_missing" or
	// "key_mismatch" may be retried with another encryption key; until one
	// opens the snapshot, the instance does not save.
	//
	// Any of "disabled", "downloading", "restored", "skipped", "failed".
	Phase   string `json:"phase"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Key is the key the request named.
	Key string `json:"key,omitempty"`
	// Bytes is the downloaded archive's size.
	Bytes      *int64 `json:"bytes,omitempty"`
	StartedAt  string `json:"startedAt,omitempty"`
	FinishedAt string `json:"finishedAt,omitempty"`
	DurationMs *int64 `json:"durationMs,omitempty"`
}

// SnapshotRequestSaveStatus is how far the save got. It runs while the
// instance terminates.
type SnapshotRequestSaveStatus struct {
	// Any of "disabled", "idle", "archiving", "uploading", "published",
	// "skipped", "failed".
	Phase      string `json:"phase"`
	Reason     string `json:"reason,omitempty"`
	Message    string `json:"message,omitempty"`
	Key        string `json:"key,omitempty"`
	Bytes      *int64 `json:"bytes,omitempty"`
	StartedAt  string `json:"startedAt,omitempty"`
	FinishedAt string `json:"finishedAt,omitempty"`
}

// ErrSnapshotRequestUnavailable means the simulator answered the snapshot
// request with 404: its image may predate snapshot requests. Nothing was
// restored, and the instance is not gone.
var ErrSnapshotRequestUnavailable = errors.New("simulator snapshot requests are unavailable; this instance may predate them")

// SnapshotTimeoutError means the restore did not end within Timeout. Snapshot
// is the last state seen, if any.
type SnapshotTimeoutError struct {
	Timeout  time.Duration
	Snapshot *SnapshotRequestStatus
}

func (e *SnapshotTimeoutError) Error() string {
	message := fmt.Sprintf("timed out after %.0fs waiting for the simulator snapshot restore to finish", e.Timeout.Seconds())
	if e.Snapshot != nil {
		message += " (last phase: " + e.Snapshot.Restore.Phase + ")"
	}
	return message
}

// snapshotRequest is the body of POST /snapshot. It holds the encryption key,
// so nothing logs it or puts it in an error.
type snapshotRequest struct {
	Key           string `json:"key,omitempty"`
	EncryptionKey string `json:"encryptionKey,omitempty"`
}

// RestoreSnapshot gives the simulator its snapshot key and encryption key,
// restores, and returns the restore's final state. Call it once the instance is
// ready and before changing anything on the simulator. Asking again with the
// same key answers with the restore that already ran; another key is refused
// with HTTP 409. A restore that failed for its encryption key may be retried
// with another one.
//
// It returns ErrSnapshotRequestUnavailable when the instance's image predates
// snapshot requests, and *SnapshotTimeoutError with the last state when the
// restore outlasts Timeout.
func (c *Client) RestoreSnapshot(ctx context.Context, opts RestoreSnapshotOptions) (*SnapshotRequestStatus, error) {
	timeout := cmp.Or(opts.Timeout, 20*time.Minute)
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	daemon := direct.Client{URL: c.apiURL, Token: c.token, HTTPClient: c.httpClient}
	request := snapshotRequest{Key: opts.Key, EncryptionKey: opts.EncryptionKey}
	var last *SnapshotRequestStatus
	reported := ""
	err := daemonsnapshot.Follow(waitCtx, daemon, request, func(status SnapshotRequestStatus) bool {
		last = &status
		if seen := status.Restore.Phase + "/" + status.Restore.Reason; seen != reported {
			reported = seen
			if opts.OnUpdate != nil {
				opts.OnUpdate(status)
			}
		}
		switch status.Restore.Phase {
		case "disabled", "restored", "skipped", "failed":
			return true
		}
		return false
	})
	switch {
	case errors.Is(err, daemonsnapshot.ErrUnavailable):
		return nil, ErrSnapshotRequestUnavailable
	case err != nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil:
		return last, &SnapshotTimeoutError{Timeout: timeout, Snapshot: last}
	}
	return last, err
}
