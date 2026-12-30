package chrome

import (
	"context"
	"net/http"

	"github.com/limrun-inc/go-sdk/internal/direct"
)

// blockedDomains is the document the instance takes and answers with.
type blockedDomains struct {
	Domains []string `json:"domains"`
}

// SetBlockedDomains replaces the names the browser cannot reach, for pages and
// everything they load, and returns the list in force. Each entry is an exact
// name, or a "*." wildcard that covers every subdomain but not the name itself:
// blocking a whole site takes both "example.com" and "*.example.com". No names
// unblocks everything. A page load of a blocked name fails with
// net::ERR_BLOCKED_BY_ADMINISTRATOR. Connections the browser already holds stay
// open.
func (c *Client) SetBlockedDomains(ctx context.Context, domains []string) ([]string, error) {
	if domains == nil {
		domains = []string{}
	}
	var out blockedDomains
	if err := c.http.JSON(ctx, http.MethodPut, "/blocked-domains", blockedDomains{Domains: domains}, &out); err != nil {
		return nil, direct.WithReason(err)
	}
	return out.Domains, nil
}

// GetBlockedDomains returns the names the browser cannot reach.
func (c *Client) GetBlockedDomains(ctx context.Context) ([]string, error) {
	var out blockedDomains
	if err := c.http.JSON(ctx, http.MethodGet, "/blocked-domains", nil, &out); err != nil {
		return nil, direct.WithReason(err)
	}
	return out.Domains, nil
}
