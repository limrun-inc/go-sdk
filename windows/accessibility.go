package windows

import (
	"context"
	"fmt"

	"github.com/limrun-inc/go-sdk/internal/accessibility"
	"github.com/limrun-inc/go-sdk/websocket/ios"
)

// The element methods read the guest's UI Automation tree and act on its
// elements with the commands, reply fields and codes of the macOS client.
// Trees and selectors use UI Automation's own property names, as Inspect,
// Accessibility Insights and Appium's Windows driver show them.

// Selector picks one element of the element tree by its UI Automation
// properties. Every non-empty field must match, and exactly one element may
// match, else the command fails with the element_not_found or
// ambiguous_selector code; AXWaitForElement alone accepts several matches.
// AutomationID, Name and ClassName match exactly, NameContains matches part of
// the Name ignoring case, ControlType, such as Button or Edit, matches ignoring
// case, and Value, when set, matches the Value pattern's text or the RangeValue
// as text, such as limrun.StringPtr("50"). Value is a pointer so that an empty
// value can be matched too. A window's Name is its title.
type Selector struct {
	AutomationID string  `json:"AutomationId,omitempty"`
	Name         string  `json:"Name,omitempty"`
	NameContains string  `json:"NameContains,omitempty"`
	ControlType  string  `json:"ControlType,omitempty"`
	ClassName    string  `json:"ClassName,omitempty"`
	Value        *string `json:"Value,omitempty"`
}

// AccessibilityPoint is a position on the screen, in pixels of Screenshot.
type AccessibilityPoint = ios.AccessibilityPoint

// ElementTreeFrame is an element's bounding box in pixels of Screenshot, from
// the top-left corner. Its center, rounded to a Point, is a valid Tap point.
type ElementTreeFrame = ios.ElementTreeFrame

// Rect is a rectangle on the screen in pixels of Screenshot, from the
// top-left corner.
type Rect = ElementTreeFrame

// TapElementResult is the element TapElement activated: ElementLabel is its
// Name, ElementType its ControlType, and Method "click" or "ax".
type TapElementResult = ios.TapElementResult

// ElementResult is the element a command acted on: ElementLabel is its Name.
type ElementResult = ios.ElementResult

// ElementTreeNode is one element of the guest's UI Automation tree. Its
// fields are UI Automation's properties under their own names; Actions, Frame,
// Children, HasOffscreenChildren and Truncated are Limrun's, as on macOS.
type ElementTreeNode struct {
	// ControlType is the control type's name, such as Button, Edit, Document
	// or Window; Custom for a type UI Automation does not name.
	ControlType string `json:"ControlType"`
	// LocalizedControlType is the control type as the guest's language names
	// it, such as "button".
	LocalizedControlType *string `json:"LocalizedControlType,omitempty"`
	// Name is the element's name; a window's Name is its title.
	Name *string `json:"Name,omitempty"`
	// AutomationID is the element's AutomationId, which an app need not keep
	// unique.
	AutomationID *string `json:"AutomationId,omitempty"`
	ClassName    *string `json:"ClassName,omitempty"`
	HelpText     *string `json:"HelpText,omitempty"`
	// AcceleratorKey is the element's shortcut, such as Ctrl+S.
	AcceleratorKey *string `json:"AcceleratorKey,omitempty"`
	// AriaRole is the ARIA role web content gives the element.
	AriaRole *string `json:"AriaRole,omitempty"`
	// Value is the Value pattern's text; a password field never carries it.
	Value *string `json:"Value,omitempty"`
	// RangeValue is the RangeValue pattern's value, such as a slider's.
	RangeValue *float64 `json:"RangeValue,omitempty"`
	// ToggleState is On, Off or Indeterminate for an element with the Toggle
	// pattern, such as a checkbox.
	ToggleState string `json:"ToggleState,omitempty"`
	// ExpandCollapseState is Collapsed, Expanded or PartiallyExpanded for an
	// element that can expand, such as a menu item or a tree item.
	ExpandCollapseState string `json:"ExpandCollapseState,omitempty"`
	// WindowVisualState is Normal, Maximized or Minimized for a window.
	WindowVisualState string `json:"WindowVisualState,omitempty"`
	IsSelected        bool   `json:"IsSelected,omitempty"`
	IsEnabled         bool   `json:"IsEnabled"`
	HasKeyboardFocus  bool   `json:"HasKeyboardFocus,omitempty"`
	// IsPassword says the element is a password field, whose Value is left out.
	IsPassword bool `json:"IsPassword,omitempty"`
	ProcessID  int  `json:"ProcessId"`
	// Actions are what the element can do, by the axPerform names: press,
	// increment, decrement, setValue, select, expand, collapse,
	// scrollToVisible, raise, setWindowState, setFrame, findText, selectText
	// and replaceText.
	Actions []string         `json:"actions"`
	Frame   ElementTreeFrame `json:"frame"`
	// HasOffscreenChildren says VisibleOnly left out some of the children.
	HasOffscreenChildren bool `json:"has_offscreen_children,omitempty"`
	// Truncated says the instance cut this element's children at one of its
	// limits, such as 4000 elements per read.
	Truncated bool              `json:"truncated,omitempty"`
	Children  []ElementTreeNode `json:"children,omitempty"`
}

// ElementTreeOptions configures ElementTree, ElementTreeNodes and
// ReadElementTree: VisibleOnly skips children whose nonempty frames lie
// outside the display (full-tree reads only), and WaitForIdleTimeout waits up
// to 30 seconds for the screen to settle before answering.
type ElementTreeOptions = accessibility.TreeOptions

// ElementTreeRead is an element tree and whether the screen settled; Idle is
// nil unless WaitForIdleTimeout was set.
type ElementTreeRead = accessibility.TreeRead[ElementTreeNode]

// FocusedElement is where typed text would go: Element is the element with
// keyboard focus, without its children, or nil when none has it.
type FocusedElement = accessibility.Focused[ElementTreeNode]

// TapElementOptions configures TapElement. Activate is "click", the default,
// to scroll the element into view when possible and click its center with the
// mouse, or "ax" to press it through UI Automation without moving the mouse.
// Timeout defaults to 90 seconds.
type TapElementOptions = accessibility.TapOptions

// elements sends the element commands macOS and Windows instances share.
func (c *Client) elements() accessibility.Client[ElementTreeNode, Selector] {
	return accessibility.Client[ElementTreeNode, Selector]{Call: c.call}
}

// ElementTree returns the UI Automation tree of the windows in front as the
// instance's JSON text: an array of root elements, with menus and dialogs
// above the foreground window first, then the foreground window, its owners,
// and minimized app windows. Pass a non-nil point to get the element there,
// with its children.
func (c *Client) ElementTree(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) (string, error) {
	raw, _, err := c.elements().Tree(ctx, point, opts)
	return raw, err
}

// ElementTreeNodes returns the parsed element tree; see ElementTree.
func (c *Client) ElementTreeNodes(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) ([]ElementTreeNode, error) {
	read, err := c.ReadElementTree(ctx, point, opts...)
	if err != nil {
		return nil, err
	}
	return read.Tree, nil
}

// ReadElementTree returns the parsed element tree and whether the screen
// settled; see ElementTree.
func (c *Client) ReadElementTree(ctx context.Context, point *AccessibilityPoint, opts ...ElementTreeOptions) (*ElementTreeRead, error) {
	return c.elements().ReadTree(ctx, point, opts)
}

// FocusedElement returns the element with keyboard focus. The desktop holding
// focus counts as none.
func (c *Client) FocusedElement(ctx context.Context) (*FocusedElement, error) {
	return c.elements().Focused(ctx)
}

// TapElement activates the element the selector matches: by default with a
// click at its center, after scrolling it into view.
func (c *Client) TapElement(ctx context.Context, selector Selector, opts ...TapElementOptions) (*TapElementResult, error) {
	return c.elements().Tap(ctx, selector, opts)
}

// IncrementElement steps a slider or spinner up through its RangeValue
// pattern.
func (c *Client) IncrementElement(ctx context.Context, selector Selector) (*ElementResult, error) {
	return c.elements().Step(ctx, "incrementElement", selector)
}

// DecrementElement steps a slider or spinner down through its RangeValue
// pattern.
func (c *Client) DecrementElement(ctx context.Context, selector Selector) (*ElementResult, error) {
	return c.elements().Step(ctx, "decrementElement", selector)
}

// SetElementValue sets an element's value directly, without key events.
// Without a selector it targets the focused element.
func (c *Client) SetElementValue(ctx context.Context, text string, selectors ...Selector) (*ElementResult, error) {
	return c.elements().SetValue(ctx, text, selectors)
}

// AXActionName is an action AXAction performs, by the name
// ElementTreeNode.Actions lists it under.
type AXActionName string

const (
	AXActionPress           AXActionName = "press"
	AXActionIncrement       AXActionName = "increment"
	AXActionDecrement       AXActionName = "decrement"
	AXActionRaise           AXActionName = "raise"
	AXActionShowMenu        AXActionName = "showMenu"
	AXActionScrollToVisible AXActionName = "scrollToVisible"
)

var axActionNames = map[AXActionName]bool{
	AXActionPress: true, AXActionIncrement: true, AXActionDecrement: true,
	AXActionRaise: true, AXActionShowMenu: true, AXActionScrollToVisible: true,
}

// WindowState is the state AXSetWindowState puts a window in. Windows has no
// full screen an app can be asked for, so WindowStateFullScreen maximizes.
type WindowState string

const (
	WindowStateNormal     WindowState = "normal"
	WindowStateMinimized  WindowState = "minimized"
	WindowStateMaximized  WindowState = "maximized"
	WindowStateFullScreen WindowState = "fullScreen"
)

// TextRange is a span of an element's text, in UTF-16 code units as
// JavaScript and NSString count them, that AXFindText found. Frame is where
// the text is on the screen; nil when the app does not report it.
type TextRange = accessibility.TextRange

// AXFindTextOptions configures AXFindText: IgnoreCase matches text regardless
// of case.
type AXFindTextOptions = accessibility.FindTextOptions

// AXMenuOptions configures AXSelectMenuItem and AXListMenuItems: BundleID
// names the app whose window's menu bar to use, as LaunchApp takes it; empty
// means the window in front.
type AXMenuOptions = accessibility.MenuOptions

// MenuItem is an item of an app's menu bar, as AXListMenuItems returns it.
// Shortcut is the item's accelerator, such as Ctrl+S, and Checked says a
// toggle item shows a checkmark.
type MenuItem = accessibility.MenuItem

// MenuSelection is the menu item AXSelectMenuItem pressed: Path holds the
// titles as the app spells them.
type MenuSelection = accessibility.MenuSelection

// AXWaitForElementOptions configures AXWaitForElement: Gone waits until no
// element matches instead of until one does, and Timeout, at most 60 seconds,
// defaults to 10 seconds. It is the iOS client's type.
type AXWaitForElementOptions = ios.AXWaitForElementOptions

// The AX methods act on the element the selector matches through UI
// Automation, without moving the mouse, and return that element without its
// children, as the action left it. An element without the pattern the action
// needs fails the command with the action_failed code.

// AXAction performs an action chosen at run time; AXPress and its siblings
// name each one.
func (c *Client) AXAction(ctx context.Context, selector Selector, action AXActionName) (*ElementTreeNode, error) {
	if !axActionNames[action] {
		return nil, fmt.Errorf("%q is not an action AXAction performs on a Windows instance", action)
	}
	return c.elements().Act(ctx, string(action), &selector, nil)
}

// AXPress presses a button, menu item, checkbox or other control: through its
// Invoke pattern, else Toggle, SelectionItem, ExpandCollapse or the
// element's default action.
func (c *Client) AXPress(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionPress)
}

// AXIncrement steps a slider or spinner up.
func (c *Client) AXIncrement(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionIncrement)
}

// AXDecrement steps a slider or spinner down.
func (c *Client) AXDecrement(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionDecrement)
}

// AXRaise brings a window's app to the front.
func (c *Client) AXRaise(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionRaise)
}

// AXShowMenu opens the element's context menu with a right click at its
// center.
func (c *Client) AXShowMenu(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionShowMenu)
}

// AXScrollToVisible scrolls the element's container until it is on the
// screen.
func (c *Client) AXScrollToVisible(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.AXAction(ctx, selector, AXActionScrollToVisible)
}

// AXFocus gives the element keyboard focus.
func (c *Client) AXFocus(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.elements().Act(ctx, "focus", &selector, nil)
}

// AXSelect selects or deselects the element, such as a list item or a tab.
func (c *Client) AXSelect(ctx context.Context, selector Selector, selected bool) (*ElementTreeNode, error) {
	return c.elements().Act(ctx, "select", &selector, map[string]any{"selected": selected})
}

// AXExpand opens a menu item, tree item or combo box.
func (c *Client) AXExpand(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.elements().Act(ctx, "expand", &selector, nil)
}

// AXCollapse closes a menu item, tree item or combo box.
func (c *Client) AXCollapse(ctx context.Context, selector Selector) (*ElementTreeNode, error) {
	return c.elements().Act(ctx, "collapse", &selector, nil)
}

// AXSelectText selects length UTF-16 code units of a text element's text from
// location, as a TextRange from AXFindText gives them. A nil selector targets
// the focused element.
func (c *Client) AXSelectText(ctx context.Context, selector *Selector, location, length int) (*ElementTreeNode, error) {
	return c.elements().Act(ctx, "selectText", selector, map[string]any{"location": location, "length": length})
}

// AXReplaceText replaces a text element's selected text with text, without
// key events, by setting the element's value. An element whose value cannot
// be set fails with action_failed; select the text and use TypeText instead.
// A password box is refused. A nil selector targets the focused element.
func (c *Client) AXReplaceText(ctx context.Context, selector *Selector, text string) (*ElementTreeNode, error) {
	return c.elements().Act(ctx, "replaceText", selector, map[string]any{"text": text})
}

// AXSetFrame moves and resizes a window to frame. A maximized window needs
// AXSetWindowState with WindowStateNormal first.
func (c *Client) AXSetFrame(ctx context.Context, selector Selector, frame Rect) (*ElementTreeNode, error) {
	return c.elements().Act(ctx, "setFrame", &selector, map[string]any{"frame": frame})
}

// AXSetWindowState minimizes, maximizes or restores a window.
// WindowStateFullScreen maximizes.
func (c *Client) AXSetWindowState(ctx context.Context, selector Selector, state WindowState) (*ElementTreeNode, error) {
	return c.elements().Act(ctx, "setWindowState", &selector, map[string]any{"state": state})
}

// AXFindText returns every occurrence, up to 100, of text in a text element's
// text, with its frame on the screen when the app reports one. A password box
// is refused. A nil selector searches the focused element.
func (c *Client) AXFindText(ctx context.Context, selector *Selector, text string, opts ...AXFindTextOptions) ([]TextRange, error) {
	return c.elements().FindText(ctx, selector, text, opts)
}

// AXSelectMenuItem opens each menu of path in the window's menu bar in turn
// and presses the last item, such as []string{"Format", "Word Wrap"}. Titles
// match exactly, else regardless of case without their access key's & and a
// trailing "...". A missing title fails with the element_not_found code and a
// message that lists the titles at that level. Apps with a ribbon or a
// command bar instead of a menu bar answer element_not_found.
func (c *Client) AXSelectMenuItem(ctx context.Context, path []string, opts ...AXMenuOptions) (*MenuSelection, error) {
	return c.elements().SelectMenuItem(ctx, path, opts)
}

// AXListMenuItems returns the menu items under path, or the whole menu bar
// when path is empty. Windows builds a submenu only while it is open, so
// listing opens each one and closes it again, and it needs a token with the
// stream grant, where macOS takes watch.
func (c *Client) AXListMenuItems(ctx context.Context, path []string, opts ...AXMenuOptions) ([]MenuItem, error) {
	return c.elements().ListMenuItems(ctx, path, opts)
}

// AXWaitForElement waits until an element matches the selector and returns
// the first match, without its children. With opts.Gone it waits until none
// matches and returns nil. The instance checks every 250 milliseconds;
// running out of time fails with the timeout code.
func (c *Client) AXWaitForElement(ctx context.Context, selector Selector, opts ...AXWaitForElementOptions) (*ElementTreeNode, error) {
	return c.elements().WaitForElement(ctx, selector, opts)
}
