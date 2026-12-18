package chrome

import (
	"context"

	"github.com/limrun-inc/go-sdk/internal/guestapi"
	"github.com/limrun-inc/go-sdk/internal/pull"
)

// FilesFolder is the folder the browser shares with the file methods. Paths
// in them are relative to it, or absolute inside it. A page's file input takes
// a file from uploads through DevTools' DOM.setFileInputFiles, and the browser
// saves its downloads in downloads. Both folders stay when their contents are
// deleted.
const FilesFolder = "/var/lib/limchrome/files"

// PullResult is the local file or folder Pull wrote.
type PullResult = pull.Result

// FileEntry is a file or folder ListFiles found.
type FileEntry = guestapi.FileEntry

// files calls the file routes Chrome serves as macOS and Windows instances do.
func (c *Client) files() guestapi.Client {
	return guestapi.Client{HTTP: c.http, Dialer: c.dialer, Paths: guestapi.POSIX}
}

// PushFile uploads a local file to remotePath in the browser's folder, such as
// uploads/report.pdf, creating its parent folders and replacing a file already
// there, and returns the file's absolute path. Playwright's setInputFiles needs
// no upload for files under 50 MB.
func (c *Client) PushFile(ctx context.Context, localPath, remotePath string) (string, error) {
	return c.files().PushFile(ctx, localPath, remotePath)
}

// Pull downloads a file or folder from the browser's folder to localPath. A
// folder arrives as a tar and is unpacked into the folder localPath, merging
// with what is there. When localPath is an existing folder, the file or folder
// is written inside it under remotePath's base name.
func (c *Client) Pull(ctx context.Context, remotePath, localPath string) (*PullResult, error) {
	return c.files().Pull(ctx, remotePath, localPath)
}

// ListFiles lists a folder inside the browser's folder, the folder itself when
// path is empty.
func (c *Client) ListFiles(ctx context.Context, path string) ([]FileEntry, error) {
	return c.files().ListFiles(ctx, path)
}

// DeleteFile deletes a file, or a folder with everything in it.
func (c *Client) DeleteFile(ctx context.Context, path string) error {
	return c.files().DeleteFile(ctx, path)
}
