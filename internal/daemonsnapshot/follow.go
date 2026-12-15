// Package daemonsnapshot asks an instance's own daemon for its disk snapshot and follows the
// restore. The Gradle, iOS and macOS daemons serve the same pair: POST /snapshot takes the request
// and answers with the status at once, and GET /snapshot answers with the status.
package daemonsnapshot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/internal/stream"
)

// ErrUnavailable means the daemon answered POST /snapshot with 404 or 405: it predates snapshot
// requests, serves only the status, or keeps no snapshots. A 404 on the status that follows is a
// plain error, neither ErrUnavailable nor a missing instance, since the request was taken and a
// caller must not send it again another way.
var ErrUnavailable = errors.New("disk snapshot requests are unavailable; this instance may predate them or no longer exist")

// retry is how long to wait between reads of a daemon that answers JSON, and before reopening a
// stream that ended.
const retry = time.Second

var errDone = errors.New("done")

// Follow sends request with POST /snapshot, then follows the status until take returns true. A
// daemon that streams answers GET /snapshot with `snapshot` events, one per change. One from
// before the stream answers a single JSON status, and is then read again every second. ctx bounds
// the whole wait.
//
// request may hold the encryption key, so no error repeats it. An error body is the daemon's
// reason, which never does either.
func Follow[T any](ctx context.Context, c direct.Client, request any, take func(T) bool) error {
	url := strings.TrimRight(c.URL, "/") + "/snapshot"
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	res, err := c.Do(ctx, http.MethodPost, url, bytes.NewReader(body), "application/json", -1)
	if err != nil {
		return unavailable(err)
	}
	var status T
	err = json.NewDecoder(res.Body).Decode(&status)
	res.Body.Close()
	if err != nil {
		return err
	}
	if take(status) {
		return nil
	}

	for {
		res, err := c.DoWithHeader(ctx, http.MethodGet, url, nil, http.Header{"Accept": {"text/event-stream"}}, -1)
		if err != nil {
			return statusError(err)
		}
		if !strings.Contains(res.Header.Get("Content-Type"), "text/event-stream") {
			var status T
			err = json.NewDecoder(res.Body).Decode(&status)
			res.Body.Close()
			if err != nil {
				return err
			}
			if take(status) {
				return nil
			}
		} else {
			err = stream.Read(res.Body, func(e stream.Event) error {
				if e.Type != "snapshot" {
					return nil
				}
				var status T
				if err := json.Unmarshal([]byte(e.Data), &status); err != nil {
					return err
				}
				if take(status) {
					return errDone
				}
				return nil
			}, func() {}, func(time.Duration) {})
			res.Body.Close()
			if errors.Is(err, errDone) {
				return nil
			}
			// A status that does not parse is the daemon's answer. A stream that ended or broke is
			// opened again, unless ctx ended it.
			var syntax *json.SyntaxError
			var mismatch *json.UnmarshalTypeError
			if errors.As(err, &syntax) || errors.As(err, &mismatch) {
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		timer := time.NewTimer(retry)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// statusError keeps a 404 on the status from reading as the REST client's missing instance. The
// instance took the request, so a caller must not take it for a gone one and replace it.
func statusError(err error) error {
	var httpErr *direct.HTTPError
	if errors.As(err, &httpErr) && httpErr.Status == http.StatusNotFound {
		return errors.New(httpErr.Error())
	}
	return err
}

func unavailable(err error) error {
	if direct.IsHTTPError(err, http.StatusNotFound) || direct.IsHTTPError(err, http.StatusMethodNotAllowed) {
		return ErrUnavailable
	}
	return err
}
