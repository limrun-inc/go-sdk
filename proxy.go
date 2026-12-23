package limrun

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/limrun-inc/go-sdk/internal/requestconfig"
	"github.com/limrun-inc/go-sdk/option"
)

// ProxyAllTraffic is the single domain entry of a proxy that takes all of an
// instance's supported traffic instead of a list of domains. On iOS this
// covers HTTP and HTTPS clients that use the system proxy.
const ProxyAllTraffic = "*"

// ProxyService manages an organization's proxies. A proxy is a forward proxy of
// yours, such as a residential proxy provider's endpoint, that instances send
// chosen domains, or all their traffic, through. An instance picks one by name
// in its spec's Proxy at create.
type ProxyService struct {
	Options []option.RequestOption
}

func NewProxyService(opts ...option.RequestOption) ProxyService {
	return ProxyService{Options: opts}
}

// ProxyInstance is a running instance that named a proxy at create.
type ProxyInstance struct {
	ID string `json:"id"`
	// One of "ios", "android", "macos".
	Platform string `json:"platform"`
	State    string `json:"state"`
}

// Proxy is one of an organization's proxies. Limrun connects to it over TLS and
// never passes its username or password to an instance.
type Proxy struct {
	ID string `json:"id"`
	// The name instances use in their spec's Proxy.
	Name string `json:"name"`
	// The proxy's address as `https://host:port`.
	URL string `json:"url"`
	// The stored username. Returned only to a caller who may change the proxy,
	// and empty when the username is kept in a secret.
	Username string `json:"username,omitempty"`
	// The ID of the secret holding the username, when it is kept in one.
	UsernameSecret string `json:"usernameSecret,omitempty"`
	// The ID of the secret holding the password. Empty for a proxy whose provider
	// takes only a username.
	PasswordSecret string `json:"passwordSecret,omitempty"`
	// Exact names or `*.` wildcards, or the single entry [ProxyAllTraffic].
	Domains []string `json:"domains"`
	// The running instances that named this proxy and that the caller may read.
	Instances []ProxyInstance `json:"instances"`
	CreatedAt time.Time       `json:"createdAt"`
}

// AllTraffic reports whether the proxy takes all of an instance's traffic.
func (p Proxy) AllTraffic() bool {
	return len(p.Domains) == 1 && p.Domains[0] == ProxyAllTraffic
}

type ProxyNewParams struct {
	// Lowercase letters, digits and dashes, at most 63 characters. Cannot be
	// changed.
	Name string `json:"name"`
	// The proxy's address as `https://host:port`. Only `https` is accepted, and
	// the address carries no username or password.
	URL string `json:"url"`
	// The proxy username, stored as written. `{instance}` in it becomes a stable
	// key per instance, which a provider that supports sessions uses to give each
	// instance its own. Give this or UsernameSecret, not both.
	Username string `json:"username,omitempty"`
	// A secret that holds the username, for a provider whose username is itself a
	// key: a secret ID, or `name/<name>`. Needs read permission on that secret.
	UsernameSecret string `json:"usernameSecret,omitempty"`
	// The secret holding the proxy password: a secret ID, or `name/<name>`. Needs
	// read permission on that secret. A stored Username needs one.
	PasswordSecret string `json:"passwordSecret,omitempty"`
	// Exact names or `*.` wildcards. The single entry [ProxyAllTraffic] sends all
	// traffic through the proxy, which only a macOS instance can do: every TCP
	// connection its guest opens to a public address goes through the proxy, other
	// UDP than DNS is dropped, and DNS lookups still leave from Limrun.
	Domains []string `json:"domains"`
}

// ProxyUpdateParams replaces each value that is set. The host of URL cannot
// change: the secrets belong to the host they were saved for.
type ProxyUpdateParams struct {
	URL            string   `json:"url,omitempty"`
	Username       string   `json:"username,omitempty"`
	UsernameSecret string   `json:"usernameSecret,omitempty"`
	PasswordSecret string   `json:"passwordSecret,omitempty"`
	Domains        []string `json:"domains,omitempty"`
}

type ProxyListResponse struct {
	Proxies []Proxy `json:"proxies"`
}

func proxiesPath(organizationID string, segments ...string) (string, error) {
	if organizationID == "" {
		return "", errors.New("missing required organizationID parameter")
	}
	path := "v1/organizations/" + url.PathEscape(organizationID) + "/proxies"
	for _, segment := range segments {
		if segment == "" {
			return "", errors.New("missing required id parameter")
		}
		path += "/" + url.PathEscape(segment)
	}
	return path, nil
}

// New saves a proxy.
func (r *ProxyService) New(ctx context.Context, organizationID string, params ProxyNewParams, opts ...option.RequestOption) (res *Proxy, err error) {
	path, err := proxiesPath(organizationID)
	if err != nil {
		return nil, err
	}
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, slices.Concat(r.Options, opts)...)
	return
}

// List returns the organization's proxies, with the running instances on each.
func (r *ProxyService) List(ctx context.Context, organizationID string, opts ...option.RequestOption) (res *ProxyListResponse, err error) {
	path, err := proxiesPath(organizationID)
	if err != nil {
		return nil, err
	}
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, slices.Concat(r.Options, opts)...)
	return
}

// Update changes a proxy. A domain added applies to new instances only; a
// domain removed stops working for running instances too.
func (r *ProxyService) Update(ctx context.Context, organizationID, id string, params ProxyUpdateParams, opts ...option.RequestOption) (res *Proxy, err error) {
	path, err := proxiesPath(organizationID, id)
	if err != nil {
		return nil, err
	}
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, params, &res, slices.Concat(r.Options, opts)...)
	return
}

// Delete removes a proxy, also one that running instances use: their
// connections through it then fail and never go out directly. The secrets it
// named are kept.
func (r *ProxyService) Delete(ctx context.Context, organizationID, id string, opts ...option.RequestOption) error {
	path, err := proxiesPath(organizationID, id)
	if err != nil {
		return err
	}
	options := slices.Concat(r.Options, []option.RequestOption{option.WithHeader("Accept", "*/*")}, opts)
	return requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, options...)
}

// ProxyFailureMessage returns the API's explanation when an instance could
// not start its proxy. For a create with Wait set to false, check the
// instance's Status.TerminationReason for "ProxyFailed" and read Status.ErrorMessage.
func ProxyFailureMessage(err error) (string, bool) {
	var response *Error
	if !errors.As(err, &response) || response == nil || response.StatusCode != http.StatusUnprocessableEntity {
		return "", false
	}
	var body struct{ Reason, Message string }
	if json.Unmarshal([]byte(response.RawJSON()), &body) != nil || body.Reason != "ProxyFailed" || body.Message == "" {
		return "", false
	}
	return body.Message, true
}
