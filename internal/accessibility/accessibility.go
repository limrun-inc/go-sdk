// Package accessibility implements the element commands macOS and Windows
// instances answer alike: element trees, the focused element, taps by
// selector, and the axPerform actions. The macos and windows packages wrap it
// with their own node type and document what their platform does.
package accessibility

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/limrun-inc/go-sdk/websocket/ios"
)

const (
	// TreeTimeout is how long a tree read waits before any idle wait, as on
	// iOS.
	TreeTimeout = 30 * time.Second
	// TapTimeout covers scrolling an element into view first, as on iOS.
	TapTimeout = 90 * time.Second
)

// Caller sends one command on an instance's signaling WebSocket and decodes
// its reply into out. A zero timeout is the connection's default.
type Caller func(ctx context.Context, kind string, params, out any, timeout time.Duration) error

// Client sends the element commands. N is the platform's element tree node.
type Client[N any] struct {
	Call Caller
}

// TreeOptions configures a tree read.
type TreeOptions struct {
	// VisibleOnly skips children whose nonempty frames lie outside the
	// display. Full-tree reads only.
	VisibleOnly bool
	// WaitForIdleTimeout waits up to this long, at most 30 seconds, for the
	// screen to settle before answering: until two reads in a row match and the
	// screen stops animating. TreeRead.Idle says whether it settled.
	WaitForIdleTimeout time.Duration
}

// TreeRead is an element tree and whether the screen settled.
type TreeRead[N any] struct {
	Tree []N
	// Idle says whether the screen settled in time; nil unless
	// WaitForIdleTimeout was set.
	Idle *bool
}

// Focused is where typed text would go.
type Focused[N any] struct {
	// Element is the element with keyboard focus, without its children, or nil
	// when none has it.
	Element *N
}

// TapOptions configures a tap by selector.
type TapOptions struct {
	// Activate is "click", the default, to scroll the element into view when
	// possible and click its center with the mouse, or "ax" to press it through
	// the platform's accessibility API without moving the mouse.
	Activate string
	// Timeout defaults to 90 seconds; scrolling an element into view on a busy
	// screen can take a while.
	Timeout time.Duration
}

// TextRange is a span of an element's text, in UTF-16 code units as
// JavaScript and NSString count them, that a text search found.
type TextRange struct {
	Location int `json:"location"`
	Length   int `json:"length"`
	// Frame is where the text is on the screen; nil when the app does not
	// report it.
	Frame *ios.ElementTreeFrame `json:"frame,omitempty"`
}

// FindTextOptions configures a text search.
type FindTextOptions struct {
	// IgnoreCase matches text regardless of case.
	IgnoreCase bool
}

// MenuOptions configures selecting and listing menu items.
type MenuOptions struct {
	// BundleID picks the app whose menu bar to use; empty means the app in
	// front.
	BundleID string
}

// MenuItem is an item of an app's menu bar.
type MenuItem struct {
	Title   string `json:"title"`
	Enabled bool   `json:"enabled"`
	// Shortcut is the item's keyboard shortcut; empty when it has none.
	Shortcut string `json:"shortcut,omitempty"`
	// Checked says a toggle item shows a checkmark.
	Checked  bool       `json:"checked,omitempty"`
	Children []MenuItem `json:"children"`
}

// MenuSelection is the menu item a selection pressed.
type MenuSelection struct {
	// Path holds the titles as the app spells them.
	Path []string `json:"path"`
	// Shortcut is the item's keyboard shortcut; empty when it has none.
	Shortcut string `json:"shortcut,omitempty"`
}

// Tree returns the element tree as the instance's JSON text and whether the
// screen settled. A non-nil point reads the element there, with its children.
func (c Client[N]) Tree(ctx context.Context, point *ios.AccessibilityPoint, opts []TreeOptions) (string, *bool, error) {
	params := map[string]any{}
	if point != nil {
		params["point"] = point
	}
	var o TreeOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.VisibleOnly {
		params["visibleOnly"] = true
	}
	if o.WaitForIdleTimeout > 0 {
		params["waitForIdleTimeoutMs"] = o.WaitForIdleTimeout.Milliseconds()
	}
	var out struct {
		JSON string `json:"json"`
		Idle *bool  `json:"idle"`
	}
	// The idle wait runs on the instance before it answers, so the request waits for it too.
	if err := c.Call(ctx, "elementTree", params, &out, TreeTimeout+o.WaitForIdleTimeout); err != nil {
		return "", nil, err
	}
	return out.JSON, out.Idle, nil
}

// ReadTree returns the parsed element tree and whether the screen settled.
func (c Client[N]) ReadTree(ctx context.Context, point *ios.AccessibilityPoint, opts []TreeOptions) (*TreeRead[N], error) {
	raw, idle, err := c.Tree(ctx, point, opts)
	if err != nil {
		return nil, err
	}
	read := &TreeRead[N]{Idle: idle}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &read.Tree); err != nil {
			return nil, fmt.Errorf("parse element tree: %w", err)
		}
	}
	return read, nil
}

// Focused returns the element with keyboard focus.
func (c Client[N]) Focused(ctx context.Context) (*Focused[N], error) {
	var out struct {
		JSON *string `json:"json"`
	}
	if err := c.Call(ctx, "focusedElement", map[string]any{}, &out, 0); err != nil {
		return nil, err
	}
	focus := &Focused[N]{}
	if out.JSON != nil {
		if err := json.Unmarshal([]byte(*out.JSON), &focus.Element); err != nil {
			return nil, fmt.Errorf("parse focused element: %w", err)
		}
	}
	return focus, nil
}

// Tap activates the element the selector matches.
func (c Client[N]) Tap(ctx context.Context, selector ios.AccessibilitySelector, opts []TapOptions) (*ios.TapElementResult, error) {
	var o TapOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	timeout := o.Timeout
	if timeout == 0 {
		timeout = TapTimeout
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
	if err := c.Call(ctx, "tapElement", params, &out, timeout); err != nil {
		return nil, err
	}
	return &ios.TapElementResult{Method: out.Method, ElementLabel: out.ElementLabel, ElementType: out.ElementType}, nil
}

// Step increments or decrements the element the selector matches; kind is
// incrementElement or decrementElement.
func (c Client[N]) Step(ctx context.Context, kind string, selector ios.AccessibilitySelector) (*ios.ElementResult, error) {
	return c.elementCommand(ctx, kind, map[string]any{"selector": selector})
}

// SetValue sets an element's value; without a selector, the focused
// element's.
func (c Client[N]) SetValue(ctx context.Context, text string, selectors []ios.AccessibilitySelector) (*ios.ElementResult, error) {
	params := map[string]any{"text": text}
	if len(selectors) > 0 {
		params["selector"] = selectors[0]
	}
	return c.elementCommand(ctx, "setElementValue", params)
}

func (c Client[N]) elementCommand(ctx context.Context, kind string, params map[string]any) (*ios.ElementResult, error) {
	var out struct {
		ElementLabel string `json:"elementLabel"`
	}
	if err := c.Call(ctx, kind, params, &out, 0); err != nil {
		return nil, err
	}
	return &ios.ElementResult{ElementLabel: out.ElementLabel}, nil
}

// Act performs an axPerform action and returns the element it acted on,
// without its children. A nil selector targets the focused element, for the
// actions that allow it.
func (c Client[N]) Act(ctx context.Context, action string, selector *ios.AccessibilitySelector, params map[string]any) (*N, error) {
	out, err := c.perform(ctx, action, selector, params, 0)
	if err != nil {
		return nil, err
	}
	return out.Element, nil
}

// FindText returns every occurrence, up to 100, of text in a text element's
// value. A nil selector searches the focused element.
func (c Client[N]) FindText(ctx context.Context, selector *ios.AccessibilitySelector, text string, opts []FindTextOptions) ([]TextRange, error) {
	params := map[string]any{"text": text}
	if len(opts) > 0 && opts[0].IgnoreCase {
		params["ignoreCase"] = true
	}
	out, err := c.perform(ctx, "findText", selector, params, 0)
	if err != nil {
		return nil, err
	}
	return out.Ranges, nil
}

// SelectMenuItem presses the item at path in the menu bar.
func (c Client[N]) SelectMenuItem(ctx context.Context, path []string, opts []MenuOptions) (*MenuSelection, error) {
	out, err := c.perform(ctx, "selectMenuItem", nil, menuParams(path, opts), 0)
	if err != nil {
		return nil, err
	}
	// An instance that leaves the matched titles out matched the path as given, as the TypeScript
	// SDK assumes.
	matched := out.Path
	if matched == nil {
		matched = path
	}
	return &MenuSelection{Path: matched, Shortcut: out.Shortcut}, nil
}

// ListMenuItems returns the menu items under path, or the whole menu bar when
// path is empty.
func (c Client[N]) ListMenuItems(ctx context.Context, path []string, opts []MenuOptions) ([]MenuItem, error) {
	out, err := c.perform(ctx, "listMenuItems", nil, menuParams(path, opts), 0)
	if err != nil {
		return nil, err
	}
	return out.Menu, nil
}

// WaitForElement waits until an element matches the selector and returns the
// first match, or with Gone until none does and returns nil.
func (c Client[N]) WaitForElement(ctx context.Context, selector ios.AccessibilitySelector, opts []ios.AXWaitForElementOptions) (*N, error) {
	var o ios.AXWaitForElementOptions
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
	out, err := c.perform(ctx, "waitForElement", &selector, params, TreeTimeout+o.Timeout)
	if err != nil {
		return nil, err
	}
	return out.Element, nil
}

func menuParams(path []string, opts []MenuOptions) map[string]any {
	params := map[string]any{}
	if len(path) > 0 {
		params["path"] = path
	}
	if len(opts) > 0 && opts[0].BundleID != "" {
		params["bundleId"] = opts[0].BundleID
	}
	return params
}

// performReply is the reply to an axPerform command; which fields are set
// depends on the action.
type performReply[N any] struct {
	Element  *N          `json:"element"`
	Ranges   []TextRange `json:"ranges"`
	Path     []string    `json:"path"`
	Shortcut string      `json:"shortcut"`
	Menu     []MenuItem  `json:"menu"`
}

// perform sends the instance's one accessibility command, which every AX
// method goes through.
func (c Client[N]) perform(ctx context.Context, action string, selector *ios.AccessibilitySelector, params map[string]any, timeout time.Duration) (*performReply[N], error) {
	if params == nil {
		params = map[string]any{}
	}
	params["action"] = action
	if selector != nil {
		params["selector"] = selector
	}
	var out performReply[N]
	if err := c.Call(ctx, "axPerform", params, &out, timeout); err != nil {
		return nil, err
	}
	return &out, nil
}
