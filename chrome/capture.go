package chrome

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/limrun-inc/go-sdk/session"
	"github.com/limrun-inc/go-sdk/tunnel"
)

// captureStopTimeout covers uploading a long persisted capture before a stop answers.
const captureStopTimeout = 300 * time.Second

// maxBodyLimit is the most bytes of one body a network capture keeps, as for a tunnel.
const maxBodyLimit = 64 << 20

// StartAppLogCapture starts capturing the browser's console, the app log of the
// other platforms: what every page, frame and worker logs, their uncaught
// errors, and what the browser itself reports, such as a blocked request. It
// returns the capture's ID once the open pages report to it, with the console
// lines they kept. One capture runs at a time. Pages can notice a capture, so
// the browser runs without one until a client starts it. With persist, the
// capture is uploaded when it stops or the instance ends; list it with
// ChromeInstances.ListAppLogs.
func (c *Client) StartAppLogCapture(ctx context.Context, persist *PersistOption) (string, error) {
	params, err := persist.Fields()
	if err != nil {
		return "", err
	}
	var res struct {
		CaptureID string `json:"captureId"`
	}
	err = c.call(ctx, "startAppLogCapture", params, &res, 0)
	return res.CaptureID, err
}

// StopAppLogCapture stops the console capture, and uploads it when it was
// started with persist.
func (c *Client) StopAppLogCapture(ctx context.Context) error {
	return c.call(ctx, "stopAppLogCapture", nil, nil, captureStopTimeout)
}

// StreamAppLogCapture follows the console capture. On connect the instance
// replays its last 1000 lines, and a dropped connection resumes where it left
// off. Chrome's lines carry a Level, a Source and a URL.
func (c *Client) StreamAppLogCapture(ctx context.Context) *session.Stream[session.LogLine] {
	return session.StartStream[session.LogLine](ctx, c.http.HTTPClient, c.http.URL+"/session/applogs/events", c.http.Token)
}

// NetworkCaptureOptions configures StartNetworkCapture.
type NetworkCaptureOptions struct {
	// Persist uploads the capture as a HAR when it stops or the instance ends;
	// list it with ChromeInstances.ListNetworkLogs.
	Persist *PersistOption
	// BodyLimit is the most bytes of each request and response body to keep,
	// up to 64 MiB. At zero the capture keeps no bodies. The browser hands a
	// response body over whole, so one larger than this on the wire is left out
	// and marked truncated.
	BodyLimit int
}

// StartNetworkCapture starts capturing the browser's network: every request of
// every page, frame and worker as a HAR entry, read from the browser itself, so
// HTTPS needs no certificate. It returns the capture's ID once the open pages
// report to it. One capture runs at a time, and pages can notice it, as with
// StartAppLogCapture.
func (c *Client) StartNetworkCapture(ctx context.Context, opts *NetworkCaptureOptions) (string, error) {
	if opts == nil {
		opts = &NetworkCaptureOptions{}
	}
	if opts.BodyLimit < 0 || opts.BodyLimit > maxBodyLimit {
		return "", errors.New("bodyLimit must be between 0 and 64 MiB")
	}
	params, err := opts.Persist.Fields()
	if err != nil {
		return "", err
	}
	params["bodyLimit"] = opts.BodyLimit
	var res struct {
		CaptureID string `json:"captureId"`
	}
	err = c.call(ctx, "startNetworkCapture", params, &res, 0)
	return res.CaptureID, err
}

// StopNetworkCapture stops the network capture, and uploads it when it was
// started with Persist.
func (c *Client) StopNetworkCapture(ctx context.Context) error {
	return c.call(ctx, "stopNetworkCapture", nil, nil, captureStopTimeout)
}

// StreamNetworkCapture follows the running network capture's events, as a
// tunnel's inspection stream carries them: body chunks, then each request's HAR
// entry. The instance ends the stream when the capture stops and refuses it
// while none runs, so close it once the capture stops.
func (c *Client) StreamNetworkCapture(ctx context.Context, opts tunnel.InspectionStreamOptions) (*tunnel.InspectionStream, error) {
	u, err := url.Parse(c.http.URL + "/session/network/events")
	if err != nil {
		return nil, err
	}
	// The token rides in the query, as on a tunnel's inspection stream, so browsers can follow it too.
	u.RawQuery = url.Values{"token": {c.http.Token}}.Encode()
	if opts.TokenSource == nil {
		opts.TokenSource = c.http.TokenSource
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = c.http.HTTPClient
	}
	return tunnel.FollowInspectionEvents(ctx, u.String(), opts), nil
}
