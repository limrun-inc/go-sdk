// Package token supplies the instance token that a request or connection uses.
package token

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/limrun-inc/go-sdk/internal/proxy"
)

// Source returns the current instance token.
type Source = func(context.Context) (string, error)

// sourceError is a source's own failure. Its text can look like the instance refusing the token,
// so a reconnect tells the two apart by type.
type sourceError struct{ err error }

func (e *sourceError) Error() string { return "getting the instance token: " + e.err.Error() }
func (e *sourceError) Unwrap() error { return e.err }

// SourceFailed reports whether err is a source's own failure, which a later attempt may not meet.
func SourceFailed(err error) bool {
	var failed *sourceError
	return errors.As(err, &failed)
}

// sourceTimeout keeps a source that never answers from holding a reconnect forever.
const sourceTimeout = 30 * time.Second

// Current is the token to use now: the source's when there is one, else the fixed one.
func Current(ctx context.Context, fixed string, source Source) (string, error) {
	if source == nil {
		return fixed, nil
	}
	ctx, cancel := context.WithTimeout(ctx, sourceTimeout)
	defer cancel()
	current, err := source(ctx)
	if err == nil && current == "" {
		err = errors.New("the token source returned an empty token")
	}
	if err != nil {
		return "", &sourceError{err}
	}
	return current, nil
}

// Endpoint is endpoint with the source's current token in its query. Without a source it is
// endpoint as given.
func Endpoint(ctx context.Context, endpoint string, source Source) (string, error) {
	if source == nil {
		return endpoint, nil
	}
	current, err := Current(ctx, "", source)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("token", current)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// HTTPClient is client with the source's current token on every request that carries a token.
// Other requests stay as they are, such as those to presigned URLs, or a redirect to another host
// whose URL brings its own Basic credentials. Without a source it is client as given.
func HTTPClient(client *http.Client, source Source) *http.Client {
	if source == nil {
		return client
	}
	if client == nil {
		client = proxy.Client()
	}
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	renewing := *client
	renewing.Transport = transport{base, source}
	return &renewing
}

type transport struct {
	base   http.RoundTripper
	source Source
}

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(req.Header.Get("Authorization"), "Bearer ") {
		return t.base.RoundTrip(req)
	}
	current, err := Current(req.Context(), "", t.source)
	if err != nil {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, err
	}
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+current)
	return t.base.RoundTrip(req)
}
