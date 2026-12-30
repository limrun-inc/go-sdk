package chrome

import (
	"context"

	"github.com/limrun-inc/go-sdk/tunnel"
)

// TunnelOptions configures StartTunnel. As on iOS, Android and macOS, HTTP and
// HTTPS through the tunnel are inspected when Inspection is nil.
type TunnelOptions = tunnel.DestinationOptions

// TunnelStatus is the instance's tunnel as GetTunnelStatus reports it.
type TunnelStatus = tunnel.DestinationStatus

// StartTunnel lets the browser reach destinations on this machine, such as a
// dev server, through a destination tunnel. localhost:port and IPv4:port
// selectors are reached at those addresses in the browser; domain selectors
// are dialed from this machine when the browser requests them. The browser
// trusts a CA only this instance holds, so inspection reads HTTPS too. One
// tunnel serves an instance at a time, and an instance created with a proxy
// takes none.
func (c *Client) StartTunnel(ctx context.Context, opts TunnelOptions) (*tunnel.Destination, error) {
	remote, err := tunnel.DestinationURL(c.http.URL)
	if err != nil {
		return nil, err
	}
	if opts.Inspection == nil {
		opts.Inspection = &tunnel.InspectionConfig{Enabled: true}
	}
	if opts.WebSocketDialer == nil {
		opts.WebSocketDialer = c.dialer
	}
	if opts.TokenSource == nil {
		opts.TokenSource = c.http.TokenSource
	}
	return tunnel.StartDestinationTCP(ctx, remote, c.http.Token, opts)
}

// GetTunnelStatus reports the instance's tunnel, if one is active.
func (c *Client) GetTunnelStatus(ctx context.Context) (*TunnelStatus, error) {
	return tunnel.GetDestinationStatus(ctx, c.http.URL, c.http.Token, c.http.HTTPClient)
}

// StopTunnel stops the tunnel with this ID; a tunnel that replaced it keeps running.
func (c *Client) StopTunnel(ctx context.Context, id string) error {
	return tunnel.StopDestination(ctx, c.http.URL, c.http.Token, id, c.http.HTTPClient)
}
