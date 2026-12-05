// Package windows works inside a running Windows instance: it drives the
// screen with the mouse and keyboard, lists, installs, launches and stops apps,
// runs commands in PowerShell or cmd, and trusts CA certificates.
//
// Commands go over the instance's signaling WebSocket, as on macOS, which
// NewClient opens and keeps open, reconnecting when it drops. Close it when
// done.
package windows

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/limrun-inc/go-sdk/build"
	"github.com/limrun-inc/go-sdk/internal/control"
	"github.com/limrun-inc/go-sdk/internal/direct"
)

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
	ModifierAlt     Modifier = "alt"
	// ModifierMeta holds the Windows key. With C, V, X, A or Z it sends
	// Control instead, so copy, paste, cut, select all and undo work as
	// shortcuts written for macOS expect.
	ModifierMeta Modifier = "meta"
)

// TapOptions configures Tap. Button defaults to the left button.
type TapOptions struct {
	Button Button
}

// ScrollOptions configures Scroll. A positive DY scrolls down and a positive
// DX scrolls right, in pixels, which the instance turns into mouse wheel
// notches of 50 pixels, at least one for a nonzero delta. At is the point to
// scroll over; when nil the scroll happens wherever the pointer is.
type ScrollOptions struct {
	DX, DY int
	At     *Point
}

// DragOptions configures Drag. DurationMs is how long the move from start to
// end takes; when nil the instance takes 300 milliseconds.
type DragOptions struct {
	DurationMs *int
}

// InstalledApp is an app the guest's user can launch: an entry of the Start
// menu, or an installed program whose uninstall entry names its executable.
type InstalledApp struct {
	// BundleID is what LaunchApp and TerminateApp take: the executable's path
	// for a desktop app, or the AppUserModelID, which contains "!", for a
	// packaged one. It keeps the name the other platforms use.
	BundleID string `json:"bundleId"`
	Name     string `json:"name"`
	// InstallType is "system" for an app that is part of Windows, else "user".
	InstallType string `json:"installType"`
	// PID is one of the app's processes, or zero when the app is not running.
	PID int `json:"pid,omitempty"`
}

// LaunchMode says what LaunchApp does with an app that already runs.
type LaunchMode string

const (
	// ForegroundIfRunning brings a running app to the front. It is the
	// default. Windows lets a background process take the foreground only
	// sometimes, so for a desktop app this is best effort.
	ForegroundIfRunning LaunchMode = "ForegroundIfRunning"
	// RelaunchIfRunning stops a running app and starts it anew.
	RelaunchIfRunning LaunchMode = "RelaunchIfRunning"
)

// LaunchAppOptions configures LaunchApp. Arguments and Env reach desktop apps
// only, and only when the app starts; a packaged app starts through the shell,
// which passes neither.
type LaunchAppOptions struct {
	Mode LaunchMode
	// Arguments are the app's command-line arguments.
	Arguments []string
	// Env holds environment variables for the app.
	Env map[string]string
}

// LaunchAppResult is the app LaunchApp launched or brought to the front.
type LaunchAppResult struct {
	// BundleID is the app's ID, as ListApps reports it.
	BundleID string `json:"bundleId"`
	PID      int    `json:"pid"`
	// Launched is false when the app already ran.
	Launched bool `json:"launched"`
}

// InstallAppOptions configures InstallApp.
type InstallAppOptions struct {
	// MD5 is the installer's checksum, which the instance checks the download
	// against.
	MD5 string
	// LaunchMode opens the installed app. Leave it empty to install the app
	// without starting it.
	LaunchMode LaunchMode
}

// InstallAppResult is the app InstallApp installed.
type InstallAppResult struct {
	// BundleID is the ID of the first app, by name, that the install added or
	// changed the version of. It is empty when the installer added no app the
	// guest's user can launch.
	BundleID string `json:"bundleId"`
	// URL is the supplied URL.
	URL string `json:"url,omitempty"`
}

// Shell is the interpreter Exec runs a command line in.
type Shell string

const (
	// ShellPowerShell is Windows PowerShell, the default. It writes UTF-8 and
	// exits with the last native command's exit code.
	ShellPowerShell Shell = "powershell"
	ShellCmd        Shell = "cmd"
)

// ExecOptions configures Exec.
type ExecOptions struct {
	Shell Shell
	// TimeoutSeconds ends the command once it runs this long, up to a day. Zero
	// gives it ten minutes.
	TimeoutSeconds int
}

// ExecResult is a finished command's outcome.
type ExecResult struct {
	// ExitCode is the process's exit code, read as unsigned, or 124 for a
	// command that ran past its timeout.
	ExitCode int64  `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	// Truncated reports that Stdout or Stderr stops at 4 MiB.
	Truncated bool `json:"truncated"`
}

// TrustedCACertificate is a CA certificate the guest now trusts. A Windows
// instance reports only its SHA256.
type TrustedCACertificate = direct.TrustedCACertificate

// ConnectionState is the state of the client's signaling WebSocket.
type ConnectionState = control.State

// Client works inside a running Windows instance.
type Client struct {
	http   direct.Client
	signal *control.Client

	keepAliveOnce    sync.Once
	keepAliveSession string
}

// NewClient connects to a Windows instance with its API URL and token: it
// opens the instance's signaling WebSocket, which carries the screen and app
// commands. The options build.WithHTTPClient and build.WithWebSocketDialer
// apply as for the macOS client.
func NewClient(apiURL, token string, opts ...build.Option) (*Client, error) {
	apiURL = strings.TrimRight(apiURL, "/")
	var o build.ExecOptions
	for _, f := range opts {
		f(&o)
	}
	c := &Client{http: direct.Client{URL: apiURL, Token: token, HTTPClient: o.HTTPClient}}
	endpoint, err := control.URL(apiURL, token, "signaling")
	if err != nil {
		return nil, err
	}
	c.signal, err = control.New(context.Background(), endpoint, control.Options{
		Dialer:               o.WebSocketDialer,
		MaxReconnectAttempts: 6,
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

// KeepAlive sends an application-level keepAlive message on the signaling
// WebSocket. It counts as activity, so it holds off the instance's inactivity
// timeout.
func (c *Client) KeepAlive() error {
	return c.signal.Send(map[string]string{"type": "keepAlive", "sessionId": c.keepAliveID()})
}

func (c *Client) keepAliveID() string {
	c.keepAliveOnce.Do(func() { c.keepAliveSession = control.ID() })
	return c.keepAliveSession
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

// TypeText types text with key presses on the US layout. It fails, typing
// nothing, when text holds a character a US keyboard lacks.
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

// ListApps lists the apps the guest's user can launch, sorted by name.
func (c *Client) ListApps(ctx context.Context) ([]InstalledApp, error) {
	// The instance sends the list as JSON text, as the other platforms do.
	var out struct {
		Apps string `json:"apps"`
	}
	if err := c.call(ctx, "listApps", nil, &out, 0); err != nil {
		return nil, err
	}
	var apps []InstalledApp
	if err := json.Unmarshal([]byte(out.Apps), &apps); err != nil {
		return nil, fmt.Errorf("parse apps: %w", err)
	}
	return apps, nil
}

// LaunchApp launches an app by its ID from ListApps, its name, or the path of
// any executable, and brings it to the front.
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
	return &out, nil
}

// TerminateApp stops every process of an app, given as for LaunchApp: each is
// asked to close its windows, and those still running five seconds later are
// killed. It succeeds when the app is not running.
func (c *Client) TerminateApp(ctx context.Context, app string) error {
	return c.call(ctx, "terminateApp", map[string]string{"bundleId": app}, nil, 0)
}

// InstallApp downloads the installer at url, whose path ends in .msi or .exe,
// and runs it as the guest's user, with that user's administrator rights. An
// .msi installs silently. An .exe runs as is, so it must install without
// asking anything. Asking again for the same installer while it runs joins
// that install.
func (c *Client) InstallApp(ctx context.Context, url string, opts *InstallAppOptions) (*InstallAppResult, error) {
	if url == "" {
		return nil, errors.New("url must not be empty")
	}
	params := map[string]any{"url": url}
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

// Exec runs a command line in PowerShell, or in cmd when opts.Shell says so,
// as the guest's user with that user's administrator rights, in the user's
// desktop session, with empty stdin. It returns once the command exits, with
// its exit code and output. Cancelling ctx ends the command.
func (c *Client) Exec(ctx context.Context, command string, opts *ExecOptions) (*ExecResult, error) {
	body := map[string]any{"command": command}
	if opts != nil {
		if opts.Shell != "" {
			body["shell"] = opts.Shell
		}
		if opts.TimeoutSeconds != 0 {
			body["timeoutSeconds"] = opts.TimeoutSeconds
		}
	}
	var out ExecResult
	if err := c.http.JSON(ctx, http.MethodPost, "agent/exec", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddCACertificate trusts a PEM-encoded CA certificate machine-wide in the
// guest, for example the CA of an intercepting proxy you record traffic with,
// for as long as the instance runs. Adding a certificate the guest already
// trusts changes nothing.
func (c *Client) AddCACertificate(ctx context.Context, pem string) (*TrustedCACertificate, error) {
	return c.http.AddCACertificate(ctx, pem)
}

const (
	// launchAppTimeout outlasts the instance's own 30-second bound on a launch,
	// so the instance's error arrives first.
	launchAppTimeout = 90 * time.Second
	// installAppTimeout outlasts the instance's own 30-minute bound on the
	// download and the installer, for the same reason.
	installAppTimeout = 35 * time.Minute
)

// call sends a command on the signaling WebSocket and decodes its reply into out.
func (c *Client) call(ctx context.Context, kind string, params, out any, timeout time.Duration) error {
	data, err := c.signal.Call(ctx, kind, params, timeout)
	if err != nil {
		return err
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}
