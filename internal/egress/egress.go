// Package egress sets a running macOS instance's egress headers, for both the
// macos client and MacosInstanceService.New.
package egress

import (
	"context"

	"github.com/limrun-inc/go-sdk/internal/direct"
)

// Put replaces the instance's whole egress header set with PUT
// /egress-headers and decodes the set it applied into applied. A refusal is a
// *direct.HTTPError whose body is the instance's reason.
func Put(ctx context.Context, d direct.Client, set, applied any) error {
	return direct.WithReason(d.JSON(ctx, "PUT", "egress-headers", set, applied))
}
