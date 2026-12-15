package limrun

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/internal/egress"
	"github.com/limrun-inc/go-sdk/internal/requestconfig"
	"github.com/limrun-inc/go-sdk/macos"
	"github.com/limrun-inc/go-sdk/option"
)

// MacosEgress holds a macOS instance's own outbound traffic settings, given
// in MacosInstanceNewParamsSpec.Egress.
type MacosEgress struct {
	// Headers are the domains whose requests from the instance carry headers,
	// next to Limrun-Instance-Id, with no tunnel, and those headers. See
	// newWithEgressHeaders for how New applies them.
	Headers *MacosEgressHeaders
}

// MacosEgressHeaders are the domains whose requests from a macOS instance
// carry headers and those headers: Values, and FromSecret references the
// instance reads with its role. Give them in MacosInstanceNewParamsSpec.Egress,
// or send them to a running instance with MacosClient.SetEgressHeaders.
type MacosEgressHeaders = macos.EgressHeaders

// MacosEgressHeadersLabel is the label New gives an instance created with
// EgressHeaders, so ReuseIfExists returns only one with the same egress
// settings.
const MacosEgressHeadersLabel = "egress-headers"

// egressHeaderRetryDelays are the waits between attempts; tests shorten them.
var egressHeaderRetryDelays = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second}

// MacosEgressHeadersError reports that New created a macOS instance but
// setting its Egress.Headers failed. Deleted tells whether New deleted the
// instance; with ReuseIfExists it never does. It unwraps to the instance's
// answer, so IsDirectInstanceHTTPError(err, 400) matches a refused set.
type MacosEgressHeadersError struct {
	Instance *MacosInstance
	Deleted  bool
	Err      error
}

func (e *MacosEgressHeadersError) Error() string {
	if e.Deleted {
		return fmt.Sprintf("%v\nDeleted macOS instance %s.", e.Err, e.Instance.Metadata.ID)
	}
	return fmt.Sprintf("%v\nmacOS instance %s is still running.", e.Err, e.Instance.Metadata.ID)
}

func (e *MacosEgressHeadersError) Unwrap() error { return e.Err }

// newWithEgressHeaders creates the instance without Egress, which the API
// does not take, and applies Egress.Headers once it is ready. It waits for the
// instance even when Wait is false, labels it with a digest of the egress
// settings, and sends the whole set with PUT /egress-headers, the request
// MacosClient.SetEgressHeaders sends. A 502, another 5xx or a network error is
// retried with backoff. A refused set (400), a secret that can never be read
// (503) or running out of retries deletes the instance, unless ReuseIfExists
// is set, and returns a *MacosEgressHeadersError. A reused instance is sent
// the set again, which changes nothing.
func (r *MacosInstanceService) newWithEgressHeaders(ctx context.Context, params MacosInstanceNewParams, opts ...option.RequestOption) (*MacosInstance, error) {
	set := *params.Spec.Egress.Headers
	params.Spec.Egress = nil
	params.Wait = Bool(true)
	labels := maps.Clone(params.Metadata.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	labels[MacosEgressHeadersLabel] = MacosEgressHeadersLabelValue(set)
	params.Metadata.Labels = labels

	httpClient, err := r.instanceHTTPClient(ctx, opts...)
	if err != nil {
		return nil, err
	}
	instance, err := r.post(ctx, params, opts...)
	if err != nil {
		return nil, err
	}
	instanceAPI := direct.Client{URL: instance.Status.APIURL, Token: instance.Status.Token, HTTPClient: httpClient}
	if err = putEgressHeadersWithRetry(ctx, instanceAPI, set); err == nil {
		return instance, nil
	}
	deleted := false
	if !params.ReuseIfExists.Or(false) {
		// The caller's context may be what ended the set; the delete still runs.
		deleteCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		deleted = r.Delete(deleteCtx, instance.Metadata.ID, opts...) == nil
		cancel()
	}
	return nil, &MacosEgressHeadersError{Instance: instance, Deleted: deleted, Err: err}
}

// instanceHTTPClient is the HTTP client the request options give the API
// calls, such as option.WithHTTPClient, so the requests New sends to the
// instance itself go through the same transport, proxy, TLS settings and
// timeouts.
func (r *MacosInstanceService) instanceHTTPClient(ctx context.Context, opts ...option.RequestOption) (*http.Client, error) {
	cfg, err := requestconfig.NewRequestConfig(ctx, http.MethodPut, "", nil, nil, slices.Concat(r.Options, opts)...)
	if err != nil {
		return nil, err
	}
	if cfg.CustomHTTPDoer != nil {
		return &http.Client{Transport: doerTransport{cfg.CustomHTTPDoer}}, nil
	}
	return cfg.HTTPClient, nil
}

// doerTransport sends requests through an option.WithHTTPClient value that is
// not an *http.Client.
type doerTransport struct{ doer requestconfig.HTTPDoer }

func (t doerTransport) RoundTrip(req *http.Request) (*http.Response, error) { return t.doer.Do(req) }

func putEgressHeadersWithRetry(ctx context.Context, d direct.Client, set MacosEgressHeaders) error {
	if d.URL == "" || d.Token == "" {
		return errors.New("setting the egress headers: the instance has no API URL or token")
	}
	for attempt := 0; ; attempt++ {
		_, err := egress.Put(ctx, d, egress.Set{Domains: set.Domains, Headers: set.Values, HeadersFromSecret: set.FromSecret})
		if err == nil || attempt >= len(egressHeaderRetryDelays) || !retryableEgressHeadersError(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(egressHeaderRetryDelays[attempt]):
		}
	}
}

// retryableEgressHeadersError tells whether a failed set may pass when sent
// again: a network error, or a 5xx other than 503, which means a secret can
// never be read. A 4xx is a refused set.
func retryableEgressHeadersError(err error) bool {
	var he *direct.HTTPError
	if !errors.As(err, &he) {
		return true
	}
	return he.Status >= 500 && he.Status != 503
}

// MacosEgressHeadersLabelValue is the digest New labels an instance with: of
// the domains, header names and secret references, in any order and case.
// Header values are left out: a reused instance is sent them again, and a
// digest of a short value in a label the whole organization reads could be
// guessed back. The TypeScript SDK computes the same digest.
func MacosEgressHeadersLabelValue(set MacosEgressHeaders) string {
	lower := func(names []string) []string {
		out := []string{}
		for _, name := range names {
			name = strings.ToLower(name)
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
		slices.Sort(out)
		return out
	}
	references := [][2]string{}
	for name, target := range set.FromSecret {
		references = append(references, [2]string{strings.ToLower(name), target})
	}
	slices.SortFunc(references, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
	// Encoded as JavaScript's JSON.stringify does, so both SDKs label alike;
	// these keys are fixed for the same reason.
	var canonical bytes.Buffer
	encoder := json.NewEncoder(&canonical)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(struct {
		Domains           []string    `json:"domains"`
		Headers           []string    `json:"headers"`
		HeadersFromSecret [][2]string `json:"headersFromSecret"`
	}{lower(set.Domains), lower(slices.Collect(maps.Keys(set.Values))), references})
	sum := sha256.Sum256(bytes.TrimSuffix(canonical.Bytes(), []byte("\n")))
	return hex.EncodeToString(sum[:])[:16]
}
