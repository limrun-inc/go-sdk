// Package token supplies the instance token that a request or connection uses.
package token

import (
	"context"
	"net/http"
	"net/url"

	"github.com/limrun-inc/go-sdk/internal/proxy"
)

// Source returns the current instance token.
type Source = func(context.Context) (string, error)

// Current is the token to use now: the source's when there is one, else the fixed one.
func Current(ctx context.Context, fixed string, source Source) (string, error) {
	if source == nil {
		return fixed, nil
	}
	return source(ctx)
}

// Endpoint is endpoint with the source's current token in its query. Without a source it is
// endpoint as given.
func Endpoint(ctx context.Context, endpoint string, source Source) (string, error) {
	if source == nil {
		return endpoint, nil
	}
	current, err := source(ctx)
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
// Requests without one, such as those to presigned URLs, stay as they are. Without a source it is
// client as given.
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
	if req.Header.Get("Authorization") == "" {
		return t.base.RoundTrip(req)
	}
	current, err := t.source(req.Context())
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
