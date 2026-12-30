// Package guestapi implements the guest routes macOS and Windows instances
// serve alike: folder sync, file transfer, port forwarding and SSH. The macos
// and windows packages wrap it, each documenting its platform's paths. The
// chrome package wraps its file transfer routes, which Chrome serves too.
package guestapi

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
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/klauspost/compress/zstd"
	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/internal/pull"
	"github.com/limrun-inc/go-sdk/syncfolder"
	"github.com/limrun-inc/go-sdk/tunnel"
)

// Paths is a guest's path flavor, which decides how a guest path's last name
// is read.
type Paths int

const (
	// POSIX paths, as on macOS, separate names with /.
	POSIX Paths = iota
	// Windows paths separate names with \ or /, and may start with a drive
	// such as C:.
	Windows
)

// TrimTrailing drops the separators that end p.
func (f Paths) TrimTrailing(p string) string {
	if f == Windows {
		return strings.TrimRight(p, `\/`)
	}
	return strings.TrimRight(p, "/")
}

// Base returns the last name of p, after its trailing separators. A Windows
// drive with no folder, such as C:, has none, so Base returns "".
func (f Paths) Base(p string) string {
	p = f.TrimTrailing(p)
	if f == POSIX {
		if p == "" {
			return ""
		}
		return path.Base(p)
	}
	if len(p) >= 2 && p[1] == ':' && ('a' <= p[0]|0x20 && p[0]|0x20 <= 'z') {
		p = p[2:]
	}
	return p[strings.LastIndexAny(p, `\/`)+1:]
}

// SyncOptions configures Sync.
type SyncOptions struct {
	// Destination is the guest folder the local folder syncs into. It defaults
	// to the local folder's name in the guest user's home folder.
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

// FileEntry is a file or folder ListFiles found.
type FileEntry struct {
	Name string `json:"name"`
	// Path is the listed path joined with Name, in the form the caller gave.
	Path        string `json:"path"`
	IsDirectory bool   `json:"isDirectory"`
	// Size is the file's size in bytes; it is nil for a folder.
	Size *int64 `json:"size,omitempty"`
}

// SSHAccess tells where the guest's SSH server can be reached once EnableSSH
// returns.
type SSHAccess struct {
	// User is the guest account the key logs in as.
	User string `json:"user"`
	// Port is the guest port sshd listens on; forward a local port to it with
	// StartPortForward.
	Port int `json:"port"`
}

// PortForwardOptions configures StartPortForward. Host is the local address to
// listen on and defaults to 127.0.0.1. The tunnel runs in multiplexed mode
// unless Mode says otherwise, and uses the client's WebSocket dialer unless
// WebSocketDialer is set.
type PortForwardOptions struct {
	Host string
	tunnel.TCPOptions
}

// Client calls an instance's guest routes.
type Client struct {
	HTTP   direct.Client
	Dialer *websocket.Dialer
	Log    func(level, message string)
	Paths  Paths
}

// Sync uploads a local folder into the guest, sending only what changed since
// the last sync to the same destination.
func (c Client) Sync(ctx context.Context, localPath string, opts *SyncOptions) (*SyncResult, error) {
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
	destination := c.Paths.TrimTrailing(o.Destination)
	if o.Destination == "" {
		destination = filepath.Base(local)
	}
	// The instance names the folder by the destination's last name, and checks
	// it against this.
	rootName := c.Paths.Base(destination)
	if rootName == "" || rootName == "." || rootName == ".." || rootName == "~" {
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
	ignore, err := syncfolder.CreateIgnore(local, syncfolder.IgnoreOptions{BasisCacheDir: cacheRoot, NestedGitignore: &nested, Additional: o.Ignore, Include: o.Include, Log: c.Log})
	if err != nil {
		return nil, err
	}
	install := false
	result, err := syncfolder.Sync(ctx, local, syncfolder.Options{
		APIURL:         c.HTTP.URL,
		Token:          c.HTTP.Token,
		HTTPClient:     c.HTTP.HTTPClient,
		URL:            c.HTTP.URL + "/folder-sync?" + url.Values{"path": {destination}}.Encode(),
		BasisCacheDir:  cache,
		Install:        &install,
		Watch:          o.Watch,
		SyncSymlinks:   true,
		Ignore:         ignore,
		OnSyncComplete: o.OnSyncComplete,
		Log:            c.Log,
		RootName:       rootName,
	})
	if err != nil {
		return nil, direct.WithReason(err)
	}
	return &SyncResult{Destination: destination, BytesSent: result.BytesSent, StopWatching: result.StopWatching}, nil
}

// PushFile uploads a local file to remotePath in the guest, creating its
// parent folders and replacing a file already there, and returns the file's
// absolute guest path.
func (c Client) PushFile(ctx context.Context, localPath, remotePath string) (string, error) {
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
	res, err := c.HTTP.DoWithHeader(ctx, http.MethodPut, c.HTTP.URL+"/files?"+url.Values{"path": {remotePath}}.Encode(), body, header, -1)
	if err != nil {
		return "", direct.WithReason(err)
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
// it under remotePath's last name.
func (c Client) Pull(ctx context.Context, remotePath, localPath string) (*pull.Result, error) {
	if remotePath == "" {
		return nil, errors.New("remotePath must not be empty")
	}
	target, err := pull.TargetNamed(c.Paths.Base(remotePath), remotePath, localPath)
	if err != nil {
		return nil, err
	}
	res, err := c.HTTP.Do(ctx, http.MethodGet, c.HTTP.URL+"/files?"+url.Values{"path": {remotePath}}.Encode()+"&"+pull.Query, nil, "", -1)
	if err != nil {
		return nil, direct.WithReason(err)
	}
	defer res.Body.Close()
	return pull.Save(res.Body, res.Header, target)
}

// ListFiles lists a guest folder, the guest user's home folder when path is
// empty.
func (c Client) ListFiles(ctx context.Context, path string) ([]FileEntry, error) {
	endpoint := "files/list"
	if path != "" {
		endpoint += "?" + url.Values{"path": {path}}.Encode()
	}
	var out struct {
		Entries []FileEntry `json:"entries"`
	}
	if err := c.HTTP.JSON(ctx, http.MethodGet, endpoint, nil, &out); err != nil {
		return nil, direct.WithReason(err)
	}
	return out.Entries, nil
}

// DeleteFile deletes a guest file, or a folder with everything in it.
func (c Client) DeleteFile(ctx context.Context, path string) error {
	if path == "" {
		return errors.New("path must not be empty")
	}
	return direct.WithReason(c.HTTP.JSON(ctx, http.MethodDelete, "files?"+url.Values{"path": {path}}.Encode(), nil, nil))
}

// PortForwardURL returns the WebSocket URL that carries TCP connections to
// remotePort inside the guest.
func PortForwardURL(apiURL string, remotePort int) (string, error) {
	u, err := url.Parse(apiURL)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("unsupported apiUrl protocol for port forwarding: %s", u.Scheme)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/port-forward"
	u.RawPath = ""
	u.RawQuery = url.Values{"port": []string{strconv.Itoa(remotePort)}}.Encode()
	u.Fragment = ""
	return u.String(), nil
}

// StartPortForward accepts TCP connections on localPort (on 127.0.0.1 unless
// opts.Host is set) and carries each one to remotePort inside the guest.
func (c Client) StartPortForward(ctx context.Context, localPort, remotePort int, opts *PortForwardOptions) (*tunnel.TCP, error) {
	if err := tunnel.AssertPort(remotePort, "remotePort", 1, 65535); err != nil {
		return nil, err
	}
	var o PortForwardOptions
	if opts != nil {
		o = *opts
	}
	if o.Mode == "" {
		o.Mode = "multiplexed"
	}
	if o.WebSocketDialer == nil {
		o.WebSocketDialer = c.Dialer
	}
	if o.TokenSource == nil {
		o.TokenSource = c.HTTP.TokenSource
	}
	remote, err := PortForwardURL(c.HTTP.URL, remotePort)
	if err != nil {
		return nil, err
	}
	return tunnel.StartTCP(ctx, remote, c.HTTP.Token, o.Host, localPort, o.TCPOptions)
}
