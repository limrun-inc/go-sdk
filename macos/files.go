package macos

import (
	"context"
	"crypto/sha1" // #nosec G505 -- hashes a guest path into a cache folder name, not for security.
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/limrun-inc/go-sdk/internal/pull"
	"github.com/limrun-inc/go-sdk/syncfolder"
)

// Guest paths in the file methods are absolute, or relative to the guest
// user's home directory; a leading ~ or ~/ is the home too. Every file
// operation runs as the guest's user, and what it creates belongs to that user.

// SyncOptions configures Sync.
type SyncOptions struct {
	// Destination is the guest folder the local folder syncs into. It defaults
	// to the local folder's name in the guest user's home, ~/<name>.
	Destination string
	// Watch keeps syncing local changes until ctx ends or StopWatching is called.
	Watch bool
	// BasisCacheDir holds the copy of what was last sent, which later syncs
	// diff against, in a folder per destination inside it. It defaults to a
	// folder in the system's temporary directory, one per local folder and
	// destination.
	BasisCacheDir string
	// Ignore leaves out files and folders besides those .gitignore files
	// leave out; Include brings back ones they leave out. Both take a path
	// relative to the local folder, with a trailing / for a folder.
	Ignore, Include func(string) bool
	// OnSyncComplete is called after each sync, including each one Watch runs.
	OnSyncComplete func(syncfolder.CompleteEvent)
}

// SyncResult is the outcome of Sync's first sync.
type SyncResult struct {
	// Destination is the guest folder the files synced into, as sent.
	Destination string
	// BytesSent is how many file bytes the sync uploaded.
	BytesSent int64
	// StopWatching stops a Watch sync; it is nil otherwise.
	StopWatching func() error
}

// PullResult is the local file or folder Pull wrote.
type PullResult = pull.Result

// FileEntry is a file or folder ListFiles found.
type FileEntry struct {
	Name string `json:"name"`
	// Path is the listed path joined with Name, in the form the caller gave.
	Path        string `json:"path"`
	IsDirectory bool   `json:"isDirectory"`
	// Size is the file's size in bytes; it is nil for a folder.
	Size *int64 `json:"size,omitempty"`
}

// Sync uploads a local folder into the guest, sending only what changed since
// the last sync to the same destination. Symlinks inside the folder sync as
// symlinks. Files removed locally are removed from the destination too.
func (c *Client) Sync(ctx context.Context, localPath string, opts *SyncOptions) (*SyncResult, error) {
	var o SyncOptions
	if opts != nil {
		o = *opts
	}
	local, err := filepath.Abs(localPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(local)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", local)
	}
	destination := strings.TrimRight(o.Destination, "/")
	if o.Destination == "" {
		destination = filepath.Base(local)
	}
	rootName := path.Base(destination)
	if destination == "" || rootName == "." || rootName == ".." || rootName == "~" {
		return nil, fmt.Errorf("destination %q does not name a folder", o.Destination)
	}
	// Each destination gets a cache of its own, under BasisCacheDir when it is
	// given: a basis describes what one guest folder holds.
	_, cache, err := syncfolder.BasisCache(local, o.BasisCacheDir)
	if err != nil {
		return nil, err
	}
	sum := sha1.Sum([]byte(destination)) // #nosec G401 -- short hash names a basis cache folder, not a security control.
	if o.BasisCacheDir != "" {
		cache = filepath.Join(cache, hex.EncodeToString(sum[:4]))
	} else {
		cache = cache + "-" + hex.EncodeToString(sum[:4])
	}
	// The walk leaves out the whole cache, every destination's folder in it,
	// when it lies inside the local folder.
	cacheRoot := cache
	if o.BasisCacheDir != "" {
		cacheRoot = o.BasisCacheDir
	}
	nested := true
	ignore, err := syncfolder.CreateIgnore(local, syncfolder.IgnoreOptions{BasisCacheDir: cacheRoot, NestedGitignore: &nested, Additional: o.Ignore, Include: o.Include, Log: c.log})
	if err != nil {
		return nil, err
	}
	install := false
	result, err := syncfolder.Sync(ctx, local, syncfolder.Options{
		APIURL:         c.http.URL,
		Token:          c.http.Token,
		HTTPClient:     c.http.HTTPClient,
		URL:            c.http.URL + "/folder-sync?" + url.Values{"path": {destination}}.Encode(),
		BasisCacheDir:  cache,
		Install:        &install,
		Watch:          o.Watch,
		SyncSymlinks:   true,
		Ignore:         ignore,
		OnSyncComplete: o.OnSyncComplete,
		Log:            c.log,
		RootName:       rootName,
	})
	if err != nil {
		return nil, withReason(err)
	}
	return &SyncResult{Destination: destination, BytesSent: result.BytesSent, StopWatching: result.StopWatching}, nil
}

// PushFile uploads a local file to remotePath in the guest, creating its
// parent folders and replacing a file already there, and returns the file's
// absolute guest path.
func (c *Client) PushFile(ctx context.Context, localPath, remotePath string) (string, error) {
	if remotePath == "" {
		return "", errors.New("remotePath must not be empty")
	}
	f, err := os.Open(localPath) // #nosec G304 -- reads the local file the caller asked to push.
	if err != nil {
		return "", err
	}
	defer f.Close()
	// The file goes compressed as it is read, so neither it nor its compressed
	// form is held in memory.
	body, writer := io.Pipe()
	go func() {
		encoder, err := zstd.NewWriter(writer, zstd.WithEncoderLevel(zstd.EncoderLevelFromZstd(3)))
		if err == nil {
			_, err = io.Copy(encoder, f)
			if closeErr := encoder.Close(); err == nil {
				err = closeErr
			}
		}
		writer.CloseWithError(err)
	}()
	defer body.Close()
	header := http.Header{"Content-Type": {"application/octet-stream"}, "Content-Encoding": {"zstd"}}
	res, err := c.http.DoWithHeader(ctx, http.MethodPut, c.http.URL+"/files?"+url.Values{"path": {remotePath}}.Encode(), body, header, -1)
	if err != nil {
		return "", withReason(err)
	}
	defer res.Body.Close()
	var result struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.Path, nil
}

// Pull downloads a guest file or folder to localPath. A folder arrives as a
// tar and is unpacked into the folder localPath, merging with what is there.
// When localPath is an existing folder, the file or folder is written inside
// it under remotePath's base name.
func (c *Client) Pull(ctx context.Context, remotePath, localPath string) (*PullResult, error) {
	if remotePath == "" {
		return nil, errors.New("remotePath must not be empty")
	}
	target, err := pull.Target(remotePath, localPath)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(ctx, http.MethodGet, c.http.URL+"/files?"+url.Values{"path": {remotePath}}.Encode()+"&"+pull.Query, nil, "", -1)
	if err != nil {
		return nil, withReason(err)
	}
	defer res.Body.Close()
	return pull.Save(res.Body, res.Header, target)
}

// ListFiles lists a guest folder, the guest user's home when path is empty.
func (c *Client) ListFiles(ctx context.Context, path string) ([]FileEntry, error) {
	endpoint := "files/list"
	if path != "" {
		endpoint += "?" + url.Values{"path": {path}}.Encode()
	}
	var out struct {
		Entries []FileEntry `json:"entries"`
	}
	if err := c.http.JSON(ctx, http.MethodGet, endpoint, nil, &out); err != nil {
		return nil, withReason(err)
	}
	return out.Entries, nil
}

// DeleteFile deletes a guest file, or a folder with everything in it.
func (c *Client) DeleteFile(ctx context.Context, path string) error {
	if path == "" {
		return errors.New("path must not be empty")
	}
	return withReason(c.http.JSON(ctx, http.MethodDelete, "files?"+url.Values{"path": {path}}.Encode(), nil, nil))
}
