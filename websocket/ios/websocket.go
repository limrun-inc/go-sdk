// Package ios provides a client for interacting with Limrun iOS instances
// via WebSocket connection. It supports all simulator control operations including
// screenshots, element interactions, typing, and more.
package ios

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/internal/proxy"

	"github.com/limrun-inc/go-sdk/internal/control"
	"github.com/limrun-inc/go-sdk/internal/token"
)

// Common errors returned by the client.
var (
	ErrNotConnected    = control.ErrNotConnected
	ErrConnectionClose = control.ErrClosed
)

// AccessibilitySelector defines criteria for finding accessibility elements.
// All non-empty fields must match for an element to be selected.
type AccessibilitySelector struct {
	AccessibilityID string `json:"accessibilityId,omitempty"`
	Label           string `json:"label,omitempty"`
	LabelContains   string `json:"labelContains,omitempty"`
	ElementType     string `json:"elementType,omitempty"`
	Title           string `json:"title,omitempty"`
	TitleContains   string `json:"titleContains,omitempty"`
	Value           string `json:"value,omitempty"`
}

// AccessibilityPoint represents a point on the screen.
type AccessibilityPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// ElementTreeFrame is the bounding box of an accessibility element.
type ElementTreeFrame struct {
	Height float64 `json:"height"`
	Width  float64 `json:"width"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
}

// ElementTreeNode is a single node in the accessibility hierarchy.
type ElementTreeNode struct {
	AXFrame         string            `json:"AXFrame"`
	AXLabel         *string           `json:"AXLabel,omitempty"`
	AXUniqueID      *string           `json:"AXUniqueId,omitempty"`
	AXValue         *string           `json:"AXValue,omitempty"`
	Children        []ElementTreeNode `json:"children,omitempty"`
	ContentRequired bool              `json:"content_required"`
	CustomActions   []string          `json:"custom_actions"`
	Enabled         bool              `json:"enabled"`
	Frame           ElementTreeFrame  `json:"frame"`
	Help            *string           `json:"help,omitempty"`
	PID             int               `json:"pid"`
	Role            string            `json:"role"`
	RoleDescription string            `json:"role_description"`
	Subrole         *string           `json:"subrole,omitempty"`
	Title           *string           `json:"title,omitempty"`
	Traits          []string          `json:"traits"`
	Type            string            `json:"type"`
}

// ScreenshotData contains the result of a screenshot operation.
type ScreenshotData struct {
	Base64 string  // Base64-encoded JPEG image data
	Width  float64 // Width in points
	Height float64 // Height in points
}

// TapElementResult contains information about a tapped element.
type TapElementResult struct {
	Method       string `json:"method"`
	ElementLabel string
	ElementType  string
}

// ElementResult contains information about an element after an operation.
type ElementResult struct {
	ElementLabel string
}

// InstalledApp represents an installed application on the simulator.
type InstalledApp struct {
	BundleID    string `json:"bundleId"`
	Name        string `json:"name"`
	InstallType string `json:"installType"`
	// PID is the app's process ID at query time; nil when the app is not running.
	PID  *int   `json:"pid,omitempty"`
	Icon string `json:"icon,omitempty"`
	// InstalledAt is when the current build was installed, in epoch milliseconds, from the
	// simulator's own install record. Installing an update or restoring a snapshot resets it.
	// nil for system apps and when the simulator recorded no install.
	InstalledAt *float64 `json:"installedAt,omitempty"`
}

// LsofEntry represents an open file entry.
type LsofEntry struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

// AppInstallationResult contains the result of a successful app installation.
type AppInstallationResult struct {
	URL       string // The supplied URL; empty for an install by asset name
	AssetName string // The supplied asset name, when used
	BundleID  string // Bundle ID of the installed app (always set on success)
}

// LaunchMode specifies how to launch an app after installation.
type LaunchMode string

const (
	// LaunchModeForegroundIfRunning brings the app to foreground if already running, otherwise launches it.
	LaunchModeForegroundIfRunning LaunchMode = "ForegroundIfRunning"
	// LaunchModeRelaunchIfRunning kills and relaunches the app if already running.
	LaunchModeRelaunchIfRunning LaunchMode = "RelaunchIfRunning"
	// LaunchModeFailIfRunning fails if the app is already running.
	LaunchModeFailIfRunning LaunchMode = "FailIfRunning"
)

// AppInstallationOptions configures app installation behavior.
type AppInstallationOptions struct {
	Timeout time.Duration
	// MD5 hash for caching - if provided and matches cached version, skips download
	MD5 string
	// LaunchMode after installation. Leave empty to not launch after installation.
	LaunchMode LaunchMode
}

// Option configures a Client.
type Option func(*Client)

// WithLogger sets a custom logger. Defaults to slog.Default().
func WithLogger(logger *slog.Logger) Option {
	return func(c *Client) {
		c.logger = logger
	}
}

// WithHTTPClient sets a custom *http.Client used for the HTTP-based methods
// (Cp, StoreKit config, SoftReset, recording download). The default client
// honors HTTP proxy environment variables.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		c.httpClient = client
	}
}

// WithWebSocketDialer sets the dialer for WebSocket connections, including reconnects
// and tunnels. Use NetDialContext on the dialer to enforce an address policy.
// A nil dialer uses the SDK default. A custom dialer controls its own proxy settings.
// Configure the dialer before use and do not modify it while the client is active.
func WithWebSocketDialer(dialer *websocket.Dialer) Option {
	return func(c *Client) { c.websocketDialer = dialer }
}

// WithTokenSource sets the function that returns the current instance token. It wins over the token
// given to the client. It runs for every request, connection and reconnect, so return a token you
// already hold while it is valid. An error counts as a failed attempt.
func WithTokenSource(source func(context.Context) (string, error)) Option {
	return func(c *Client) { c.tokenSource = source }
}

// Client is a WebSocket client for interacting with a Limrun iOS instance.
type Client struct {
	apiURL          string
	token           string
	tokenSource     token.Source
	logger          *slog.Logger
	httpClient      *http.Client
	websocketDialer *websocket.Dialer

	keepAliveSessionID string

	transport         *control.Client
	reconnectAttempts int
	reconnectDelay    time.Duration
	maxReconnectDelay time.Duration
	simctlExecutions  sync.Map
	notifications     sync.Map
	requestID         atomic.Uint64
	closed            atomic.Bool
	cleanupsMu        sync.Mutex
	cleanups          []func()
}

// Orientation represents a device orientation.
type Orientation string

const (
	// OrientationPortrait sets the device to portrait mode.
	OrientationPortrait Orientation = "Portrait"
	// OrientationLandscape sets the device to landscape mode.
	OrientationLandscape Orientation = "Landscape"
)

// ScrollDirection is the direction content moves during a scroll.
type ScrollDirection string

const (
	// ScrollUp moves content up.
	ScrollUp ScrollDirection = "up"
	// ScrollDown moves content down.
	ScrollDown ScrollDirection = "down"
	// ScrollLeft moves content left.
	ScrollLeft ScrollDirection = "left"
	// ScrollRight moves content right.
	ScrollRight ScrollDirection = "right"
)

// ScrollOptions configures a Scroll call.
type ScrollOptions struct {
	// Coordinate is the starting [x, y] of the gesture. Defaults to the
	// screen center when nil.
	Coordinate *[2]float64
	// Momentum controls scroll speed and inertia in the range 0.0-1.0.
	// 0 (default) is a slow scroll with no momentum; 1 is fastest with max
	// inertia.
	Momentum float64
	Display  DuoDisplay
}

// LaunchAppRuntime is an optional runtime injected during LaunchApp. Runtime
// launches always relaunch the app so injection is applied.
type LaunchAppRuntime struct {
	// Kind identifies the runtime, e.g. "detox".
	Kind string `json:"kind"`
	// ServerURL is the runtime's server URL.
	ServerURL string `json:"serverUrl"`
	// SessionID is the runtime session identifier.
	SessionID string `json:"sessionId"`
	// Version is the optional runtime version.
	Version string `json:"version,omitempty"`
}

// LaunchAppOption configures a LaunchApp call.
type LaunchAppOption func(*launchAppConfig)

type launchAppConfig struct {
	mode    LaunchMode
	runtime *LaunchAppRuntime
	env     map[string]string
	onExit  LaunchAppExitCallback
	onHang  AppHangCallback
}

// WithLaunchMode sets the launch behavior when the app may already be running.
func WithLaunchMode(mode LaunchMode) LaunchAppOption {
	return func(c *launchAppConfig) { c.mode = mode }
}

// WithLaunchRuntime attaches a runtime to inject during launch. The launch is
// forced to RelaunchIfRunning so the runtime injection is applied.
func WithLaunchRuntime(runtime LaunchAppRuntime) LaunchAppOption {
	return func(c *launchAppConfig) { c.runtime = &runtime }
}

// CommandResult contains the result of a command execution (xcrun, xcodebuild).
type CommandResult struct {
	// Stdout is the decoded standard output of the command.
	Stdout string
	// Stderr is the decoded standard error of the command.
	Stderr string
	// ExitCode is the exit code of the command (-1 if unknown).
	ExitCode int
}

// DeviceInfo contains information about the simulator device.
type DeviceInfo struct {
	// UDID is the device UDID.
	UDID string
	// ScreenWidth is the screen width in points.
	ScreenWidth float64
	// ScreenHeight is the screen height in points.
	ScreenHeight float64
	// Model is the device model name.
	Model     string
	OSVersion string
	// Orientation is the current interface orientation (portrait,
	// portraitUpsideDown, landscapeLeft or landscapeRight), when the simulator
	// can report it.
	Orientation string
	// DisplayWidth and DisplayHeight are the current display size in points,
	// accounting for orientation. Zero when the simulator does not report them.
	DisplayWidth  float64
	DisplayHeight float64
}

// RecordingOptions configures StartRecording.
type RecordingOptions struct {
	Persist         *PersistOption
	Display         DuoDisplay
	TouchIndicators *bool
	RecordingID     string
	// Quality must be one of 5, 6, 7, 8, 9, 10. A zero value uses the server
	// default (5).
	Quality int
}

// SaveRecordingTo configures where StopRecording delivers the completed file.
type SaveRecordingTo struct {
	// PresignedURL, when set, makes the server upload the completed file there
	// before resolving.
	PresignedURL string
	// LocalPath, when set, makes the client download the completed file to that
	// path.
	LocalPath string
}

type recordingUpload struct {
	PresignedURL string `json:"presignedUrl"`
}

// request is an internal type for WebSocket requests.
type request struct {
	Extra        map[string]any      `json:"-"`
	Timeout      time.Duration       `json:"-"`
	Type         string              `json:"type"`
	ID           string              `json:"id"`
	X            float64             `json:"x,omitempty"`
	Y            float64             `json:"y,omitempty"`
	ScreenWidth  float64             `json:"screenWidth,omitempty"`
	ScreenHeight float64             `json:"screenHeight,omitempty"`
	Point        *AccessibilityPoint `json:"point,omitempty"`
	VisibleOnly  bool                `json:"visibleOnly,omitempty"`
	Source       ElementTreeSource   `json:"source,omitempty"`
	// WaitForIdleTimeoutMs is the idle wait elementTree asks the server for.
	WaitForIdleTimeoutMs int64                  `json:"waitForIdleTimeoutMs,omitempty"`
	Selector             *AccessibilitySelector `json:"selector,omitempty"`
	Text                 string                 `json:"text,omitempty"`
	PressEnter           bool                   `json:"pressEnter,omitempty"`
	Key                  string                 `json:"key,omitempty"`
	Modifiers            []string               `json:"modifiers,omitempty"`
	BundleID             string                 `json:"bundleId,omitempty"`
	URL                  string                 `json:"url,omitempty"`
	AssetName            string                 `json:"assetName,omitempty"`
	Kind                 string                 `json:"kind,omitempty"`
	Args                 []string               `json:"args,omitempty"`
	MD5                  string                 `json:"md5,omitempty"`
	LaunchMode           LaunchMode             `json:"launchMode,omitempty"`
	Mode                 LaunchMode             `json:"mode,omitempty"`
	Runtime              *LaunchAppRuntime      `json:"runtime,omitempty"`
	Orientation          Orientation            `json:"orientation,omitempty"`
	Lines                int                    `json:"lines,omitempty"`
	Direction            ScrollDirection        `json:"direction,omitempty"`
	Pixels               float64                `json:"pixels,omitempty"`
	Coordinate           []float64              `json:"coordinate,omitempty"`
	Momentum             float64                `json:"momentum,omitempty"`
	Actions              []PerformAction        `json:"actions,omitempty"`
	Quality              int                    `json:"quality,omitempty"`
	Upload               *recordingUpload       `json:"upload,omitempty"`
}

// response is an internal type for handling WebSocket responses.
type response struct {
	Type   string  `json:"type"`
	ID     string  `json:"id"`
	Error  string  `json:"error,omitempty"`
	Base64 string  `json:"base64,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
	JSON   string  `json:"json,omitempty"`
	// Keyboard and Modal stay raw so an explicit null ("none") is told from absence ("not reported").
	Keyboard     json.RawMessage       `json:"keyboard,omitempty"`
	Modal        json.RawMessage       `json:"modal,omitempty"`
	Idle         *bool                 `json:"idle,omitempty"`
	ElementLabel string                `json:"elementLabel,omitempty"`
	ElementType  string                `json:"elementType,omitempty"`
	Apps         string                `json:"apps,omitempty"`
	Files        json.RawMessage       `json:"files,omitempty"`
	URL          string                `json:"url,omitempty"`
	AssetName    string                `json:"assetName,omitempty"`
	BundleID     string                `json:"bundleId,omitempty"`
	Logs         string                `json:"logs,omitempty"`
	Results      []PerformActionResult `json:"results,omitempty"`
	// deviceInfo fields
	UDID          string  `json:"udid,omitempty"`
	ScreenWidth   float64 `json:"screenWidth,omitempty"`
	ScreenHeight  float64 `json:"screenHeight,omitempty"`
	Model         string  `json:"model,omitempty"`
	OSVersion     string  `json:"osVersion,omitempty"`
	Orientation   string  `json:"orientation,omitempty"`
	DisplayWidth  float64 `json:"displayWidth,omitempty"`
	DisplayHeight float64 `json:"displayHeight,omitempty"`
	Method        string  `json:"method,omitempty"`
	// simctlStream / command (xcrun, xcodebuild) fields
	Stdout   string `json:"stdout,omitempty"`
	Stderr   string `json:"stderr,omitempty"`
	ExitCode *int   `json:"exitCode,omitempty"`
}

// NewClient creates a new WebSocket client and connects to the given API URL.
func NewClient(apiURL, token string, opts ...Option) (*Client, error) {
	c := newClient(apiURL, token, opts...)
	if err := c.connect(); err != nil {
		return nil, err
	}
	return c, nil
}

// newClient is a Client with NewClient's defaults and opts, not yet connected. The calls that
// need only HTTP use it as it is.
func newClient(apiURL, fixed string, opts ...Option) *Client {
	c := &Client{
		apiURL:             apiURL,
		token:              fixed,
		logger:             slog.Default(),
		httpClient:         proxy.Client(),
		keepAliveSessionID: newSessionID(),
		reconnectAttempts:  6,
	}
	for _, opt := range opts {
		opt(c)
	}
	c.httpClient = token.HTTPClient(c.httpClient, c.tokenSource)
	return c
}

// signalingURL converts an http(s) API URL into the ws(s) signaling endpoint
// URL, including the auth token query parameter.
func signalingURL(apiURL, token string) (string, error) {
	wsURL := strings.Replace(strings.Replace(apiURL, "https://", "wss://", 1), "http://", "ws://", 1)

	u, err := url.Parse(wsURL)
	if err != nil {
		return "", fmt.Errorf("invalid API URL: %w", err)
	}
	u = u.JoinPath("signaling")
	q := u.Query()
	q.Set("token", token)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// newSessionID returns a random hex identifier, falling back to a
// timestamp-based value if the system RNG is unavailable.
func newSessionID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("go-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (c *Client) connect() error {
	endpoint, err := signalingURL(c.apiURL, c.token)
	if err != nil {
		return err
	}
	c.transport, err = control.New(context.Background(), endpoint, control.Options{TokenSource: c.tokenSource, Dialer: c.websocketDialer, MaxReconnectAttempts: c.reconnectAttempts, ReconnectDelay: c.reconnectDelay, MaxReconnectDelay: c.maxReconnectDelay, OnMessage: c.handleMessage, OnDisconnect: c.failExecutions, OnPermanentDisconnect: func() { c.notifications.Range(func(k, v any) bool { c.notifications.Delete(k); return true }) }})
	return err
}
func (c *Client) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	c.notifications.Range(func(k, v any) bool { c.notifications.Delete(k); return true })
	c.cleanupsMu.Lock()
	cleanups := c.cleanups
	c.cleanups = nil
	c.cleanupsMu.Unlock()
	for _, f := range cleanups {
		f()
	}
	if c.transport == nil {
		return nil
	}
	return c.transport.Close()
}
func (c *Client) Disconnect() error { return c.Close() }
func (c *Client) failExecutions(err error) {
	c.simctlExecutions.Range(func(k, v any) bool { v.(*SimctlCmd).handleError(err); c.simctlExecutions.Delete(k); return true })
}
func (c *Client) handleMessage(data json.RawMessage) bool {
	var msg struct {
		Type     string `json:"type"`
		ID       string `json:"id"`
		Stdout   string `json:"stdout"`
		Stderr   string `json:"stderr"`
		ExitCode *int   `json:"exitCode"`
		Error    string `json:"error"`
	}
	if json.Unmarshal(data, &msg) != nil {
		return false
	}
	if msg.Type == "appExit" || msg.Type == "appHang" {
		c.handleNotification(data)
		return true
	}
	if v, ok := c.simctlExecutions.Load(msg.ID); ok {
		cmd := v.(*SimctlCmd)
		if msg.Error != "" {
			cmd.handleError(errors.New(msg.Error))
			c.simctlExecutions.Delete(msg.ID)
			return true
		}
		if msg.Type == "simctlStream" {
			stdout, _ := decodeBase64(msg.Stdout)
			stderr, _ := decodeBase64(msg.Stderr)
			cmd.handleOutput(stdout, stderr, msg.ExitCode)
			if msg.ExitCode != nil {
				c.simctlExecutions.Delete(msg.ID)
			}
			return true
		}
	}
	return false
}
func (c *Client) call(ctx context.Context, kind string, params any, out any, timeout time.Duration) error {
	if c.closed.Load() || c.transport == nil {
		return ErrNotConnected
	}
	data, err := c.transport.Call(ctx, kind, params, timeout)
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
func (c *Client) sendRequest(ctx context.Context, req *request) (*response, error) {
	timeout := req.Timeout
	if timeout == 0 && req.Type == "appInstallation" {
		timeout = 120 * time.Second
	}
	var res response
	err := c.call(ctx, req.Type, req, &res, timeout)
	return &res, err
}

// ============================================================================
// Client Methods
// ============================================================================

// Screenshot takes a screenshot of the current simulator screen.
func (c *Client) Screenshot(ctx context.Context, opts ...ScreenshotOptions) (*ScreenshotData, error) {
	var options ScreenshotOptions
	if len(opts) > 0 {
		options = opts[0]
	}
	var resp response
	err := c.call(ctx, "screenshot", options, &resp, 0)
	if err != nil {
		return nil, err
	}
	return &ScreenshotData{
		Base64: resp.Base64,
		Width:  resp.Width,
		Height: resp.Height,
	}, nil
}

// CommandError is a command the instance rejected. Message is the server's error text; servers
// that predate error codes leave Code and Written empty. Match it with errors.As.
type CommandError struct {
	Message string
	// Code is the reason, stable to branch on: no_focused_element, covered_by_keyboard,
	// element_not_found, ambiguous_selector, ambiguous_focus, no_usable_frame, busy,
	// invalid_request, unavailable, input_failed, internal, action_failed (an AX method's
	// element cannot take the action) or timeout (AXWaitForElement ran out of time). New
	// codes may appear.
	Code string
	// Written is set by TypeText, SetElementValue and PressKey: WrittenNone when nothing reached
	// the app, so a retry cannot double the text, and WrittenUnknown when input had started.
	Written string
}

// Values of CommandError.Written.
const (
	WrittenNone    = "none"
	WrittenUnknown = "unknown"
)

func (e *CommandError) Error() string { return e.Message }

// ElementTreeSource picks which reader answers an element tree request.
type ElementTreeSource string

const (
	// ElementTreeSourceAccessibility is the default: the tree assistive technologies see. It
	// leaves out elements the software keyboard covers and has no container types for
	// navigation bars or tab bars.
	ElementTreeSourceAccessibility ElementTreeSource = "accessibility"
	// ElementTreeSourceXCUITest is XCTest's own snapshot, the tree XCUITest queries. Navigation
	// bars, tab bars, the keyboard and alerts arrive as typed containers with their children.
	// Full-tree reads only: pass no point and no VisibleOnly. Takes about a second per read.
	ElementTreeSourceXCUITest ElementTreeSource = "xcuitest"
)

// ElementTreeOptions configures ElementTree, ElementTreeNodes and ReadElementTree.
type ElementTreeOptions struct {
	// VisibleOnly skips branches whose nonempty frames fall outside the
	// display. Full-tree reads only.
	VisibleOnly bool
	// Source picks the reader. Empty means ElementTreeSourceAccessibility.
	Source ElementTreeSource
	// WaitForIdleTimeout waits up to this long, at most 30 seconds, for the screen to settle
	// before answering: until two reads in a row match and the screen stops animating. A
	// blinking text caret does not count as activity. ElementTreeRead.Idle says whether it
	// settled in time.
	WaitForIdleTimeout time.Duration
}

// KeyboardState is the software keyboard on screen, in the element tree's coordinates.
type KeyboardState struct {
	Frame ElementTreeFrame `json:"frame"`
}

// ModalState is an alert covering the app. Kind is "system" for a system prompt, such as a
// permission request, and "app" for the app's own alert or confirmation dialog. Sheets are not
// reported.
type ModalState struct {
	Kind  string  `json:"kind"`
	Label *string `json:"label"`
}

// ElementTreeRead is an element tree together with what the server reports about the screen.
type ElementTreeRead struct {
	Tree []ElementTreeNode
	// Keyboard is the software keyboard, or nil when it is hidden. KeyboardReported is false on
	// point reads and on xcuitest reads, whose tree has XCTest's own Keyboard element.
	Keyboard         *KeyboardState
	KeyboardReported bool
	// Modal is the alert covering the app, or nil when there is none. ModalReported is true on
	// xcuitest reads only.
	Modal         *ModalState
	ModalReported bool
	// Idle says whether the screen settled in time; nil unless WaitForIdleTimeout was set.
	Idle *bool
}

// FocusedElement is where typed text would go.
type FocusedElement struct {
	// Element is the element that reports focus, or nil when none does.
	Element *ElementTreeNode
	// Keyboard is the software keyboard, or nil when it is hidden. A keyboard with no element
	// means the focused input is under the keyboard, which iOS leaves out of the tree: TypeText
	// still reaches it, and SetElementValue fails with the covered_by_keyboard code.
	Keyboard *KeyboardState
}

func elementTreeRequest(point *AccessibilityPoint, opts []ElementTreeOptions) *request {
	req := &request{Type: "elementTree", Point: point}
	if len(opts) > 0 {
		req.VisibleOnly = opts[0].VisibleOnly
		req.Source = opts[0].Source
		req.WaitForIdleTimeoutMs = opts[0].WaitForIdleTimeout.Milliseconds()
		// The idle wait runs on the server before it answers, so the request waits for it too.
		req.Timeout = 30*time.Second + opts[0].WaitForIdleTimeout
	}
	return req
}

// ElementTree returns the raw accessibility hierarchy JSON of the current
// screen. Pass a non-nil point to query the element at that specific location.
func (c *Client) ElementTree(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) (string, error) {
	resp, err := c.sendRequest(ctx, elementTreeRequest(point, opts))
	if err != nil {
		return "", err
	}
	return resp.JSON, nil
}

// ReadElementTree returns the parsed element tree with the software keyboard, the alert
// covering the app, and whether the screen settled.
func (c *Client) ReadElementTree(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) (*ElementTreeRead, error) {
	resp, err := c.sendRequest(ctx, elementTreeRequest(point, opts))
	if err != nil {
		return nil, err
	}
	read := &ElementTreeRead{Idle: resp.Idle}
	if resp.JSON != "" {
		if err := json.Unmarshal([]byte(resp.JSON), &read.Tree); err != nil {
			return nil, fmt.Errorf("parse element tree: %w", err)
		}
	}
	if read.KeyboardReported, err = decodeNullable(resp.Keyboard, &read.Keyboard); err != nil {
		return nil, fmt.Errorf("parse keyboard: %w", err)
	}
	if read.ModalReported, err = decodeNullable(resp.Modal, &read.Modal); err != nil {
		return nil, fmt.Errorf("parse modal: %w", err)
	}
	return read, nil
}

// FocusedElement returns the element typed text would go to, and the software keyboard.
func (c *Client) FocusedElement(ctx context.Context) (*FocusedElement, error) {
	var resp struct {
		JSON     *string        `json:"json"`
		Keyboard *KeyboardState `json:"keyboard"`
	}
	if err := c.call(ctx, "focusedElement", nil, &resp, 0); err != nil {
		return nil, err
	}
	focus := &FocusedElement{Keyboard: resp.Keyboard}
	if resp.JSON != nil {
		if err := json.Unmarshal([]byte(*resp.JSON), &focus.Element); err != nil {
			return nil, fmt.Errorf("parse focused element: %w", err)
		}
	}
	return focus, nil
}

// decodeNullable decodes a field that is absent when not reported and null when reported empty.
func decodeNullable[T any](raw json.RawMessage, out **T) (bool, error) {
	if len(raw) == 0 {
		return false, nil
	}
	if string(raw) == "null" {
		return true, nil
	}
	*out = new(T)
	return true, json.Unmarshal(raw, *out)
}

// ElementTreeNodes returns the parsed accessibility hierarchy of the current
// screen. Pass a non-nil point to query the element at that specific location.
func (c *Client) ElementTreeNodes(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) ([]ElementTreeNode, error) {
	raw, err := c.ElementTree(ctx, point, opts...)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	var nodes []ElementTreeNode
	if err := json.Unmarshal([]byte(raw), &nodes); err != nil {
		return nil, fmt.Errorf("parse element tree: %w", err)
	}
	return nodes, nil
}

// Tap simulates a tap at the specified coordinates, interpreted in the
// device's native screen dimensions.
func (c *Client) Tap(ctx context.Context, x, y float64) error {
	_, err := c.sendRequest(ctx, &request{Type: "tap", X: x, Y: y})
	return err
}

// TapWithScreenSize taps at coordinates given in an explicit coordinate space.
// Use this when coordinates are in a different coordinate space than the
// device's native dimensions.
func (c *Client) TapWithScreenSize(ctx context.Context, x, y, screenWidth, screenHeight float64) error {
	_, err := c.sendRequest(ctx, &request{Type: "tap", X: x, Y: y, ScreenWidth: screenWidth, ScreenHeight: screenHeight})
	return err
}

// TapElement taps an accessibility element matching the selector.
func (c *Client) TapElement(ctx context.Context, selector AccessibilitySelector, opts ...TapElementOptions) (*TapElementResult, error) {
	if len(opts) > 0 {
		return c.tapElementWithOptions(ctx, selector, opts[0])
	}
	return c.tapElementWithOptions(ctx, selector, TapElementOptions{})
}

// IncrementElement increments an accessibility element (useful for sliders, steppers).
func (c *Client) IncrementElement(ctx context.Context, selector AccessibilitySelector) (*ElementResult, error) {
	resp, err := c.sendRequest(ctx, &request{Type: "incrementElement", Selector: &selector})
	if err != nil {
		return nil, err
	}
	return &ElementResult{ElementLabel: resp.ElementLabel}, nil
}

// DecrementElement decrements an accessibility element (useful for sliders, steppers).
func (c *Client) DecrementElement(ctx context.Context, selector AccessibilitySelector) (*ElementResult, error) {
	resp, err := c.sendRequest(ctx, &request{Type: "decrementElement", Selector: &selector})
	if err != nil {
		return nil, err
	}
	return &ElementResult{ElementLabel: resp.ElementLabel}, nil
}

// SetElementValue sets the value of an accessibility element.
func (c *Client) SetElementValue(ctx context.Context, text string, selectors ...AccessibilitySelector) (*ElementResult, error) {
	params := map[string]any{"text": text}
	if len(selectors) > 0 {
		params["selector"] = selectors[0]
	} else {
		params["focused"] = true
	}
	var resp response
	err := c.call(ctx, "setElementValue", params, &resp, 0)
	if err != nil {
		return nil, err
	}
	return &ElementResult{ElementLabel: resp.ElementLabel}, nil
}

// TypeText types text into the currently focused input field.
func (c *Client) TypeText(ctx context.Context, text string, pressEnter bool, opts ...TypeTextOptions) error {
	params := map[string]any{"text": text, "pressEnter": pressEnter}
	if len(opts) > 0 && opts[0].RequireFocus != nil && !*opts[0].RequireFocus {
		params["requireFocus"] = false
	}
	err := c.call(ctx, "typeText", params, nil, 0)
	return err
}

// PressKey presses a key on the keyboard, optionally with modifiers.
func (c *Client) PressKey(ctx context.Context, key string, modifiers ...string) error {
	_, err := c.sendRequest(ctx, &request{Type: "pressKey", Key: key, Modifiers: modifiers})
	return err
}

// ToggleKeyboard toggles the on-screen software keyboard visibility. This is
// equivalent to pressing Cmd+K in the iOS Simulator.
func (c *Client) ToggleKeyboard(ctx context.Context) error {
	_, err := c.sendRequest(ctx, &request{Type: "toggleKeyboard"})
	return err
}

// SetVoiceOver turns VoiceOver, the iOS screen reader, on or off. While it is on, its cursor frames
// the current element on the screen. Taps still activate elements.
func (c *Client) SetVoiceOver(ctx context.Context, enabled bool) error {
	return c.call(ctx, "setVoiceOver", map[string]any{"enabled": enabled}, nil, 60*time.Second)
}

// LaunchApp launches an installed app by bundle identifier.
//
// By default the app is brought to the foreground if already running. Pass
// WithLaunchMode to change this, or WithLaunchRuntime to inject a runtime
// (which forces RelaunchIfRunning).
func (c *Client) LaunchApp(ctx context.Context, bundleID string, opts ...LaunchAppOption) error {
	var cfg launchAppConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	mode := cfg.mode
	if cfg.runtime != nil {
		if cfg.mode == LaunchModeForegroundIfRunning {
			return errors.New("launchApp runtime launches require RelaunchIfRunning so runtime injection is applied")
		}
		mode = LaunchModeRelaunchIfRunning
	}
	if mode == "" && len(cfg.env) > 0 {
		mode = LaunchModeRelaunchIfRunning
	}
	params := map[string]any{"bundleId": bundleID}
	if mode != "" {
		params["mode"] = mode
	}
	if cfg.runtime != nil {
		params["runtime"] = cfg.runtime
	}
	if cfg.env != nil {
		params["env"] = cfg.env
	}
	execID := ""
	if cfg.onExit != nil || cfg.onHang != nil {
		execID = newSessionID()
		c.registerNotification(execID, AppMonitorCallbacks{OnExit: cfg.onExit, OnHang: cfg.onHang}, false)
		params["execId"] = execID
		if cfg.onHang != nil {
			params["hangs"] = true
		}
	}
	err := c.call(ctx, "launchApp", params, nil, 0)
	if err != nil && execID != "" {
		c.notifications.Delete(execID)
	}
	return err
}

// TerminateApp terminates a running app by bundle identifier. It succeeds
// silently if the app is not currently running.
func (c *Client) TerminateApp(ctx context.Context, bundleID string) error {
	_, err := c.sendRequest(ctx, &request{Type: "terminateApp", BundleID: bundleID})
	return err
}

// AppLogTail returns the last N lines of an app's logs (combined stdout/stderr).
// The line count is clamped to the server limit.
func (c *Client) AppLogTail(ctx context.Context, bundleID string, lines int) (string, error) {
	resp, err := c.sendRequest(ctx, &request{Type: "appLogTail", BundleID: bundleID, Lines: lines})
	if err != nil {
		return "", err
	}
	return resp.Logs, nil
}

// ListApps returns a list of installed apps on the simulator.
func (c *Client) ListApps(ctx context.Context) ([]InstalledApp, error) {
	resp, err := c.sendRequest(ctx, &request{Type: "listApps"})
	if err != nil {
		return nil, err
	}
	var apps []InstalledApp
	if err := json.Unmarshal([]byte(resp.Apps), &apps); err != nil {
		return nil, fmt.Errorf("parse apps: %w", err)
	}
	return apps, nil
}

// OpenURL opens a URL in the simulator.
func (c *Client) OpenURL(ctx context.Context, urlStr string) error {
	_, err := c.sendRequest(ctx, &request{Type: "openUrl", URL: urlStr})
	return err
}

// InstallApp installs an app from a URL (supports .ipa or .app files, optionally zipped).
// Returns the installation result with bundle ID on success.
func (c *Client) InstallApp(ctx context.Context, urlStr string, opts *AppInstallationOptions) (*AppInstallationResult, error) {
	return c.installApp(ctx, &request{Type: "appInstallation", URL: urlStr}, opts)
}

// InstallAppByName installs an asset using the instance's delegated read permission.
// It sends the exact asset name to the instance without calling Asset Storage.
func (c *Client) InstallAppByName(ctx context.Context, assetName string, opts *AppInstallationOptions) (*AppInstallationResult, error) {
	if assetName == "" {
		return nil, errors.New("assetName must not be empty")
	}
	return c.installApp(ctx, &request{Type: "appInstallation", AssetName: assetName}, opts)
}

func (c *Client) installApp(ctx context.Context, req *request, opts *AppInstallationOptions) (*AppInstallationResult, error) {
	if opts != nil {
		req.Timeout = opts.Timeout
		req.MD5 = opts.MD5
		req.LaunchMode = opts.LaunchMode
	}
	resp, err := c.sendRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	return &AppInstallationResult{
		URL:       resp.URL,
		AssetName: resp.AssetName,
		BundleID:  resp.BundleID,
	}, nil
}

// Lsof lists open Unix sockets on the instance.
func (c *Client) Lsof(ctx context.Context) ([]LsofEntry, error) {
	resp, err := c.sendRequest(ctx, &request{Type: "listOpenFiles", Kind: "unix"})
	if err != nil {
		return nil, err
	}
	var files []LsofEntry
	if err := json.Unmarshal(resp.Files, &files); err != nil {
		return nil, fmt.Errorf("parse files: %w", err)
	}
	return files, nil
}

// SetOrientation sets the device orientation.
// Valid orientations are OrientationPortrait and OrientationLandscape.
func (c *Client) SetOrientation(ctx context.Context, orientation Orientation) error {
	_, err := c.sendRequest(ctx, &request{Type: "setOrientation", Orientation: orientation})
	return err
}

// Scroll scrolls in the given direction by the specified number of pixels
// (the finger movement distance). Pass opts to set the starting coordinate or
// momentum; a nil opts uses the screen center with no momentum.
func (c *Client) Scroll(ctx context.Context, direction ScrollDirection, pixels float64, opts *ScrollOptions) error {
	req := &request{Type: "scroll", Direction: direction, Pixels: pixels}
	if opts != nil {
		if opts.Coordinate != nil {
			req.Coordinate = []float64{opts.Coordinate[0], opts.Coordinate[1]}
		}
		req.Momentum = opts.Momentum
		if opts.Display != "" {
			req.Extra = map[string]any{"display": opts.Display}
		}
	}
	_, err := c.sendRequest(ctx, req)
	return err
}

// StartRecording starts recording simulator video. Use StopRecording to stop.
// When opts.Quality is set it must be one of 5, 6, 7, 8, 9, or 10.
func (c *Client) StartRecording(ctx context.Context, opts *RecordingOptions) error {
	params, err := recordingFields(opts)
	if err != nil {
		return err
	}
	return c.call(ctx, "startVideoRecording", params, nil, 0)
}

// KeepAlive sends an application-level keepAlive message on the control
// websocket. It is fire-and-forget and does not wait for a response.
func (c *Client) KeepAlive() error {
	if c.closed.Load() || c.transport == nil {
		return ErrNotConnected
	}
	return c.transport.Send(map[string]any{"type": "keepAlive", "sessionId": c.keepAliveSessionID})
}

// Xcrun runs an xcrun command with the given arguments and returns the
// complete output once it finishes (non-streaming).
//
// Only the following flags are allowed (validated server-side): --sdk <value>,
// --show-sdk-version, --show-sdk-build-version, --show-sdk-platform-version.
func (c *Client) Xcrun(ctx context.Context, args ...string) (*CommandResult, error) {
	return c.runCommand(ctx, "xcrun", args)
}

// Xcodebuild runs an xcodebuild command with the given arguments and returns
// the complete output once it finishes (non-streaming). Only -version is
// allowed (validated server-side).
func (c *Client) Xcodebuild(ctx context.Context, args ...string) (*CommandResult, error) {
	return c.runCommand(ctx, "xcodebuild", args)
}

func (c *Client) runCommand(ctx context.Context, msgType string, args []string) (*CommandResult, error) {
	resp, err := c.sendRequest(ctx, &request{Type: msgType, Args: args})
	if err != nil {
		return nil, err
	}
	stdout, err := decodeBase64(resp.Stdout)
	if err != nil {
		return nil, fmt.Errorf("decode stdout: %w", err)
	}
	stderr, err := decodeBase64(resp.Stderr)
	if err != nil {
		return nil, fmt.Errorf("decode stderr: %w", err)
	}
	exitCode := -1
	if resp.ExitCode != nil {
		exitCode = *resp.ExitCode
	}
	return &CommandResult{Stdout: string(stdout), Stderr: string(stderr), ExitCode: exitCode}, nil
}

func decodeBase64(s string) ([]byte, error) {
	if s == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

// DeviceInfo fetches information about the simulator device (UDID, screen
// dimensions, and model).
func (c *Client) DeviceInfo(ctx context.Context) (*DeviceInfo, error) {
	resp, err := c.sendRequest(ctx, &request{Type: "deviceInfo"})
	if err != nil {
		return nil, err
	}
	return &DeviceInfo{
		UDID:          resp.UDID,
		ScreenWidth:   resp.ScreenWidth,
		ScreenHeight:  resp.ScreenHeight,
		Model:         resp.Model,
		OSVersion:     resp.OSVersion,
		Orientation:   resp.Orientation,
		DisplayWidth:  resp.DisplayWidth,
		DisplayHeight: resp.DisplayHeight,
	}, nil
}

// Simctl creates a new SimctlCmd to run the given simctl arguments.
// The provided context is used to kill the process (by calling Kill)
// if the context becomes done before the command completes on its own.
//
// Example (similar to os/exec):
//
//	// Simple: capture output
//	output, err := client.Simctl(ctx, "listapps", "booted").Output()
//
//	// Stream output
//	cmd := client.Simctl(ctx, "launch", "booted", "com.example.app")
//	cmd.Stdout = os.Stdout
//	cmd.Stderr = os.Stderr
//	err := cmd.Run()
//
//	// With timeout (auto-kills when context expires)
//	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
//	defer cancel()
//	output, err := client.Simctl(ctx, "spawn", "booted", "log", "stream").Output()
//
//	// With pipes
//	cmd := client.Simctl(ctx, "listapps", "booted")
//	stdout, _ := cmd.StdoutPipe()
//	cmd.Start()
//	io.Copy(os.Stdout, stdout)
//	cmd.Wait()
func (c *Client) Simctl(ctx context.Context, args ...string) *SimctlCmd {
	return &SimctlCmd{
		Args:   args,
		client: c,
		ctx:    ctx,
	}
}

// MarshalJSON retains required zero coordinates, empty strings and empty batches.
func (r request) MarshalJSON() ([]byte, error) {
	type plain request
	b, err := json.Marshal(plain(r))
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err = json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	switch r.Type {
	case "tap":
		m["x"] = r.X
		m["y"] = r.Y
	case "setElementValue", "typeText":
		m["text"] = r.Text
	case "scroll":
		m["pixels"] = r.Pixels
	case "performActions":
		if r.Actions == nil {
			m["actions"] = []PerformAction{}
		} else {
			m["actions"] = r.Actions
		}
	}
	for k, v := range r.Extra {
		m[k] = v
	}
	return json.Marshal(m)
}
