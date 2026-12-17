package windows

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/limrun-inc/go-sdk/internal/daemonsnapshot"
)

// RestoreSnapshotOptions configures RestoreSnapshot.
type RestoreSnapshotOptions struct {
	// Key is the asset name the instance saves its changes under when it
	// terminates. It is set once, and defaults to the key of the Snapshot the
	// instance was created with.
	Key string
	// RestoreKeys are asset names, or name prefixes, to restore from, in order.
	// They default to Key, then to the restore keys of the Snapshot the
	// instance was created with.
	RestoreKeys []string
	// EncryptionKey is a base64 AES-256 key, 32 random bytes, that encrypts the
	// save and decrypts the restore. Limrun stores no copy, so a lost key makes
	// the snapshot unreadable. Generate one with `openssl rand -base64 32`.
	EncryptionKey string
	// ExcludePaths are guest paths the save under Key leaves out, each with
	// everything under it, such as build output or secrets. A path is absolute
	// on C:, such as C:\work\build, or relative to the logged-on user's profile
	// folder, written with or without a leading ~. A segment may use *, ? and
	// [...], and a ** segment matches any number of folders, as in
	// ~\**\node_modules. Matching ignores case. Up to 100. They need Key and are
	// fixed with it.
	ExcludePaths []string
	// OnProgress is called once per distinct state, and again as the download
	// progresses.
	OnProgress func(SnapshotProgress)
	// Timeout bounds the wait for the restore to end. It defaults to thirty-five
	// minutes, past the instance's own thirty-minute bound.
	Timeout time.Duration
}

// SnapshotProgress is a restore's progress, as the instance reports it.
type SnapshotProgress = daemonsnapshot.DesktopProgress

// ErrSnapshotsUnavailable means the instance answered the snapshot request with
// 404: its image keeps no disk snapshots, or the instance is gone. Nothing was
// restored, and the instance saves nothing.
var ErrSnapshotsUnavailable = errors.New("this Windows instance takes no disk snapshot requests: its image keeps no snapshots, or the instance is gone")

// RestoreSnapshot restores a disk snapshot into the guest and sets the key the
// instance saves under when it terminates. A snapshot is an asset of kind
// WindowsSnapshot, so the instance's role needs read on the restore keys' asset
// names, and create, upload and update on Key's. A role that grants no asset
// permission at all fails the restore and the save.
//
// Each restore key is tried in order: its exact name first, then the newest
// asset whose name starts with it, skipping snapshots saved on another Windows
// build or image lineage. Without RestoreKeys, Key is restored. Without either,
// the instance restores the keys of the Snapshot it was created with and saves
// under that key. An instance created without one then restores nothing, and
// the result is a skipped restore; one from before New took a Snapshot returns
// the save's state. Call it once the instance is ready and before using the
// guest; asking again joins the restore already running. The guest signs the
// user out and back in at the end, which viewers do not see. It returns the
// final progress event, and OnProgress sees every event, with byte counts
// while downloading.
func (c *Client) RestoreSnapshot(ctx context.Context, opts RestoreSnapshotOptions) (*SnapshotProgress, error) {
	request := daemonsnapshot.DesktopRequest{Key: opts.Key, RestoreKeys: opts.RestoreKeys, EncryptionKey: opts.EncryptionKey, ExcludePaths: opts.ExcludePaths}
	progress, err := daemonsnapshot.RestoreDesktop(ctx, c.http, request, opts.OnProgress, cmp.Or(opts.Timeout, 35*time.Minute))
	if errors.Is(err, daemonsnapshot.ErrUnavailable) {
		return nil, ErrSnapshotsUnavailable
	}
	return progress, err
}
