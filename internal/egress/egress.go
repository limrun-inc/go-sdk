// Package egress sets a running macOS instance's egress headers, for both the
// macos client and MacosInstanceService.New.
package egress

import (
	"context"

	"github.com/limrun-inc/go-sdk/internal/direct"
)

// Set is the body of the instance's PUT /egress-headers and of its answer,
// whose names differ from the SDK's: the values are headers and the secret
// references headersFromSecret.
type Set struct {
	Domains           []string          `json:"domains"`
	Headers           map[string]string `json:"headers,omitempty"`
	HeadersFromSecret map[string]string `json:"headersFromSecret,omitempty"`
}

// Put replaces the instance's whole egress header set and returns the set it
// applied, with empty maps rather than nil. A refusal is a *direct.HTTPError
// whose body is the instance's reason.
func Put(ctx context.Context, d direct.Client, set Set) (*Set, error) {
	if set.Domains == nil {
		set.Domains = []string{}
	}
	var applied Set
	if err := direct.WithReason(d.JSON(ctx, "PUT", "egress-headers", set, &applied)); err != nil {
		return nil, err
	}
	if applied.Domains == nil {
		applied.Domains = []string{}
	}
	if applied.Headers == nil {
		applied.Headers = map[string]string{}
	}
	if applied.HeadersFromSecret == nil {
		applied.HeadersFromSecret = map[string]string{}
	}
	return &applied, nil
}
