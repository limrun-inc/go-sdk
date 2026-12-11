// Package macos works inside a running macOS instance: it runs shell commands
// as the guest's user, syncs folders and moves files in and out of the guest,
// forwards local ports into the guest, and drives the screen with the mouse
// and keyboard.
//
// Commands go over the instance's signaling WebSocket, as on iOS, which
// NewClient opens and keeps open, reconnecting when it drops. Close it when
// done.
package macos

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/build"
	"github.com/limrun-inc/go-sdk/internal/applog"
	"github.com/limrun-inc/go-sdk/internal/control"
	"github.com/limrun-inc/go-sdk/internal/daemonsnapshot"
	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/internal/egress"
	"github.com/limrun-inc/go-sdk/session"
	"github.com/limrun-inc/go-sdk/tunnel"
	"github.com/limrun-inc/go-sdk/websocket/ios"
)

// RunOptions sets the working directory, environment and timeout of Run.
// Cwd is relative to the guest user's home directory and defaults to ".".
// Env entries have the form KEY=VALUE.
type RunOptions = build.RunOptions

// Point is a position on the screen, in pixels of Screenshot, from the
// top-left corner.
type Point struct {
	X, Y int
}

// Button is the mouse button Tap clicks.
type Button string

const (
	ButtonLeft  Button = "left"
	ButtonRight Button = "right"
)

// Modifier is a key held while PressKey presses a key.
type Modifier string

const (
	ModifierShift   Modifier = "shift"
	ModifierControl Modifier = "control"
	ModifierOption  Modifier = "option"
	ModifierCommand Modifier = "command"
)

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

// TapOptions configures Tap. Button defaults to the left button.
type TapOptions struct {
	Button Button
}

// ScrollOptions configures Scroll. A positive DY scrolls down and a positive
// DX scrolls right, in pixels. At is the point to scroll over; when nil the
// scroll happens wherever the pointer is.
type ScrollOptions struct {
	DX, DY int
	At     *Point
}

// DragOptions configures Drag. DurationMs is how long the move from start to
// end takes; when nil the server picks.
type DragOptions struct {
	DurationMs *int
}

// Client works inside a running macOS instance.
type Client struct {
	daemon *build.DaemonClient
	http   direct.Client
	dialer *websocket.Dialer
	log    func(level, message string)
	signal *control.Client
	// restores maps a restore's request ID to its progress callback.
	restores sync.Map
	// simulators is the iOS simulators booted in the guest, as signaling reports them.
	simulators simulatorWatch

	keepAliveOnce    sync.Once
	keepAliveSession string
}

// ConnectionState is the state of the client's signaling WebSocket.
type ConnectionState = control.State

// NewClient connects to a macOS instance with its API URL and token: it opens
// the instance's signaling WebSocket, which carries the screen, app, capture,
// SSH and snapshot commands. Options such as build.WithHTTPClient,
// build.WithWebSocketDialer and build.WithExecutionOptions (for Run's output
// writers) apply as for the Xcode and Gradle clients.
func NewClient(apiURL, token string, opts ...build.Option) (*Client, error) {
	apiURL = strings.TrimRight(apiURL, "/")
	var o build.ExecOptions
	for _, f := range opts {
		f(&o)
	}
	c := &Client{
		daemon: build.NewDaemonClient(apiURL, token, opts...),
		http:   direct.Client{URL: apiURL, Token: token, HTTPClient: o.HTTPClient},
		dialer: o.WebSocketDialer,
		log:    o.Log,
	}
	endpoint, err := control.URL(apiURL, token, "signaling")
	if err != nil {
		return nil, err
	}
	c.signal, err = control.New(context.Background(), endpoint, control.Options{
		Dialer:               o.WebSocketDialer,
		MaxReconnectAttempts: 6,
		OnMessage:            c.handleMessage,
	})
	if err != nil {
		return nil, fmt.Errorf("connecting to the instance: %w", err)
	}
	return c, nil
}

// Close closes the signaling WebSocket. Pending commands fail.
func (c *Client) Close() error { return c.signal.Close() }

// ConnectionState reports the signaling WebSocket's state.
func (c *Client) ConnectionState() ConnectionState { return c.signal.State() }

// OnConnectionStateChange calls fn when the signaling WebSocket's state
// changes, and returns a function that stops it.
func (c *Client) OnConnectionStateChange(fn func(ConnectionState)) func() {
	return c.signal.OnStateChange(fn)
}

// KeepAlive sends an application-level keepAlive message on the signaling WebSocket.
func (c *Client) KeepAlive() error {
	return c.signal.Send(map[string]string{"type": "keepAlive", "sessionId": c.keepAliveID()})
}

func (c *Client) keepAliveID() string {
	c.keepAliveOnce.Do(func() { c.keepAliveSession = control.ID() })
	return c.keepAliveSession
}

// Run runs a shell command line as the guest's user, in its login session,
// with a login shell's PATH. Output goes to the writers set with
// build.WithExecutionOptions; Wait returns the exit code. Kill ends the
// command and everything it started.
func (c *Client) Run(ctx context.Context, commandLine string, opts *RunOptions) (*build.Process, error) {
	return c.daemon.Run(ctx, commandLine, opts)
}

// EnableSSH turns on the guest's SSH server and lets publicKey (one OpenSSH
// public key line) log in. Password logins stay off. Reach the server with
// StartPortForward(ctx, localPort, access.Port, nil).
func (c *Client) EnableSSH(ctx context.Context, publicKey string) (*SSHAccess, error) {
	var access SSHAccess
	if err := c.call(ctx, "enableSsh", map[string]string{"publicKey": publicKey}, &access, 0); err != nil {
		return nil, err
	}
	return &access, nil
}

// EgressHeaders are the domains whose requests from a macOS instance carry
// headers, next to Limrun-Instance-Id, with no tunnel, and those headers. Give
// them in the create spec's Egress.Headers, or to SetEgressHeaders on a
// running instance.
type EgressHeaders struct {
	// Domains are exact names such as api.example.com, or *. wildcards that
	// cover subdomains only.
	Domains []string `json:"domains"`
	// Values are header values, by name. They stay in the instance's memory,
	// never stored with it.
	Values map[string]string `json:"values,omitempty"`
	// FromSecret maps header names to secret TIDs or name/<exact-name>, which
	// the instance reads with its own role, so grant it secret:<target>:read.
	FromSecret map[string]string `json:"fromSecret,omitempty"`
}

// SetEgressHeaders sets the domains whose requests from the instance carry
// headers, next to Limrun-Instance-Id, with no tunnel, and those headers:
// values, and secret references the instance reads with its role. Each call
// replaces the whole set. Values stay in the instance's memory, never stored
// with it, and a name may not be both a value and a secret. The guest's
// network answers those domains itself and decrypts their HTTPS with a
// certificate authority the guest trusts, so an app that pins certificates
// cannot reach them; a tunnel's domain takes precedence. It needs a
// full-control token, and the first call can take over a minute while the
// guest trusts the inspection CA. It returns the set the
// instance applied, which never holds a secret's value.
//
// A refused set fails with status 400, a secret that can never be read with
// 503, and a secret read that may pass on retry with 502; match them with
// limrun.IsDirectInstanceHTTPError.
func (c *Client) SetEgressHeaders(ctx context.Context, set EgressHeaders) (*EgressHeaders, error) {
	applied, err := egress.Put(ctx, c.http, egress.Set{Domains: set.Domains, Headers: set.Values, HeadersFromSecret: set.FromSecret})
	if err != nil {
		return nil, err
	}
	return &EgressHeaders{Domains: applied.Domains, Values: applied.Headers, FromSecret: applied.HeadersFromSecret}, nil
}

// RestoreSnapshotOptions configures RestoreSnapshot.
type RestoreSnapshotOptions struct {
	// Key is the asset name the instance saves its changes under when it
	// terminates. It is set once.
	Key string
	// RestoreKeys are asset names, or name prefixes, to restore from, in order.
	// They default to Key.
	RestoreKeys []string
	// EncryptionKey is a base64 AES-256 key, 32 random bytes, that encrypts the
	// save and decrypts the restore. Limrun stores no copy, so a lost key makes
	// the snapshot unreadable. Generate one with `openssl rand -base64 32`. An
	// instance from before encrypted snapshots answers
	// ErrSnapshotEncryptionUnsupported and restores nothing.
	EncryptionKey string
	// ExcludePaths are guest paths the save under Key leaves out, each with
	// everything under it, such as build output or secrets. A path is absolute
	// or relative to the guest user's home, and may use *, ? and [...] within a
	// segment, a backslash escaping each, and ** for any number of segments, as
	// in ~/**/node_modules. Matching ignores case, as the guest's disk does. Up
	// to 100. They need Key and are fixed with it.
	ExcludePaths []string
	// OnProgress is called once per distinct state, and again as the download
	// progresses.
	OnProgress func(SnapshotProgress)
	// Timeout bounds the wait for the restore to end on an instance that takes
	// the request over HTTP. It defaults to twenty minutes, past the instance's
	// own fifteen-minute bound.
	Timeout time.Duration
}

// SnapshotProgress is a restore's progress, as the instance reports it.
type SnapshotProgress struct {
	// Phase is one of "resolving", "downloading", "extracting", "restored",
	// "skipped" or "failed". New values may be added over time. A request with
	// neither Key nor RestoreKeys restores nothing, and reports the save the
	// instance runs when it terminates instead: Phase is then the save's, such
	// as "idle".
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

// RestoreSnapshot restores a disk snapshot into the guest and sets the key the
// instance saves under when it terminates. A snapshot is an asset of kind
// MacOSSnapshot, so the instance's role needs read on the restore keys' asset
// names, and create, upload and update on Key's.
//
// Each restore key is tried in order: its exact name first, then the newest
// asset whose name starts with it, skipping snapshots saved on another macOS
// build. Without RestoreKeys, Key is restored. Without either, nothing is
// restored, and the result is the save's state. Call it once the instance is ready and before using the guest;
// asking again joins the restore already running. It returns the final
// progress event, and OnProgress sees every event, with byte counts while
// downloading. A stream that ends before a terminal phase (restored, skipped
// or failed) is an error, returned with the last event seen.
//
// The request goes to the instance's POST /snapshot, and the restore is
// followed on its status stream. An instance from before them takes the
// request over signaling instead.
func (c *Client) RestoreSnapshot(ctx context.Context, opts RestoreSnapshotOptions) (*SnapshotProgress, error) {
	request := snapshotRequest{opts.Key, opts.RestoreKeys, opts.EncryptionKey, opts.ExcludePaths}
	progress, err := c.restoreOverHTTP(ctx, request, opts)
	if !errors.Is(err, daemonsnapshot.ErrUnavailable) {
		return progress, err
	}
	// Every instance that encrypts snapshots takes POST /snapshot. An older one would ignore the
	// key and save the guest unencrypted, so it gets no request at all.
	if request.EncryptionKey != "" {
		return nil, ErrSnapshotEncryptionUnsupported
	}
	return c.restoreOverSignaling(ctx, request, opts.OnProgress)
}

// ErrSnapshotEncryptionUnsupported means RestoreSnapshot was given an
// EncryptionKey and the instance predates encrypted snapshots. Nothing was
// restored, and the instance saves nothing. A new instance takes the key.
var ErrSnapshotEncryptionUnsupported = errors.New("this instance predates encrypted disk snapshots, so it cannot take an encryption key; create a new instance")

type snapshotRequest struct {
	Key           string   `json:"key,omitempty"`
	RestoreKeys   []string `json:"restoreKeys,omitempty"`
	EncryptionKey string   `json:"encryptionKey,omitempty"`
	ExcludePaths  []string `json:"excludePaths,omitempty"`
}

// snapshotReport is the status the instance answers POST and GET /snapshot with.
type snapshotReport struct {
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
func (r snapshotReport) progress(restores bool) SnapshotProgress {
	if !restores {
		return SnapshotProgress{Phase: r.Save.Phase, Key: r.Save.Key, Reason: r.Save.Reason, Message: r.Save.Message}
	}
	p := SnapshotProgress{
		Phase:     r.Restore.Phase,
		Key:       r.Restore.Key,
		MatchKind: r.Restore.MatchKind,
		Source:    r.Restore.Source,
		Reason:    r.Restore.Reason,
		Message:   r.Restore.Message,
	}
	p.TotalBytes, p.DoneBytes = r.Restore.Bytes, r.Restore.DoneBytes
	return p
}

func isRestoreTerminal(phase string) bool {
	switch phase {
	case "disabled", "restored", "skipped", "failed":
		return true
	}
	return false
}

// restoreOverHTTP sends the request with POST /snapshot and follows the status
// stream until the restore ends. It returns daemonsnapshot.ErrUnavailable when
// the instance has no POST /snapshot.
func (c *Client) restoreOverHTTP(ctx context.Context, request snapshotRequest, opts RestoreSnapshotOptions) (*SnapshotProgress, error) {
	restores := len(request.RestoreKeys) > 0 || request.Key != ""
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 20 * time.Minute
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var last *SnapshotProgress
	err := daemonsnapshot.Follow(waitCtx, c.http, request, func(report snapshotReport) bool {
		current := report.progress(restores)
		if (last == nil || *last != current) && opts.OnProgress != nil {
			opts.OnProgress(current)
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

// restoreOverSignaling sends the request as a restoreSnapshot command, which
// every instance takes. Progress arrives as restoreSnapshotProgress before the
// result.
func (c *Client) restoreOverSignaling(ctx context.Context, params snapshotRequest, onProgress func(SnapshotProgress)) (*SnapshotProgress, error) {
	id := control.ID()
	var mu sync.Mutex
	var last *SnapshotProgress
	c.restores.Store(id, func(progress SnapshotProgress) {
		mu.Lock()
		last = &progress
		mu.Unlock()
		if onProgress != nil {
			onProgress(progress)
		}
	})
	defer c.restores.Delete(id)
	// A restore downloads the whole disk, so it waits as long as ctx and the connection last.
	data, err := c.signal.CallID(ctx, id, "restoreSnapshot", params, control.NoTimeout)
	mu.Lock()
	seen := last
	mu.Unlock()
	if err != nil {
		// A failed restore is an outcome, as it was reported in its progress, not an error.
		if seen != nil && seen.Phase == "failed" {
			return seen, nil
		}
		return seen, err
	}
	var result struct {
		Progress *SnapshotProgress `json:"progress"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return seen, err
	}
	if result.Progress != nil {
		if onProgress != nil && (seen == nil || *seen != *result.Progress) {
			onProgress(*result.Progress)
		}
		return result.Progress, nil
	}
	if seen == nil {
		return nil, errors.New("the instance finished the restore without reporting its progress")
	}
	return seen, nil
}

// DerivePortForwardURL returns the WebSocket URL that carries TCP connections
// to remotePort inside the guest.
func DerivePortForwardURL(apiURL string, remotePort int) (string, error) {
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
// opts.Host is set) and carries each one to remotePort inside the guest. A
// localPort of 0 picks a free port; read it from the tunnel's Address.
func (c *Client) StartPortForward(ctx context.Context, localPort, remotePort int, opts *PortForwardOptions) (*tunnel.TCP, error) {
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
		o.WebSocketDialer = c.dialer
	}
	remote, err := DerivePortForwardURL(c.http.URL, remotePort)
	if err != nil {
		return nil, err
	}
	return tunnel.StartTCP(ctx, remote, c.http.Token, o.Host, localPort, o.TCPOptions)
}

// TunnelOptions configures StartTunnel. As on iOS and Android, HTTP and HTTPS
// through the tunnel are inspected when Inspection is nil.
type TunnelOptions = tunnel.DestinationOptions

// TunnelStatus is the instance's tunnel as GetTunnelStatus reports it.
type TunnelStatus = tunnel.DestinationStatus

// StartTunnel lets code in the guest reach destinations on this machine
// through a destination tunnel, as on an iOS simulator. localhost:port and
// IPv4:port selectors are reached at those addresses in the guest; domain
// selectors resolve in the guest to addresses the tunnel serves and are dialed
// from this machine. One tunnel serves an instance at a time.
func (c *Client) StartTunnel(ctx context.Context, opts TunnelOptions) (*tunnel.Destination, error) {
	remote, err := tunnel.DestinationURL(c.http.URL)
	if err != nil {
		return nil, err
	}
	if opts.Inspection == nil {
		opts.Inspection = &tunnel.InspectionConfig{Enabled: true}
	}
	if opts.WebSocketDialer == nil {
		opts.WebSocketDialer = c.dialer
	}
	return tunnel.StartDestinationTCP(ctx, remote, c.http.Token, opts)
}

// GetTunnelStatus reports the instance's tunnel, if one is active.
func (c *Client) GetTunnelStatus(ctx context.Context) (*TunnelStatus, error) {
	return tunnel.GetDestinationStatus(ctx, c.http.URL, c.http.Token, c.http.HTTPClient)
}

// StopTunnel stops the tunnel with this ID; a tunnel that replaced it keeps running.
func (c *Client) StopTunnel(ctx context.Context, id string) error {
	return tunnel.StopDestination(ctx, c.http.URL, c.http.Token, id, c.http.HTTPClient)
}

// Screenshot returns a JPEG of the screen. Its pixels are the coordinates the
// input methods take.
func (c *Client) Screenshot(ctx context.Context) ([]byte, error) {
	var out struct {
		Base64 string `json:"base64"`
	}
	if err := c.call(ctx, "screenshot", nil, &out, 0); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(out.Base64)
}

// Tap clicks at a point.
func (c *Client) Tap(ctx context.Context, point Point, opts *TapOptions) error {
	params := map[string]any{"x": point.X, "y": point.Y}
	if opts != nil && opts.Button != "" {
		params["button"] = opts.Button
	}
	return c.call(ctx, "tap", params, nil, 0)
}

// TypeText types text with key presses on the US layout.
func (c *Client) TypeText(ctx context.Context, text string) error {
	return c.call(ctx, "typeText", map[string]string{"text": text}, nil, 0)
}

// PressKey presses one key, such as "enter", "tab", "escape", "up", "f5" or
// "a", while holding the given modifiers.
func (c *Client) PressKey(ctx context.Context, key string, modifiers ...Modifier) error {
	params := map[string]any{"key": key}
	if len(modifiers) > 0 {
		params["modifiers"] = modifiers
	}
	return c.call(ctx, "pressKey", params, nil, 0)
}

// Scroll scrolls by DY and DX pixels over opts.At, or wherever the pointer is
// when At is nil.
func (c *Client) Scroll(ctx context.Context, opts ScrollOptions) error {
	params := map[string]any{"dx": opts.DX, "dy": opts.DY}
	if opts.At != nil {
		params["coordinate"] = []int{opts.At.X, opts.At.Y}
	}
	return c.call(ctx, "scroll", params, nil, 0)
}

// Drag presses at from, moves to to over opts.DurationMs, and releases.
func (c *Client) Drag(ctx context.Context, from, to Point, opts *DragOptions) error {
	params := map[string]any{"fromX": from.X, "fromY": from.Y, "toX": to.X, "toY": to.Y}
	if opts != nil && opts.DurationMs != nil {
		params["durationMs"] = *opts.DurationMs
	}
	return c.call(ctx, "drag", params, nil, 0)
}

// TrustedCACertificate is a CA certificate the guest now trusts.
type TrustedCACertificate = direct.TrustedCACertificate

// AddCACertificate trusts a PEM-encoded CA certificate system-wide in the
// guest, for example the CA of an intercepting proxy you record traffic with.
// macOS asks an administrator to confirm a new trusted root, so the instance
// answers that dialog itself, and it shows on the screen for a few seconds.
// Adding a certificate the guest already trusts changes nothing.
func (c *Client) AddCACertificate(ctx context.Context, pem string) (*TrustedCACertificate, error) {
	trusted, err := c.http.AddCACertificate(ctx, pem)
	return trusted, withReason(err)
}

// AuthDialogResult is the prompt AcceptAuthDialog answered.
type AuthDialogResult struct {
	// App is the process that showed the prompt: SecurityAgent, coreautha, or
	// the app whose sheet asked.
	App string `json:"app"`
	// Message is the prompt's text.
	Message string `json:"message"`
}

// AcceptAuthDialog answers the password prompt in front of the guest: macOS
// asking for an administrator's or the keychain's password, in its own window
// or as a sheet such as System Settings shows. The instance types the guest
// user's name and password, limrun, presses Return, and returns once the
// prompt closes. Drive the guest up to the prompt first. It fails when no
// prompt is on the screen, or when the prompt stays open because it refused
// the password.
func (c *Client) AcceptAuthDialog(ctx context.Context) (*AuthDialogResult, error) {
	var out AuthDialogResult
	if err := c.call(ctx, "acceptAuthDialog", map[string]any{}, &out, acceptAuthDialogTimeout); err != nil {
		return nil, err
	}
	return &out, nil
}

// Permission is a privacy permission SetPermissions grants or revokes, as
// listed under Privacy & Security in System Settings.
type Permission string

const (
	PermissionAccessibility   Permission = "accessibility"
	PermissionScreenRecording Permission = "screenRecording"
	PermissionInputMonitoring Permission = "inputMonitoring"
	PermissionPostEvents      Permission = "postEvents"
	PermissionFullDiskAccess  Permission = "fullDiskAccess"
	PermissionDeveloperTools  Permission = "developerTools"
	PermissionRemoteDesktop   Permission = "remoteDesktop"
)

// PermissionChange is one permission SetPermissions sets for one app.
type PermissionChange struct {
	Permission Permission `json:"permission"`
	// App is the app's bundle ID, its name, the path of its .app bundle, or the
	// absolute path of an executable.
	App string `json:"app"`
	// Allowed grants the permission when true and revokes it when false.
	Allowed bool `json:"allowed"`
}

// PermissionResult is a permission as SetPermissions left it.
type PermissionResult struct {
	Permission Permission `json:"permission"`
	// App is the app as the change named it.
	App string `json:"app"`
	// Client is the bundle ID or executable path macOS records the permission
	// for.
	Client  string `json:"client"`
	Allowed bool   `json:"allowed"`
}

// SetPermissions grants or revokes privacy permissions in the guest as System
// Settings would, so an app can drive the screen or read protected files
// without anyone clicking through Privacy & Security. It takes 1 to 64 changes
// and applies them together in one pass, then returns their results in the
// order of changes. Camera, microphone and other permissions macOS keeps per
// user are not covered.
func (c *Client) SetPermissions(ctx context.Context, changes []PermissionChange) ([]PermissionResult, error) {
	var out struct {
		Permissions []PermissionResult `json:"permissions"`
	}
	if err := c.call(ctx, "setPermissions", map[string]any{"permissions": changes}, &out, setPermissionsTimeout); err != nil {
		return nil, err
	}
	return out.Permissions, nil
}

// AccessibilitySelector picks one element of the element tree, as on iOS. All
// non-empty fields must match, and exactly one element may match, else the
// command fails with the ambiguous_selector code. ElementType matches the
// node's Type, such as Button; it, LabelContains and TitleContains compare
// case-insensitively.
type AccessibilitySelector = ios.AccessibilitySelector

// AccessibilityPoint is a position on the screen, in pixels of Screenshot.
type AccessibilityPoint = ios.AccessibilityPoint

// ElementTreeFrame is an element's bounding box in pixels of Screenshot, from
// the top-left corner. Its center is a valid Tap point.
type ElementTreeFrame = ios.ElementTreeFrame

// TapElementResult is the element TapElement activated; Method is "click" or
// "ax".
type TapElementResult = ios.TapElementResult

// ElementResult is the element a command acted on.
type ElementResult = ios.ElementResult

// CommandError is a command the instance rejected, the same type as on iOS.
// Match it with errors.As. The element commands set Code to element_not_found,
// ambiguous_selector, no_focused_element, no_usable_frame, invalid_request,
// unavailable, action_failed or, for AXWaitForElement, timeout; Written stays
// empty on macOS.
type CommandError = ios.CommandError

// ElementTreeNode is one element of the guest's accessibility hierarchy.
type ElementTreeNode struct {
	// Type is Role without its AX prefix, such as Button.
	Type            string  `json:"type"`
	Role            string  `json:"role"`
	Subrole         *string `json:"subrole,omitempty"`
	RoleDescription string  `json:"role_description"`
	// AXLabel is the description, else the title, else a static text's value,
	// else a field's placeholder.
	AXLabel *string `json:"AXLabel,omitempty"`
	Title   *string `json:"title,omitempty"`
	// AXValue is a string, a float64 or a bool; nil when the element has none.
	AXValue any `json:"AXValue,omitempty"`
	// AXUniqueID is the element's accessibilityIdentifier.
	AXUniqueID *string `json:"AXUniqueId,omitempty"`
	Help       *string `json:"help,omitempty"`
	Enabled    bool    `json:"enabled"`
	Focused    bool    `json:"focused,omitempty"`
	Selected   bool    `json:"selected,omitempty"`
	PID        int     `json:"pid"`
	// Shortcut is a menu item's key equivalent, such as ⌘⇧E.
	Shortcut *string `json:"shortcut,omitempty"`
	// URL is a link's, web area's or document's address.
	URL *string `json:"url,omitempty"`
	// Edited says the document has unsaved changes.
	Edited bool `json:"edited,omitempty"`
	// Required says a form field must be filled in.
	Required bool `json:"required,omitempty"`
	// Invalid says why the element's value is invalid, such as "true" or
	// "spelling"; nil when it is valid.
	Invalid *string `json:"invalid,omitempty"`
	// DomID is a web element's id attribute, in Safari and other WebKit views.
	DomID *string `json:"domId,omitempty"`
	// Minimized says a window is minimized to the Dock.
	Minimized bool `json:"minimized,omitempty"`
	// FullScreen says a window is full screen.
	FullScreen bool `json:"fullScreen,omitempty"`
	// Expanded says whether a disclosure triangle, outline row or combo box is
	// open; nil when the element cannot expand.
	Expanded *bool `json:"expanded,omitempty"`
	// Actions are the element's Accessibility actions. Apple's standard ones
	// go by their AXActionName, such as press and showMenu; an app's own
	// actions by the name it gives them, for AXCustom.
	// Any other action keeps its raw name, such as AXZoomWindow.
	Actions  []string          `json:"actions"`
	Frame    ElementTreeFrame  `json:"frame"`
	AXFrame  string            `json:"AXFrame"`
	Children []ElementTreeNode `json:"children,omitempty"`
	// HasOffscreenChildren says VisibleOnly left out some of the children.
	HasOffscreenChildren bool `json:"has_offscreen_children,omitempty"`
	// Truncated says the server cut this element's children at its 4000
	// element limit.
	Truncated bool `json:"truncated,omitempty"`
}

// ElementTreeOptions configures ElementTree, ElementTreeNodes and ReadElementTree.
type ElementTreeOptions struct {
	// VisibleOnly skips children whose nonempty frames lie outside the
	// display. Full-tree reads only.
	VisibleOnly bool
	// WaitForIdleTimeout waits up to this long, at most 30 seconds, for the
	// screen to settle before answering: until two reads in a row match and the
	// screen stops animating. ElementTreeRead.Idle says whether it settled.
	WaitForIdleTimeout time.Duration
}

// ElementTreeRead is an element tree and whether the screen settled.
type ElementTreeRead struct {
	Tree []ElementTreeNode
	// Idle says whether the screen settled in time; nil unless
	// WaitForIdleTimeout was set.
	Idle *bool
}

// FocusedElement is where typed text would go.
type FocusedElement struct {
	// Element is the element with keyboard focus, without its children, or nil
	// when none has it.
	Element *ElementTreeNode
}

// TapElementOptions configures TapElement.
type TapElementOptions struct {
	// Activate is "click", the default, to scroll the element into view when
	// possible and click its center with the mouse, or "ax" to press it through
	// Accessibility (AXPress) without moving the mouse.
	Activate string
	// Timeout defaults to 90 seconds; scrolling an element into view on a busy
	// screen can take a while.
	Timeout time.Duration
}

func elementTreeParams(point *AccessibilityPoint, opts []ElementTreeOptions) (map[string]any, time.Duration) {
	params := map[string]any{}
	if point != nil {
		params["point"] = point
	}
	var o ElementTreeOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.VisibleOnly {
		params["visibleOnly"] = true
	}
	if o.WaitForIdleTimeout > 0 {
		params["waitForIdleTimeoutMs"] = o.WaitForIdleTimeout.Milliseconds()
	}
	// The idle wait runs on the server before it answers, so the request waits for it too.
	return params, elementTreeTimeout + o.WaitForIdleTimeout
}

// ElementTree returns the accessibility hierarchy of the frontmost app as the
// server's JSON text: an array of root elements, with any system prompt in
// front of the app first. Pass a non-nil point to get the element there, with
// its children.
func (c *Client) ElementTree(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) (string, error) {
	read, err := c.readElementTree(ctx, point, opts)
	if err != nil {
		return "", err
	}
	return read.JSON, nil
}

// ElementTreeNodes returns the parsed accessibility hierarchy; see ElementTree.
func (c *Client) ElementTreeNodes(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) ([]ElementTreeNode, error) {
	read, err := c.ReadElementTree(ctx, point, opts...)
	if err != nil {
		return nil, err
	}
	return read.Tree, nil
}

// ReadElementTree returns the parsed accessibility hierarchy and whether the
// screen settled; see ElementTree.
func (c *Client) ReadElementTree(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) (*ElementTreeRead, error) {
	raw, err := c.readElementTree(ctx, point, opts)
	if err != nil {
		return nil, err
	}
	read := &ElementTreeRead{Idle: raw.Idle}
	if raw.JSON != "" {
		if err := json.Unmarshal([]byte(raw.JSON), &read.Tree); err != nil {
			return nil, fmt.Errorf("parse element tree: %w", err)
		}
	}
	return read, nil
}

type elementTreeReply struct {
	JSON string `json:"json"`
	Idle *bool  `json:"idle"`
}

func (c *Client) readElementTree(ctx context.Context, point *AccessibilityPoint, opts []ElementTreeOptions) (*elementTreeReply, error) {
	params, timeout := elementTreeParams(point, opts)
	var out elementTreeReply
	if err := c.call(ctx, "elementTree", params, &out, timeout); err != nil {
		return nil, err
	}
	return &out, nil
}

// FocusedElement returns the element with keyboard focus.
func (c *Client) FocusedElement(ctx context.Context) (*FocusedElement, error) {
	var out struct {
		JSON *string `json:"json"`
	}
	if err := c.call(ctx, "focusedElement", map[string]any{}, &out, 0); err != nil {
		return nil, err
	}
	focus := &FocusedElement{}
	if out.JSON != nil {
		if err := json.Unmarshal([]byte(*out.JSON), &focus.Element); err != nil {
			return nil, fmt.Errorf("parse focused element: %w", err)
		}
	}
	return focus, nil
}

// TapElement activates the element the selector matches: by default with a
// click at its center, after scrolling it into view.
func (c *Client) TapElement(ctx context.Context, selector AccessibilitySelector, opts ...TapElementOptions) (*TapElementResult, error) {
	var o TapElementOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	timeout := o.Timeout
	if timeout == 0 {
		timeout = tapElementTimeout
	}
	params := map[string]any{"selector": selector}
	if o.Activate != "" {
		params["activate"] = o.Activate
	}
	var out struct {
		Method       string `json:"method"`
		ElementLabel string `json:"elementLabel"`
		ElementType  string `json:"elementType"`
	}
	if err := c.call(ctx, "tapElement", params, &out, timeout); err != nil {
		return nil, err
	}
	return &TapElementResult{Method: out.Method, ElementLabel: out.ElementLabel, ElementType: out.ElementType}, nil
}

// IncrementElement increments a slider or stepper through Accessibility
// (AXIncrement).
func (c *Client) IncrementElement(ctx context.Context, selector AccessibilitySelector) (*ElementResult, error) {
	return c.elementCommand(ctx, "incrementElement", map[string]any{"selector": selector})
}

// DecrementElement decrements a slider or stepper through Accessibility
// (AXDecrement).
func (c *Client) DecrementElement(ctx context.Context, selector AccessibilitySelector) (*ElementResult, error) {
	return c.elementCommand(ctx, "decrementElement", map[string]any{"selector": selector})
}

// SetElementValue sets an element's AXValue directly, without key events.
// Without a selector it targets the focused element.
func (c *Client) SetElementValue(ctx context.Context, text string, selectors ...AccessibilitySelector) (*ElementResult, error) {
	params := map[string]any{"text": text}
	if len(selectors) > 0 {
		params["selector"] = selectors[0]
	}
	return c.elementCommand(ctx, "setElementValue", params)
}

func (c *Client) elementCommand(ctx context.Context, kind string, params map[string]any) (*ElementResult, error) {
	var out struct {
		ElementLabel string `json:"elementLabel"`
	}
	if err := c.call(ctx, kind, params, &out, 0); err != nil {
		return nil, err
	}
	return &ElementResult{ElementLabel: out.ElementLabel}, nil
}

// AXActionName is one of Apple's standard Accessibility actions, by the
// friendly name ElementTreeNode.Actions lists it under.
type AXActionName string

const (
	AXActionPress           AXActionName = "press"
	AXActionIncrement       AXActionName = "increment"
	AXActionDecrement       AXActionName = "decrement"
	AXActionConfirm         AXActionName = "confirm"
	AXActionCancel          AXActionName = "cancel"
	AXActionRaise           AXActionName = "raise"
	AXActionShowMenu        AXActionName = "showMenu"
	AXActionPick            AXActionName = "pick"
	AXActionScrollToVisible AXActionName = "scrollToVisible"
	AXActionShowAlternateUI AXActionName = "showAlternateUI"
	AXActionShowDefaultUI   AXActionName = "showDefaultUI"
)

var axActionNames = map[AXActionName]bool{
	AXActionPress: true, AXActionIncrement: true, AXActionDecrement: true,
	AXActionConfirm: true, AXActionCancel: true, AXActionRaise: true,
	AXActionShowMenu: true, AXActionPick: true, AXActionScrollToVisible: true,
	AXActionShowAlternateUI: true, AXActionShowDefaultUI: true,
}

// Rect is a rectangle on the screen in pixels of Screenshot, from the
// top-left corner.
type Rect = ElementTreeFrame

// WindowState is the state AXSetWindowState puts a window in.
type WindowState string

const (
	WindowStateMinimized  WindowState = "minimized"
	WindowStateFullScreen WindowState = "fullScreen"
	WindowStateNormal     WindowState = "normal"
)

// TextRange is a span of an element's text, in UTF-16 code units as
// JavaScript and NSString count them, that AXFindText found.
type TextRange struct {
	Location int `json:"location"`
	Length   int `json:"length"`
	// Frame is where the text is on the screen; nil when the app does not
	// report it.
	Frame *Rect `json:"frame,omitempty"`
}

// AXFindTextOptions configures AXFindText.
type AXFindTextOptions struct {
	// IgnoreCase matches text regardless of case.
	IgnoreCase bool
}

// AXMenuOptions configures AXSelectMenuItem and AXListMenuItems.
type AXMenuOptions struct {
	// BundleID picks the running app whose menu bar to use; empty means the
	// frontmost app.
	BundleID string
}

// MenuItem is an item of an app's menu bar, as AXListMenuItems returns it.
type MenuItem struct {
	Title   string `json:"title"`
	Enabled bool   `json:"enabled"`
	// Shortcut is the item's key equivalent, such as ⌘⇧E; empty when it has
	// none.
	Shortcut string `json:"shortcut,omitempty"`
	// Checked says a toggle item shows a checkmark.
	Checked  bool       `json:"checked,omitempty"`
	Children []MenuItem `json:"children"`
}

// MenuSelection is the menu item AXSelectMenuItem pressed.
type MenuSelection struct {
	// Path holds the titles as the app spells them.
	Path []string `json:"path"`
	// Shortcut is the item's key equivalent; empty when it has none.
	Shortcut string `json:"shortcut,omitempty"`
}

// AXWaitForElementOptions configures AXWaitForElement: Gone waits until no
// element matches instead of until one does, and Timeout, at most 60 seconds,
// defaults to 10 seconds. It is the iOS client's type.
type AXWaitForElementOptions = ios.AXWaitForElementOptions

// The AX methods act on the element the selector matches through
// Accessibility, without moving the mouse, and return that element without
// its children. An element that does not list the action in its Actions, or
// cannot take the change, fails the command with the action_failed code.

// AXAction performs one of Apple's standard Accessibility actions, for when
// the action is chosen at run time; AXPress and its siblings name each one.
// Use AXCustom for an action the app defines.
func (c *Client) AXAction(ctx context.Context, selector AccessibilitySelector, action AXActionName) (*ElementTreeNode, error) {
	if !axActionNames[action] {
		return nil, fmt.Errorf("%q is not a standard Accessibility action; use AXCustom for an app's own actions", action)
	}
	return c.axElement(ctx, string(action), &selector, nil)
}

// AXPress presses a button, menu item, checkbox or other control.
func (c *Client) AXPress(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionPress)
}

// AXIncrement increments a slider or stepper.
func (c *Client) AXIncrement(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionIncrement)
}

// AXDecrement decrements a slider or stepper.
func (c *Client) AXDecrement(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionDecrement)
}

// AXConfirm confirms the element, as Return does in a text field or a combo
// box.
func (c *Client) AXConfirm(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionConfirm)
}

// AXCancel cancels the element, as Escape does, such as a sheet or a search
// field.
func (c *Client) AXCancel(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionCancel)
}

// AXRaise brings a window to the front of its app.
func (c *Client) AXRaise(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionRaise)
}

// AXShowMenu opens the element's context menu.
func (c *Client) AXShowMenu(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionShowMenu)
}

// AXPick picks the element, such as a menu item or a pop-up button's choice.
func (c *Client) AXPick(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionPick)
}

// AXScrollToVisible scrolls the element's scroll views until it is on the
// screen.
func (c *Client) AXScrollToVisible(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionScrollToVisible)
}

// AXShowAlternateUI shows the element's alternate controls, such as the ones
// a toolbar or a notification reveals on hover.
func (c *Client) AXShowAlternateUI(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionShowAlternateUI)
}

// AXShowDefaultUI hides the controls AXShowAlternateUI showed.
func (c *Client) AXShowDefaultUI(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionShowDefaultUI)
}

// AXCustom performs an action the app defines, by the name the element's
// Actions lists it under, such as "Archive".
func (c *Client) AXCustom(ctx context.Context, selector AccessibilitySelector, name string) (*ElementTreeNode, error) {
	return c.axElement(ctx, "custom", &selector, map[string]any{"name": name})
}

// AXFocus gives the element keyboard focus.
func (c *Client) AXFocus(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.axElement(ctx, "focus", &selector, nil)
}

// AXSelect selects or deselects the element, such as a row of a table or an
// outline, or a tab.
func (c *Client) AXSelect(ctx context.Context, selector AccessibilitySelector, selected bool) (*ElementTreeNode, error) {
	return c.axElement(ctx, "select", &selector, map[string]any{"selected": selected})
}

// AXExpand opens a disclosure triangle, an outline row or a combo box.
func (c *Client) AXExpand(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.axElement(ctx, "expand", &selector, nil)
}

// AXCollapse closes a disclosure triangle, an outline row or a combo box.
func (c *Client) AXCollapse(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.axElement(ctx, "collapse", &selector, nil)
}

// AXSelectText selects length UTF-16 code units of a text element's text from
// location, as a TextRange from AXFindText gives them. A nil selector targets
// the focused element.
func (c *Client) AXSelectText(ctx context.Context, selector *AccessibilitySelector, location, length int) (*ElementTreeNode, error) {
	return c.axElement(ctx, "selectText", selector, map[string]any{"location": location, "length": length})
}

// AXReplaceText replaces a text element's selected text with text, or inserts
// it at the insertion point, without key events. A nil selector targets the
// focused element.
func (c *Client) AXReplaceText(ctx context.Context, selector *AccessibilitySelector, text string) (*ElementTreeNode, error) {
	return c.axElement(ctx, "replaceText", selector, map[string]any{"text": text})
}

// AXSetFrame moves and resizes a window to frame.
func (c *Client) AXSetFrame(ctx context.Context, selector AccessibilitySelector, frame Rect) (*ElementTreeNode, error) {
	return c.axElement(ctx, "setFrame", &selector, map[string]any{"frame": frame})
}

// AXSetWindowState minimizes a window, makes it full screen, or returns it to
// normal.
func (c *Client) AXSetWindowState(ctx context.Context, selector AccessibilitySelector, state WindowState) (*ElementTreeNode, error) {
	return c.axElement(ctx, "setWindowState", &selector, map[string]any{"state": state})
}

// AXFindText returns every occurrence, up to 100, of text in a text element's
// value, with its frame on the screen when the app reports one. A nil
// selector searches the focused element.
func (c *Client) AXFindText(ctx context.Context, selector *AccessibilitySelector, text string, opts ...AXFindTextOptions) ([]TextRange, error) {
	params := map[string]any{"text": text}
	if len(opts) > 0 && opts[0].IgnoreCase {
		params["ignoreCase"] = true
	}
	out, err := c.axPerform(ctx, "findText", selector, params, 0)
	if err != nil {
		return nil, err
	}
	return out.Ranges, nil
}

// AXSelectMenuItem presses the item at path in the menu bar, such as
// []string{"File", "Export as PDF…"}, without opening the menus. Titles match
// exactly, else regardless of case with "..." standing for "…". A missing
// title fails with the element_not_found code and a message that lists the
// titles at that level; a disabled item fails with action_failed.
func (c *Client) AXSelectMenuItem(ctx context.Context, path []string, opts ...AXMenuOptions) (*MenuSelection, error) {
	out, err := c.axPerform(ctx, "selectMenuItem", nil, menuParams(path, opts), 0)
	if err != nil {
		return nil, err
	}
	return &MenuSelection{Path: out.Path, Shortcut: out.Shortcut}, nil
}

// AXListMenuItems returns the menu items under path, or the whole menu bar
// when path is empty. Separators are left out.
func (c *Client) AXListMenuItems(ctx context.Context, path []string, opts ...AXMenuOptions) ([]MenuItem, error) {
	out, err := c.axPerform(ctx, "listMenuItems", nil, menuParams(path, opts), 0)
	if err != nil {
		return nil, err
	}
	return out.Menu, nil
}

// AXWaitForElement waits until an element matches the selector and returns
// the first match, without its children. With opts.Gone it waits until none
// matches and returns nil. The instance checks every 250 milliseconds;
// running out of time fails with the timeout code.
func (c *Client) AXWaitForElement(ctx context.Context, selector AccessibilitySelector, opts ...AXWaitForElementOptions) (*ElementTreeNode, error) {
	var o AXWaitForElementOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.Timeout == 0 {
		o.Timeout = ios.AXWaitForElementDefaultTimeout
	}
	params := map[string]any{"timeoutMs": o.Timeout.Milliseconds()}
	if o.Gone {
		params["gone"] = true
	}
	// The wait runs on the instance before it answers, so the request waits for it too.
	out, err := c.axPerform(ctx, "waitForElement", &selector, params, elementTreeTimeout+o.Timeout)
	if err != nil {
		return nil, err
	}
	return out.Element, nil
}

func menuParams(path []string, opts []AXMenuOptions) map[string]any {
	params := map[string]any{}
	if len(path) > 0 {
		params["path"] = path
	}
	if len(opts) > 0 && opts[0].BundleID != "" {
		params["bundleId"] = opts[0].BundleID
	}
	return params
}

// axPerformReply is the reply to an axPerform command; which fields are set
// depends on the action.
type axPerformReply struct {
	Element  *ElementTreeNode `json:"element"`
	Ranges   []TextRange      `json:"ranges"`
	Path     []string         `json:"path"`
	Shortcut string           `json:"shortcut"`
	Menu     []MenuItem       `json:"menu"`
}

// axPerform sends the instance's one Accessibility command, which every AX
// method goes through.
func (c *Client) axPerform(ctx context.Context, action string, selector *AccessibilitySelector, params map[string]any, timeout time.Duration) (*axPerformReply, error) {
	if params == nil {
		params = map[string]any{}
	}
	params["action"] = action
	if selector != nil {
		params["selector"] = selector
	}
	var out axPerformReply
	if err := c.call(ctx, "axPerform", params, &out, timeout); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) axElement(ctx context.Context, action string, selector *AccessibilitySelector, params map[string]any) (*ElementTreeNode, error) {
	out, err := c.axPerform(ctx, action, selector, params, 0)
	if err != nil {
		return nil, err
	}
	return out.Element, nil
}

// PersistOption persists a capture to Limrun's bucket after it stops; a nil
// TTLSeconds keeps it for the server default, 72 hours.
type PersistOption = session.PersistOption

// RecordingOptions configures StartRecording.
type RecordingOptions struct {
	// RecordingID matches [a-z0-9][a-z0-9_-]{0,63}. Generated when empty; never reused.
	RecordingID string
	// Quality is the encoder quality from 5 to 10; the server default is 5.
	Quality *int
	// Persist uploads the recording when it stops; list it with ListRecordings.
	Persist *PersistOption
}

// SaveRecordingTo says where a stopped recording goes besides the instance's
// own download URL.
type SaveRecordingTo struct {
	// PresignedURL is an HTTPS PUT URL the instance uploads the MP4 to before the stop returns.
	PresignedURL string
	// LocalPath is a file this client downloads the MP4 to.
	LocalPath string
}

// StartRecording starts recording the screen and returns the recording's ID.
// Up to eight recordings may be active or uploading at once.
func (c *Client) StartRecording(ctx context.Context, opts *RecordingOptions) (string, error) {
	body := map[string]any{}
	if opts != nil {
		if opts.RecordingID != "" {
			if err := validateRecordingID(opts.RecordingID); err != nil {
				return "", err
			}
			body["recordingId"] = opts.RecordingID
		}
		if opts.Quality != nil {
			body["quality"] = *opts.Quality
		}
		fields, err := opts.Persist.Fields()
		if err != nil {
			return "", err
		}
		for k, v := range fields {
			body[k] = v
		}
	}
	var out struct {
		RecordingID string `json:"recordingId"`
	}
	if err := c.call(ctx, "startVideoRecordingSession", body, &out, 0); err != nil {
		return "", err
	}
	return out.RecordingID, nil
}

// StopRecording stops the recording with this ID, or the latest active one
// when id is empty, and returns its download URL, which takes the instance
// token and lasts while the instance runs.
func (c *Client) StopRecording(ctx context.Context, id string, saveTo *SaveRecordingTo) (string, error) {
	params := map[string]any{}
	if id != "" {
		if err := validateRecordingID(id); err != nil {
			return "", err
		}
		params["recordingId"] = id
	}
	if saveTo != nil && saveTo.PresignedURL != "" {
		params["upload"] = map[string]string{"presignedUrl": saveTo.PresignedURL}
	}
	var out struct {
		RecordingID string `json:"recordingId"`
	}
	if err := c.call(ctx, "stopVideoRecordingSession", params, &out, recordingStopTimeout); err != nil {
		return "", err
	}
	if out.RecordingID == "" {
		out.RecordingID = id
	}
	if out.RecordingID == "" {
		return "", errors.New("the instance did not say which recording stopped")
	}
	downloadURL := c.http.URL + "/files?" + url.Values{"name": {"recording_" + out.RecordingID + ".mp4"}}.Encode()
	if saveTo != nil && saveTo.LocalPath != "" {
		if err := c.http.Download(ctx, downloadURL, saveTo.LocalPath); err != nil {
			return "", withReason(err)
		}
	}
	return downloadURL, nil
}

func validateRecordingID(id string) error {
	if !recordingIDPattern.MatchString(id) {
		return errors.New("recordingId must match ^[a-z0-9][a-z0-9_-]{0,63}$")
	}
	return nil
}

var recordingIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// LaunchMode says what LaunchApp does with an app that already runs.
type LaunchMode string

const (
	// ForegroundIfRunning brings a running app to the front. It is the default.
	ForegroundIfRunning LaunchMode = "ForegroundIfRunning"
	// RelaunchIfRunning stops a running app and starts it anew.
	RelaunchIfRunning LaunchMode = "RelaunchIfRunning"
)

// LaunchAppOptions configures LaunchApp.
type LaunchAppOptions struct {
	Mode LaunchMode
	// Arguments are the app's command-line arguments.
	Arguments []string
	// Env holds environment variables for the app.
	Env map[string]string
}

// LaunchAppResult is the app LaunchApp launched or brought to the front.
type LaunchAppResult struct {
	BundleID string `json:"bundleId"`
	PID      int    `json:"pid"`
	// Launched is false when the app already ran and was brought to the front.
	Launched bool `json:"launched"`
}

// LaunchApp launches an app by bundle ID (com.example.app), name (TextEdit)
// or path (/Applications/Safari.app) and brings it to the front. An app
// launched this way has its stdout and stderr in its app log; one started any
// other way writes them nowhere. Arguments and Env apply only when the app
// starts, not when it already runs.
func (c *Client) LaunchApp(ctx context.Context, app string, opts *LaunchAppOptions) (*LaunchAppResult, error) {
	params := map[string]any{"bundleId": app}
	if opts != nil {
		if opts.Mode != "" {
			params["mode"] = opts.Mode
		}
		if opts.Arguments != nil {
			params["args"] = opts.Arguments
		}
		if opts.Env != nil {
			params["env"] = opts.Env
		}
	}
	var out LaunchAppResult
	if err := c.call(ctx, "launchApp", params, &out, launchAppTimeout); err != nil {
		return nil, err
	}
	if out.BundleID == "" {
		out.BundleID = app
	}
	return &out, nil
}

// InstallAppOptions configures InstallApp.
type InstallAppOptions struct {
	// MD5 is the archive's checksum, which the instance checks the download against.
	MD5 string
	// LaunchMode opens the app once installed. Leave it empty to install the app
	// closed, for example to launch it with LaunchApp and its own environment. A
	// copy that runs stops while the new one installs, so either mode starts the
	// new copy.
	LaunchMode LaunchMode
}

// InstallAppResult is the app InstallApp installed.
type InstallAppResult struct {
	BundleID string `json:"bundleId"`
	// URL is the supplied URL, when installed from one.
	URL string `json:"url,omitempty"`
	// AssetName is the supplied asset name, when installed from one.
	AssetName string `json:"assetName,omitempty"`
}

// InstallApp installs a Mac app into the guest user's ~/Applications from a
// tar.gz or zip of one .app bundle at url, such as the asset
// `lim xcode build --sdk macosx --upload` publishes.
func (c *Client) InstallApp(ctx context.Context, url string, opts *InstallAppOptions) (*InstallAppResult, error) {
	if url == "" {
		return nil, errors.New("url must not be empty")
	}
	return c.installApp(ctx, map[string]any{"url": url}, opts)
}

// InstallAppByName installs an app by its exact asset name, which the instance
// resolves with its role's asset read permission.
func (c *Client) InstallAppByName(ctx context.Context, assetName string, opts *InstallAppOptions) (*InstallAppResult, error) {
	if assetName == "" {
		return nil, errors.New("assetName must not be empty")
	}
	return c.installApp(ctx, map[string]any{"assetName": assetName}, opts)
}

// installApp sends limulator's appInstallation, which the instance takes for a Mac app.
func (c *Client) installApp(ctx context.Context, params map[string]any, opts *InstallAppOptions) (*InstallAppResult, error) {
	if opts != nil {
		if opts.MD5 != "" {
			params["md5"] = opts.MD5
		}
		if opts.LaunchMode != "" {
			params["launchMode"] = opts.LaunchMode
		}
	}
	var out InstallAppResult
	if err := c.call(ctx, "appInstallation", params, &out, installAppTimeout); err != nil {
		return nil, err
	}
	return &out, nil
}

// TerminateApp stops every process of an app. It succeeds when the app is not running.
func (c *Client) TerminateApp(ctx context.Context, bundleID string) error {
	return c.call(ctx, "terminateApp", map[string]string{"bundleId": bundleID}, nil, 0)
}

// AppLogTail returns the last lines of an app's log: its stdout and stderr
// when LaunchApp started it, and what it wrote to the unified log in the past
// hour, in time order. For an app that is not Apple's, Apple's frameworks'
// messages are left out.
func (c *Client) AppLogTail(ctx context.Context, bundleID string, lines int) (string, error) {
	var out struct {
		Logs string `json:"logs"`
	}
	if err := c.call(ctx, "appLogTail", map[string]any{"bundleId": bundleID, "lines": lines}, &out, 0); err != nil {
		return "", err
	}
	return out.Logs, nil
}

// StreamAppLog follows an app's log, as AppLogTail reads it, one line per
// entry, over the instance's /app-logs/stream server-sent events. A refused
// request, or the instance ending the stream, ends it with an error on Err.
func (c *Client) StreamAppLog(ctx context.Context, bundleID string) *session.Stream[string] {
	return session.StartFuncStream(ctx, func(ctx context.Context, emit func(string) error) error {
		body, err := applog.Open(ctx, c.http, bundleID)
		if err != nil {
			return withReason(err)
		}
		defer body.Close()
		return applog.Read(body, emit)
	})
}

// StartAppLogCapture starts capturing an app's logs. One app log capture runs
// at a time. With persist, the capture is uploaded when it stops or the
// instance terminates; list it with ListAppLogs.
func (c *Client) StartAppLogCapture(ctx context.Context, bundleID string, persist *PersistOption) error {
	if bundleID == "" {
		return errors.New("bundleId must be a non-empty string")
	}
	params, err := persist.Fields()
	if err != nil {
		return err
	}
	params["bundleId"] = bundleID
	return c.call(ctx, "startAppLogCapture", params, nil, 0)
}

// StopAppLogCapture stops the active app log capture.
func (c *Client) StopAppLogCapture(ctx context.Context) error {
	return c.call(ctx, "stopAppLogCapture", nil, nil, captureStopTimeout)
}

// StartEventCapture starts capturing the coalesced event log of clicks,
// scrolls and keys sent to the screen. Typing is logged as a count of
// characters, never their content.
func (c *Client) StartEventCapture(ctx context.Context, persist *PersistOption) error {
	params, err := persist.Fields()
	if err != nil {
		return err
	}
	return c.call(ctx, "startEventCapture", params, nil, 0)
}

// StopEventCapture stops the active event capture.
func (c *Client) StopEventCapture(ctx context.Context) error {
	return c.call(ctx, "stopEventCapture", nil, nil, captureStopTimeout)
}

// StartPerformanceCapture starts saving the running apps' performance samples.
// The capture always persists, kept for ttlSeconds or the server default of
// 72 hours when nil; list it with ListPerformanceCaptures.
func (c *Client) StartPerformanceCapture(ctx context.Context, ttlSeconds *int64) error {
	params := map[string]any{}
	if ttlSeconds != nil {
		if *ttlSeconds <= 0 {
			return errors.New("ttlSeconds must be a positive integer")
		}
		params["ttlSeconds"] = *ttlSeconds
	}
	return c.call(ctx, "startPerformanceCapture", params, nil, 0)
}

// StopPerformanceCapture stops the active performance capture and uploads it.
func (c *Client) StopPerformanceCapture(ctx context.Context) error {
	return c.call(ctx, "stopPerformanceCapture", nil, nil, captureStopTimeout)
}

// StreamAppLogCapture tails the live app log capture. On connect the instance
// replays its recent lines, and a dropped connection resumes where it left off.
func (c *Client) StreamAppLogCapture(ctx context.Context) *session.Stream[session.LogLine] {
	return session.StartStream[session.LogLine](ctx, c.http.HTTPClient, c.http.URL+"/session/applogs/events", c.http.Token)
}

// StreamEventCapture tails the live event capture.
func (c *Client) StreamEventCapture(ctx context.Context) *session.Stream[session.Event] {
	return session.StartStream[session.Event](ctx, c.http.HTTPClient, c.http.URL+"/session/events/events", c.http.Token)
}

// StreamPerformance tails the running apps' samples, about once a second; no
// capture is needed. On connect the instance replays its recent samples.
func (c *Client) StreamPerformance(ctx context.Context) *session.Stream[session.PerformanceSample] {
	return session.StartStream[session.PerformanceSample](ctx, c.http.HTTPClient, c.http.URL+"/session/performance/events", c.http.Token)
}

// A stop answers once its persisted capture or recording is uploaded, which
// grows with its length.
const (
	captureStopTimeout   = 300 * time.Second
	recordingStopTimeout = 180 * time.Second
	// A first launch or a relaunch can take longer than the default, as on iOS.
	launchAppTimeout = 90 * time.Second
	// installAppTimeout covers downloading the whole archive before the install.
	installAppTimeout = 10 * time.Minute
	// The instance waits up to 10 seconds for the prompt to close, after it has
	// typed into it.
	acceptAuthDialogTimeout = 60 * time.Second
	// The instance applies all of SetPermissions' changes in one pass.
	setPermissionsTimeout = 60 * time.Second
	// elementTreeTimeout is before any idle wait, as on iOS.
	elementTreeTimeout = 30 * time.Second
	// The server scrolls the element into view first, as on iOS.
	tapElementTimeout = 90 * time.Second
)

// call sends a command on the signaling WebSocket and decodes its reply into out.
func (c *Client) call(ctx context.Context, kind string, params, out any, timeout time.Duration) error {
	data, err := c.signal.Call(ctx, kind, params, timeout)
	if err != nil {
		var rejected *control.CommandError
		if errors.As(err, &rejected) {
			return &CommandError{Message: rejected.Message, Code: rejected.Code, Written: rejected.Written}
		}
		return err
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// handleMessage passes a restore's progress to its RestoreSnapshot call.
func (c *Client) handleMessage(data json.RawMessage) bool {
	var msg struct {
		Type     string            `json:"type"`
		ID       string            `json:"id"`
		Progress *SnapshotProgress `json:"progress"`
	}
	if json.Unmarshal(data, &msg) != nil {
		return false
	}
	if msg.Type == "simulatorsChanged" {
		c.simulatorsChanged(data)
		return true
	}
	if msg.Type != "restoreSnapshotProgress" {
		return false
	}
	if f, ok := c.restores.Load(msg.ID); ok && msg.Progress != nil {
		f.(func(SnapshotProgress))(*msg.Progress)
	}
	return true
}

// withReason makes an error read as the server's reason rather than raw JSON.
func withReason(err error) error { return direct.WithReason(err) }
