package macos

import (
	"context"

	"github.com/limrun-inc/go-sdk/internal/guestapi"
	"github.com/limrun-inc/go-sdk/internal/pull"
)

// Guest paths in the file methods are absolute, or relative to the guest
// user's home directory; a leading ~ or ~/ is the home too. Every file
// operation runs as the guest's user, and what it creates belongs to that user.

// SyncOptions configures Sync. Destination defaults to the local folder's name
// in the guest user's home, ~/<name>.
type SyncOptions = guestapi.SyncOptions

// SyncResult is the outcome of Sync's first sync.
type SyncResult = guestapi.SyncResult

// PullResult is the local file or folder Pull wrote.
type PullResult = pull.Result

// FileEntry is a file or folder ListFiles found.
type FileEntry = guestapi.FileEntry

// guest calls the guest routes macOS and Windows instances serve alike.
func (c *Client) guest() guestapi.Client {
	return guestapi.Client{HTTP: c.http, Dialer: c.dialer, UserAgent: c.userAgent, Log: c.log, Paths: guestapi.POSIX}
}

// Sync uploads a local folder into the guest, sending only what changed since
// the last sync to the same destination. Symlinks inside the folder sync as
// symlinks. Files removed locally are removed from the destination too.
func (c *Client) Sync(ctx context.Context, localPath string, opts *SyncOptions) (*SyncResult, error) {
	return c.guest().Sync(ctx, localPath, opts)
}

// PushFile uploads a local file to remotePath in the guest, creating its
// parent folders and replacing a file already there, and returns the file's
// absolute guest path.
func (c *Client) PushFile(ctx context.Context, localPath, remotePath string) (string, error) {
	return c.guest().PushFile(ctx, localPath, remotePath)
}

// Pull downloads a guest file or folder to localPath. A folder arrives as a
// tar and is unpacked into the folder localPath, merging with what is there.
// When localPath is an existing folder, the file or folder is written inside
// it under remotePath's base name.
func (c *Client) Pull(ctx context.Context, remotePath, localPath string) (*PullResult, error) {
	return c.guest().Pull(ctx, remotePath, localPath)
}

// ListFiles lists a guest folder, the guest user's home when path is empty.
func (c *Client) ListFiles(ctx context.Context, path string) ([]FileEntry, error) {
	return c.guest().ListFiles(ctx, path)
}

// DeleteFile deletes a guest file, or a folder with everything in it.
func (c *Client) DeleteFile(ctx context.Context, path string) error {
	return c.guest().DeleteFile(ctx, path)
}
