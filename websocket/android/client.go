package android

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/internal/control"
	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/internal/proxy"
)

type ConnectionState = control.State
type Option func(*Client)

func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http.HTTPClient = h } }
func WithLogger(l *slog.Logger) Option     { return func(c *Client) { c.logger = l } }
func WithADBURL(url string) Option         { return func(c *Client) { c.adbURL = url } }
func WithADBPath(path string) Option       { return func(c *Client) { c.adbPath = path } }
func WithReconnect(attempts int, delay, maxDelay time.Duration) Option {
	return func(c *Client) {
		c.connectionOptions.MaxReconnectAttempts = attempts
		c.connectionOptions.ReconnectDelay = delay
		c.connectionOptions.MaxReconnectDelay = maxDelay
	}
}

// WithWebSocketDialer sets the dialer for WebSocket connections, including reconnects
// and tunnels. Use NetDialContext on the dialer to enforce an address policy.
// A nil dialer uses the SDK default. A custom dialer controls its own proxy settings.
// Configure the dialer before use and do not modify it while the client is active.
func WithWebSocketDialer(dialer *websocket.Dialer) Option {
	return func(c *Client) { c.connectionOptions.Dialer = dialer }
}

// WithTokenSource sets the function that returns the current instance token. It wins over the token
// given to the client. It runs for every request, connection and reconnect, so return a token you
// already hold while it is valid. An error counts as a failed attempt.
func WithTokenSource(source func(context.Context) (string, error)) Option {
	return func(c *Client) { c.http.TokenSource = source }
}

type assetPending struct {
	id, url string
	done    chan error
}

// appCallbacks calls one watch's callbacks in the order its events arrived, off the read loop.
type appCallbacks struct {
	on      AppMonitorCallbacks
	mu      sync.Mutex
	queue   []func(AppMonitorCallbacks)
	running bool
	stopped bool
}

// stop drops the events that wait for a callback to return, and every later one.
func (w *appCallbacks) stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopped = true
	w.queue = nil
}

func (w *appCallbacks) deliver(logger *slog.Logger, event func(AppMonitorCallbacks)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped {
		return
	}
	w.queue = append(w.queue, event)
	if w.running {
		return
	}
	w.running = true
	go func() {
		for {
			w.mu.Lock()
			if len(w.queue) == 0 {
				w.running = false
				w.mu.Unlock()
				return
			}
			next := w.queue[0]
			w.queue = w.queue[1:]
			w.mu.Unlock()
			func() {
				defer func() {
					if p := recover(); p != nil {
						logger.Error("app callback panicked", "panic", p)
					}
				}()
				next(w.on)
			}()
		}
	}()
}

type Client struct {
	transport                  *control.Client
	http                       direct.Client
	adbURL, adbPath, sessionID string
	logger                     *slog.Logger
	connectionOptions          control.Options
	callbacks                  sync.Map
	assetsMu                   sync.Mutex
	assets                     []*assetPending
}

func NewClient(apiURL, token string, opts ...Option) (*Client, error) {
	c := &Client{http: direct.Client{URL: strings.TrimRight(apiURL, "/"), Token: token, HTTPClient: proxy.Client()}, adbPath: "adb", sessionID: control.ID(), logger: slog.Default(), connectionOptions: control.Options{MaxReconnectAttempts: 6}}
	for _, opt := range opts {
		opt(c)
	}
	c.http = c.http.Renewing(c.http.TokenSource)
	c.connectionOptions.TokenSource = c.http.TokenSource
	endpoint, err := control.URL(apiURL, token, "ws")
	if err != nil {
		return nil, err
	}
	c.connectionOptions.OnMessage = c.handleMessage
	c.connectionOptions.OnDisconnect = c.failAssets
	c.connectionOptions.OnPermanentDisconnect = func() { c.callbacks.Range(func(k, v any) bool { c.callbacks.Delete(k); return true }) }
	c.transport, err = control.New(context.Background(), endpoint, c.connectionOptions)
	if err != nil {
		return nil, err
	}
	return c, nil
}
func (c *Client) Close() error {
	c.callbacks.Range(func(k, v any) bool { v.(*appCallbacks).stop(); c.callbacks.Delete(k); return true })
	return c.transport.Close()
}
func (c *Client) Disconnect() error                   { return c.Close() }
func (c *Client) GetConnectionState() ConnectionState { return c.transport.State() }
func (c *Client) OnConnectionStateChange(fn func(ConnectionState)) func() {
	return c.transport.OnStateChange(fn)
}
func (c *Client) KeepAlive() error {
	return c.transport.Send(map[string]any{"type": "keepAlive", "sessionId": c.sessionID})
}
func (c *Client) call(ctx context.Context, kind string, params any, out any, timeout time.Duration) error {
	fields := map[string]any{}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(b, &fields); err != nil {
			return err
		}
	}
	if len(fields) > 0 {
		copy := make(map[string]any, len(fields))
		for k, v := range fields {
			copy[k] = v
		}
		fields["payload"] = copy
	}
	raw, err := c.transport.Call(ctx, kind, fields, timeout)
	if err != nil {
		return err
	}
	var envelope struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
		Message string          `json:"message"`
	}
	if err = json.Unmarshal(raw, &envelope); err != nil {
		return err
	}
	if envelope.Type == "screenshotError" {
		return errors.New(envelope.Message)
	}
	if len(envelope.Payload) > 0 && string(envelope.Payload) != "null" {
		raw = envelope.Payload
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}
func (c *Client) handleMessage(data json.RawMessage) bool {
	var msg struct {
		Type   string          `json:"type"`
		ID     json.RawMessage `json:"id"`
		ExecID string          `json:"execId"`
		AppExitInfo
		Hang    *AppHangInfo `json:"hang"`
		Logs    []string     `json:"logs"`
		URL     string       `json:"url"`
		Result  string       `json:"result"`
		Message string       `json:"message"`
	}
	if json.Unmarshal(data, &msg) != nil {
		return false
	}
	switch msg.Type {
	case "appExit", "monitorExit":
		if msg.ExecID == "" || msg.PackageName == "" || msg.Reason == "" {
			return true
		}
		if watch, ok := c.callbacks.Load(msg.ExecID); ok {
			// A one-shot watch reports appExit and a monitor monitorExit.
			if msg.Type == "appExit" {
				c.callbacks.Delete(msg.ExecID)
			}
			watch.(*appCallbacks).deliver(c.logger, func(on AppMonitorCallbacks) {
				if on.OnExit != nil {
					on.OnExit(msg.Logs, msg.AppExitInfo)
				}
			})
		}
		return true
	case "appHang":
		if msg.Hang == nil {
			return true
		}
		if watch, ok := c.callbacks.Load(msg.ExecID); ok {
			hang := *msg.Hang
			hang.PackageName = msg.PackageName
			watch.(*appCallbacks).deliver(c.logger, func(on AppMonitorCallbacks) {
				if on.OnHang != nil {
					on.OnHang(hang)
				}
			})
		}
		return true
	case "assetResult":
		var id string
		if len(msg.ID) > 0 && (json.Unmarshal(msg.ID, &id) != nil || id == "") {
			return true
		}
		c.assetsMu.Lock()
		defer c.assetsMu.Unlock()
		for i, pending := range c.assets {
			// Only replies without id may use the legacy URL-order fallback.
			if id != pending.id && !(len(msg.ID) == 0 && msg.URL != "" && msg.URL == pending.url) {
				continue
			}
			c.assets = slices.Delete(c.assets, i, i+1)
			var err error
			if msg.Result != "success" {
				err = errors.New(msg.Message)
				if msg.Message == "" {
					err = fmt.Errorf("asset processing failed: %s", data)
				}
			}
			pending.done <- err
			break
		}
		return true
	}
	return false
}
func (c *Client) failAssets(err error) {
	c.assetsMu.Lock()
	defer c.assetsMu.Unlock()
	for _, pending := range c.assets {
		pending.done <- err
	}
	c.assets = nil
}
func (c *Client) Screenshot(ctx context.Context) (*ScreenshotData, error) {
	var r ScreenshotData
	if err := c.call(ctx, "screenshot", nil, &r, 0); err != nil {
		return nil, err
	}
	if r.DataURI == "" {
		return nil, errors.New("received screenshotResult without payload.dataUri")
	}
	return &r, nil
}
func (c *Client) GetElementTree(ctx context.Context, opts *ElementTreeOptions) (*ElementTreeData, error) {
	params := map[string]any{}
	timeout := 30 * time.Second
	if opts != nil {
		params["waitForIdleTimeoutMs"] = opts.WaitForIdleTimeout.Milliseconds()
		timeout += opts.WaitForIdleTimeout
	}
	r := ElementTreeData{Nodes: []ElementNode{}}
	err := c.call(ctx, "getElementTree", params, &r, timeout)
	return &r, err
}
func (c *Client) FindElement(ctx context.Context, selector Selector, limit ...int) (*FindElementResult, error) {
	n := 20
	if len(limit) > 0 {
		n = limit[0]
	}
	var r struct {
		Elements []ElementNode `json:"elements"`
		Count    *int          `json:"count"`
	}
	err := c.call(ctx, "findElement", map[string]any{"selector": selector, "limit": n}, &r, 0)
	count := len(r.Elements)
	if r.Count != nil {
		count = *r.Count
	}
	return &FindElementResult{r.Elements, count}, err
}
func (c *Client) Tap(ctx context.Context, target ElementTarget) (*TapResult, error) {
	var r TapResult
	err := c.call(ctx, "tap", target, &r, 0)
	return &r, err
}
func (c *Client) SetText(ctx context.Context, target *ElementTarget, text string) (*SetTextResult, error) {
	params := map[string]any{"text": text}
	if target != nil {
		if target.Selector != nil {
			params["selector"] = target.Selector
		}
		if target.X != nil {
			params["x"] = *target.X
		}
		if target.Y != nil {
			params["y"] = *target.Y
		}
	}
	r := SetTextResult{TextLength: len(utf16.Encode([]rune(text)))}
	err := c.call(ctx, "setText", params, &r, 0)
	return &r, err
}

// PressKey presses an Android key, optionally with modifiers. key is a
// case-insensitive name such as "BACK", "ENTER", "BACKSPACE" or "LEFT", any
// single US keyboard character such as "a", "4" or "@", or a full Android
// constant such as "KEYCODE_TAB". A single digit types that digit: for Back,
// pass "BACK", not "4".
func (c *Client) PressKey(ctx context.Context, key string, modifiers ...string) (*PressKeyResult, error) {
	params := map[string]any{"keyName": key}
	if modifiers != nil {
		params["modifiers"] = modifiers
	}
	r := PressKeyResult{Key: key}
	err := c.call(ctx, "pressKey", params, &r, 0)
	return &r, err
}
func (c *Client) ScrollScreen(ctx context.Context, direction ScrollDirection, amount ...float64) (*ScrollResult, error) {
	return c.scroll(ctx, "scrollScreen", nil, direction, amount)
}
func (c *Client) ScrollElement(ctx context.Context, target ElementTarget, direction ScrollDirection, amount ...float64) (*ScrollResult, error) {
	return c.scroll(ctx, "scrollElement", &target, direction, amount)
}
func (c *Client) scroll(ctx context.Context, kind string, target *ElementTarget, direction ScrollDirection, amount []float64) (*ScrollResult, error) {
	n := float64(6)
	if len(amount) > 0 {
		n = amount[0]
	}
	params := map[string]any{"direction": direction, "amount": n}
	if target != nil {
		if target.Selector != nil {
			params["selector"] = target.Selector
		}
		if target.X != nil {
			params["x"] = *target.X
		}
		if target.Y != nil {
			params["y"] = *target.Y
		}
	}
	var r ScrollResult
	err := c.call(ctx, kind, params, &r, 0)
	return &r, err
}
func (c *Client) OpenURL(ctx context.Context, url string) (*OpenURLResult, error) {
	r := OpenURLResult{URL: url}
	err := c.call(ctx, "openUrl", map[string]any{"url": url}, &r, 0)
	return &r, err
}
func (c *Client) LaunchApp(ctx context.Context, packageName string, opts *LaunchAppOptions) (*LaunchAppResult, error) {
	params := map[string]any{"packageName": packageName}
	id := ""
	if opts != nil {
		if opts.Mode != "" {
			params["mode"] = opts.Mode
		}
		if opts.OnExit != nil || opts.OnHang != nil {
			id = control.ID()
			params["execId"] = id
			c.callbacks.Store(id, &appCallbacks{on: AppMonitorCallbacks{OnExit: opts.OnExit, OnHang: opts.OnHang}})
		}
		if opts.OnHang != nil {
			params["hangs"] = true
		}
	}
	r := LaunchAppResult{PackageName: packageName}
	err := c.call(ctx, "launchApp", params, &r, 60*time.Second)
	if err != nil && id != "" {
		c.callbacks.Delete(id)
	}
	return &r, err
}
func (c *Client) TerminateApp(ctx context.Context, packageName string) error {
	return c.call(ctx, "terminateApp", map[string]any{"packageName": packageName}, nil, 0)
}
func (c *Client) ListApps(ctx context.Context) ([]InstalledApp, error) {
	var r struct {
		Apps []InstalledApp `json:"apps"`
	}
	err := c.call(ctx, "listApps", nil, &r, 0)
	return r.Apps, err
}

type AppWatch struct {
	ExecID    string
	client    *Client
	callbacks *appCallbacks
}

// Stop ends the watch and drops the events its callbacks have not received yet.
func (w *AppWatch) Stop(ctx context.Context) error {
	w.callbacks.stop()
	w.client.callbacks.Delete(w.ExecID)
	return w.client.call(ctx, "unwatchApp", map[string]any{"execId": w.ExecID}, nil, 0)
}

// WatchApp observes one exit. Use MonitorApp to keep observing across launches.
func (c *Client) WatchApp(ctx context.Context, packageName string, onExit LaunchAppExitCallback) (*AppWatch, error) {
	return c.watch(ctx, "watchApp", packageName, AppMonitorCallbacks{OnExit: onExit}, 0)
}

// MonitorApp reports every exit and main-thread hang of an app until its watch is stopped or the
// connection drops, across relaunches. The app must be installed but does not need to be running
// yet. Hangs are seen while the app is on screen. Instances that predate monitors fail the call
// after 10 seconds.
func (c *Client) MonitorApp(ctx context.Context, packageName string, callbacks AppMonitorCallbacks) (*AppWatch, error) {
	return c.watch(ctx, "monitorApp", packageName, callbacks, 10*time.Second)
}
func (c *Client) watch(ctx context.Context, command, packageName string, callbacks AppMonitorCallbacks, timeout time.Duration) (*AppWatch, error) {
	id := control.ID()
	watch := &AppWatch{id, c, &appCallbacks{on: callbacks}}
	c.callbacks.Store(id, watch.callbacks)
	err := c.call(ctx, command, map[string]any{"packageName": packageName, "execId": id}, nil, timeout)
	if err != nil {
		c.callbacks.Delete(id)
		return nil, err
	}
	return watch, nil
}
func (c *Client) PlayOnMicrophone(ctx context.Context, path string, once ...bool) (*PlayOnMicrophoneResult, error) {
	if path == "" {
		return nil, errors.New("path must be a non-empty string")
	}
	params := map[string]any{"path": path}
	if len(once) > 0 {
		params["once"] = once[0]
	}
	var r PlayOnMicrophoneResult
	err := c.call(ctx, "playOnMicrophone", params, &r, 0)
	return &r, err
}
func (c *Client) SetWifiBandwidth(ctx context.Context, opts WifiBandwidthOptions) error {
	if opts.DownKbps == nil && opts.UpKbps == nil {
		return errors.New("setWifiBandwidth requires downKbps, upKbps, or both")
	}
	for field, value := range map[string]*int64{"downKbps": opts.DownKbps, "upKbps": opts.UpKbps} {
		if value != nil && *value < 0 {
			return fmt.Errorf("%s must be a non-negative integer Kbps value", field)
		}
	}
	return c.call(ctx, "setWifiBandwidth", opts, nil, 0)
}
func (c *Client) ADBShell(ctx context.Context, command string, args []string, opts *ADBShellOptions) (*ADBShellResult, error) {
	if command == "" {
		return nil, errors.New("command must be a non-empty string")
	}
	tokens := append([]string{command}, args...)
	for i, v := range tokens {
		tokens[i] = "'" + strings.ReplaceAll(v, "'", "'\\''") + "'"
	}
	params := map[string]any{"command": strings.Join(tokens, " ")}
	timeout := 30 * time.Second
	if opts != nil && opts.Timeout != 0 {
		timeout = opts.Timeout
		params["timeoutMs"] = timeout.Milliseconds()
	}
	if opts != nil && opts.TimeoutMS != nil {
		timeout = time.Duration(*opts.TimeoutMS) * time.Millisecond
		params["timeoutMs"] = *opts.TimeoutMS
	}
	var r struct {
		Stdout    string `json:"stdout"`
		Stderr    string `json:"stderr"`
		ExitCode  *int   `json:"exitCode"`
		Truncated bool   `json:"truncated"`
	}
	if err := c.call(ctx, "adbShell", params, &r, timeout+15*time.Second); err != nil {
		return nil, err
	}
	stdout, err := base64.StdEncoding.DecodeString(r.Stdout)
	if err != nil {
		return nil, err
	}
	stderr, err := base64.StdEncoding.DecodeString(r.Stderr)
	if err != nil {
		return nil, err
	}
	code := -1
	if r.ExitCode != nil {
		code = *r.ExitCode
	}
	encoding := ""
	if opts != nil {
		encoding = opts.Encoding
	}
	out, err := decodeShellOutput(stdout, encoding)
	if err != nil {
		return nil, err
	}
	stderrText, err := decodeShellOutput(stderr, encoding)
	if err != nil {
		return nil, err
	}
	return &ADBShellResult{out, stderrText, code, r.Truncated}, nil
}

func decodeShellOutput(data []byte, encoding string) (string, error) {
	encoding = strings.ToLower(encoding)
	switch encoding {
	case "", "utf8", "utf-8":
		return string([]rune(string(data))), nil
	case "base64":
		return base64.StdEncoding.EncodeToString(data), nil
	case "base64url":
		return base64.RawURLEncoding.EncodeToString(data), nil
	case "hex":
		return hex.EncodeToString(data), nil
	case "utf16le", "utf-16le", "ucs2", "ucs-2":
		units := make([]uint16, len(data)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(data[2*i:])
		}
		return string(utf16.Decode(units)), nil
	case "latin1", "binary", "ascii":
		runes := make([]rune, len(data))
		for i, b := range data {
			if encoding == "ascii" {
				b &= 0x7f
			}
			runes[i] = rune(b)
		}
		return string(runes), nil
	default:
		return "", fmt.Errorf("unknown encoding: %s", encoding)
	}
}
