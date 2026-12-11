package macos

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// Simulator is an iOS simulator booted inside the instance, with xcrun simctl,
// Xcode or Simulator.app. RemoteControl from @limrun/ui streams it from
// SimulatorStreamURL.
type Simulator struct {
	UDID string `json:"udid"`
	// Name is the device's name, as xcrun simctl list shows it.
	Name string `json:"name"`
	// DeviceType is, for example, com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro.
	DeviceType string `json:"deviceType"`
	// Runtime is, for example, com.apple.CoreSimulator.SimRuntime.iOS-27-2.
	Runtime string `json:"runtime"`
	// State is booting or booted. A simulator streams once it is booted.
	State string `json:"state"`
}

// simulatorWatch holds the latest list the instance reported and who wants it.
type simulatorWatch struct {
	mu        sync.Mutex
	known     bool
	list      []Simulator
	next      int
	listeners map[int]func([]Simulator)
}

// ListSimulators returns the iOS simulators booted or booting inside the
// instance. It needs a full-control token.
func (c *Client) ListSimulators(ctx context.Context) ([]Simulator, error) {
	var out []Simulator
	if err := c.http.JSON(ctx, http.MethodGet, "simulators", nil, &out); err != nil {
		return nil, withReason(err)
	}
	return out, nil
}

// OnSimulatorsChange calls fn with the simulators booted inside the instance:
// once the instance reports them, and again whenever a simulator boots or shuts
// down. It returns a function that stops it. It needs a full-control token.
func (c *Client) OnSimulatorsChange(fn func([]Simulator)) func() {
	w := &c.simulators
	w.mu.Lock()
	if w.listeners == nil {
		w.listeners = map[int]func([]Simulator){}
	}
	id := w.next
	w.next++
	w.listeners[id] = fn
	known, list := w.known, w.list
	w.mu.Unlock()
	if known {
		fn(list)
	}
	return func() {
		w.mu.Lock()
		delete(w.listeners, id)
		w.mu.Unlock()
	}
}

// SimulatorStreamURL returns the URL RemoteControl from @limrun/ui streams a
// booted simulator from, with this instance's token. The instance starts the
// stream on the first connection.
func (c *Client) SimulatorStreamURL(udid string) (string, error) {
	u, err := url.Parse(c.http.URL)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("unsupported apiUrl protocol for streaming: %s", u.Scheme)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/simulators/" + udid + "/signaling"
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// simulatorsChanged takes a simulatorsChanged message from signaling.
func (c *Client) simulatorsChanged(data json.RawMessage) {
	var msg struct {
		Simulators []Simulator `json:"simulators"`
	}
	if json.Unmarshal(data, &msg) != nil || msg.Simulators == nil {
		return
	}
	w := &c.simulators
	w.mu.Lock()
	w.known, w.list = true, msg.Simulators
	listeners := make([]func([]Simulator), 0, len(w.listeners))
	for _, fn := range w.listeners {
		listeners = append(listeners, fn)
	}
	w.mu.Unlock()
	for _, fn := range listeners {
		fn(msg.Simulators)
	}
}
