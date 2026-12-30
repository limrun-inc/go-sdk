package ios

import (
	"context"
	"time"
)

// AXWaitForElementOptions configures AXWaitForElement.
type AXWaitForElementOptions struct {
	// Gone waits until no element matches instead of until one does.
	Gone bool
	// Timeout is how long to wait, at most 60 seconds. It defaults to 10
	// seconds.
	Timeout time.Duration
}

// AXWaitForElementDefaultTimeout is how long AXWaitForElement waits when
// AXWaitForElementOptions.Timeout is zero.
const AXWaitForElementDefaultTimeout = 10 * time.Second

// The AX methods act on the element the selector matches through
// Accessibility, without touching the screen, and return that element without
// its children. An element that cannot take the action fails the command with
// the action_failed code.

// AXPress activates the element, as a tap on it would.
func (c *Client) AXPress(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.axPerform(ctx, "press", &selector, nil, 0)
}

// AXIncrement increments a slider, stepper or picker.
func (c *Client) AXIncrement(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.axPerform(ctx, "increment", &selector, nil, 0)
}

// AXDecrement decrements a slider, stepper or picker.
func (c *Client) AXDecrement(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.axPerform(ctx, "decrement", &selector, nil, 0)
}

// AXCustom performs one of the element's custom actions, by the name its
// CustomActions lists, such as a table row's "Delete" swipe action.
func (c *Client) AXCustom(ctx context.Context, selector AccessibilitySelector, name string) (*ElementTreeNode, error) {
	return c.axPerform(ctx, "custom", &selector, map[string]any{"name": name}, 0)
}

// AXCancel performs the escape gesture on the element: it dismisses a modal
// view or goes back a screen.
func (c *Client) AXCancel(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.axPerform(ctx, "cancel", &selector, nil, 0)
}

// AXScrollToVisible scrolls the element's scroll views until it is on the
// screen.
func (c *Client) AXScrollToVisible(ctx context.Context, selector AccessibilitySelector) (*ElementTreeNode, error) {
	return c.axPerform(ctx, "scrollToVisible", &selector, nil, 0)
}

// AXScrollPage scrolls the scroll view the selector matches, or the one that
// holds it, by a page in direction.
func (c *Client) AXScrollPage(ctx context.Context, selector AccessibilitySelector, direction ScrollDirection) (*ElementTreeNode, error) {
	return c.axPerform(ctx, "scrollPage", &selector, map[string]any{"direction": direction}, 0)
}

// AXWaitForElement waits until an element matches the selector and returns
// the first match, without its children. With opts.Gone it waits until none
// matches and returns nil. The simulator checks every 250 milliseconds;
// running out of time fails with the timeout code.
func (c *Client) AXWaitForElement(ctx context.Context, selector AccessibilitySelector, opts ...AXWaitForElementOptions) (*ElementTreeNode, error) {
	var o AXWaitForElementOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.Timeout == 0 {
		o.Timeout = AXWaitForElementDefaultTimeout
	}
	params := map[string]any{"timeoutMs": o.Timeout.Milliseconds()}
	if o.Gone {
		params["gone"] = true
	}
	// The wait runs on the simulator before it answers, so the request waits for it too.
	return c.axPerform(ctx, "waitForElement", &selector, params, 30*time.Second+o.Timeout)
}

// axPerform sends the simulator's one Accessibility command, which every AX
// method goes through, and returns the element it reports.
func (c *Client) axPerform(ctx context.Context, action string, selector *AccessibilitySelector, params map[string]any, timeout time.Duration) (*ElementTreeNode, error) {
	if params == nil {
		params = map[string]any{}
	}
	params["action"] = action
	if selector != nil {
		params["selector"] = selector
	}
	var out struct {
		Element *ElementTreeNode `json:"element"`
	}
	if err := c.call(ctx, "axPerform", params, &out, timeout); err != nil {
		return nil, err
	}
	return out.Element, nil
}
