package chrome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/internal/proxy"
)

// openURLTimeout bounds OpenURL when ctx allows longer. The browser answers a
// navigation once the page's response arrives, so a slow site uses most of it.
const openURLTimeout = 60 * time.Second

// OpenURL loads rawURL in the browser's active tab, the first tab the browser
// lists, and brings that tab to the front. It returns once the page's response
// arrives, before the page finishes loading, and fails with the browser's
// reason, such as net::ERR_NAME_NOT_RESOLVED, when the navigation fails.
func (c *Client) OpenURL(ctx context.Context, rawURL string) error {
	ctx, cancel := context.WithTimeout(ctx, openURLTimeout)
	defer cancel()
	conn, err := c.dialDevTools(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// A read blocks until the socket closes, so closing it is what cancels.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	err = openURL(&devTools{conn: conn}, rawURL)
	if ctx.Err() != nil {
		return fmt.Errorf("opening %s: %w", rawURL, ctx.Err())
	}
	return err
}

func openURL(dt *devTools, rawURL string) error {
	var targets struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
		} `json:"targetInfos"`
	}
	if err := dt.call("", "Target.getTargets", nil, &targets); err != nil {
		return err
	}
	tab := ""
	for _, t := range targets.TargetInfos {
		if t.Type == "page" {
			tab = t.TargetID
			break
		}
	}
	if tab == "" {
		return errors.New("the browser has no open tab")
	}
	if err := dt.call("", "Target.activateTarget", map[string]string{"targetId": tab}, nil); err != nil {
		return err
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
		return fmt.Errorf("opening %s: %s", rawURL, navigated.ErrorText)
	}
	return nil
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
	conn, res, err := dialer.DialContext(ctx, endpoint, http.Header{"Authorization": {"Bearer " + c.http.Token}})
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
