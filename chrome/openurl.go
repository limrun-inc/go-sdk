package chrome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/limrun-inc/go-sdk/internal/token"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/internal/proxy"
)

// OpenURLOptions configures OpenURL.
type OpenURLOptions struct {
	// Timeout bounds the wait for the browser to take the URL. It defaults to
	// thirty seconds; ctx still cancels sooner.
	Timeout time.Duration
}

// OpenURL loads rawURL in the browser's first tab and brings that tab to the
// front, or opens a tab with it when the browser has none. It returns once the
// browser has the page's response, before the page finishes loading, and fails
// with the browser's reason, such as net::ERR_NAME_NOT_RESOLVED, when the URL
// cannot load.
func (c *Client) OpenURL(ctx context.Context, rawURL string, opts *OpenURLOptions) error {
	if rawURL == "" {
		return errors.New("url must not be empty")
	}
	timeout := 30 * time.Second
	if opts != nil && opts.Timeout > 0 {
		timeout = opts.Timeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := c.dialDevTools(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// A read blocks until the socket closes, so closing it is what cancels.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	// A step that failed because the timeout closed the socket reports the timeout. A browser
	// that already took the URL succeeded, even when the timeout passes right after.
	if err := openURL(&devTools{conn: conn}, rawURL); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("opening %s: %w", rawURL, ctx.Err())
		}
		return err
	}
	return nil
}

func openURL(dt *devTools, rawURL string) error {
	var targets struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
			Subtype  string `json:"subtype"`
		} `json:"targetInfos"`
	}
	if err := dt.call("", "Target.getTargets", nil, &targets); err != nil {
		return err
	}
	tab := ""
	for _, t := range targets.TargetInfos {
		// Chrome lists pages nobody sees, such as a prerendered next page, as pages with a subtype.
		if t.Type == "page" && t.Subtype == "" {
			tab = t.TargetID
			break
		}
	}
	if tab == "" {
		// The new tab starts blank and loads the URL below like any other, so a
		// URL that cannot load fails here too: a tab created with the URL
		// reports nothing about its load.
		var created struct {
			TargetID string `json:"targetId"`
		}
		if err := dt.call("", "Target.createTarget", map[string]string{"url": "about:blank"}, &created); err != nil {
			return err
		}
		tab = created.TargetID
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := dt.call("", "Target.attachToTarget", map[string]any{"targetId": tab, "flatten": true}, &attached); err != nil {
		return err
	}
	var navigated struct {
		ErrorText string `json:"errorText"`
	}
	if err := dt.call(attached.SessionID, "Page.navigate", map[string]string{"url": rawURL}, &navigated); err != nil {
		return err
	}
	if navigated.ErrorText != "" {
		return fmt.Errorf("Chrome could not open %s: %s", rawURL, navigated.ErrorText)
	}
	// Only a tab that took the URL comes to the front.
	return dt.call("", "Target.activateTarget", map[string]string{"targetId": tab}, nil)
}

// dialDevTools connects to the instance's DevTools relay, which takes the
// token only as a Bearer Authorization header.
func (c *Client) dialDevTools(ctx context.Context) (*websocket.Conn, error) {
	u, err := url.Parse(c.http.URL)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
	default:
		return nil, fmt.Errorf("invalid API URL scheme: %s", u.Scheme)
	}
	endpoint := u.JoinPath("cdp").String()
	dialer := c.dialer
	if dialer == nil {
		dialer = proxy.WebSocketDialer(endpoint)
	}
	current, err := token.Current(ctx, c.http.Token, c.http.TokenSource)
	if err != nil {
		return nil, fmt.Errorf("getting the instance token: %w", err)
	}
	conn, res, err := dialer.DialContext(ctx, endpoint, http.Header{"Authorization": {"Bearer " + current}})
	if err != nil {
		if res != nil {
			return nil, fmt.Errorf("connecting to the browser's DevTools relay: %s", res.Status)
		}
		return nil, fmt.Errorf("connecting to the browser's DevTools relay: %w", err)
	}
	return conn, nil
}

// devTools sends DevTools protocol commands one at a time and waits for each
// reply, skipping the events the browser sends between them.
type devTools struct {
	conn *websocket.Conn
	id   int64
}

func (d *devTools) call(sessionID, method string, params, out any) error {
	d.id++
	msg := map[string]any{"id": d.id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	if sessionID != "" {
		msg["sessionId"] = sessionID
	}
	if err := d.conn.WriteJSON(msg); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	for {
		var reply struct {
			ID     int64           `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := d.conn.ReadJSON(&reply); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		if reply.ID != d.id {
			continue
		}
		if reply.Error != nil {
			return fmt.Errorf("%s: %s", method, reply.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(reply.Result, out)
	}
}
