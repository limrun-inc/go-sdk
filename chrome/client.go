// Package chrome works inside a running Chrome instance: it takes screenshots,
// drives the browser's screen with the mouse and keyboard, records the screen,
// and opens a URL in the browser's first tab.
//
// Screen commands go over the instance's signaling WebSocket, as on Windows,
// which NewClient opens and keeps open, reconnecting when it drops. Close it
// when done. OpenURL goes over the instance's DevTools relay at
// <apiURL>/cdp, which scripts can also drive with a DevTools protocol client
// such as Playwright's connectOverCDP.
package chrome

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/build"
	"github.com/limrun-inc/go-sdk/internal/control"
	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/websocket/ios"
)

// CommandError is a command the instance rejected, the same type as on
// Windows, macOS and iOS. Match it with errors.As.
type CommandError = ios.CommandError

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
	// ModifierMeta holds Control, which Chrome on Linux takes its shortcuts
	// with, so shortcuts written for macOS, such as Meta+L, work unchanged.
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

// ConnectionState is the state of the client's signaling WebSocket.
type ConnectionState = control.State

// Client works inside a running Chrome instance.
type Client struct {
	http   direct.Client
	dialer *websocket.Dialer
	signal *control.Client

	keepAliveOnce    sync.Once
	keepAliveSession string
}

// NewClient connects to a Chrome instance with its API URL and token: it opens
// the instance's signaling WebSocket, which carries the screen commands.
// build.WithHTTPClient and build.WithWebSocketDialer apply as for the Windows
// client.
func NewClient(apiURL, token string, opts ...build.Option) (*Client, error) {
	apiURL = strings.TrimRight(apiURL, "/")
	var o build.ExecOptions
	for _, f := range opts {
		f(&o)
	}
	c := &Client{
		http:   direct.Client{URL: apiURL, Token: token, HTTPClient: o.HTTPClient}.Renewing(o.TokenSource),
		dialer: o.WebSocketDialer,
	}
	endpoint, err := control.URL(apiURL, token, "signaling")
	if err != nil {
		return nil, err
	}
	c.signal, err = control.New(context.Background(), endpoint, control.Options{
		Dialer:               o.WebSocketDialer,
		TokenSource:          o.TokenSource,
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

// Screenshot returns a JPEG of the browser's screen. Its pixels are the
// coordinates the input methods take.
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
