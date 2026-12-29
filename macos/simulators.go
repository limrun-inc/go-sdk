package macos

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
)

// Simulator is an iOS simulator booted inside the instance, with xcrun simctl,
// Xcode or Simulator.app. SimulatorConnection reaches it as an iOS instance.
type Simulator struct {
	UDID string `json:"udid"`
	// Name is the device's name, as xcrun simctl list shows it.
	Name string `json:"name"`
	// DeviceType is, for example, com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro.
	DeviceType string `json:"deviceType"`
	// Runtime is, for example, com.apple.CoreSimulator.SimRuntime.iOS-27-2.
	Runtime string `json:"runtime"`
	// State is booting, or booted once iOS has finished booting and the
	// simulator takes every request. Either streams once its screen is up.
	State string `json:"state"`
}

// simulatorWatch holds the latest list the instance reported and who wants it.
type simulatorWatch struct {
	mu        sync.Mutex
	known     bool
	list      []Simulator
	next      int
	listeners map[int]chan []Simulator
}

// offer hands list to a listener, replacing one it has not taken yet, so a slow
// listener skips to the latest list. The caller holds the watch's lock.
func offer(updates chan []Simulator, list []Simulator) {
	select {
	case <-updates:
	default:
	}
	updates <- slices.Clone(list)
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
//
// fn runs on a goroutine of its own, one call at a time and in order, with a
// copy of the list it may keep. A slow fn skips to the latest list, and one
// that panics stops only its own updates.
func (c *Client) OnSimulatorsChange(fn func([]Simulator)) func() {
	updates := make(chan []Simulator, 1)
	w := &c.simulators
	w.mu.Lock()
	if w.listeners == nil {
		w.listeners = map[int]chan []Simulator{}
	}
	id := w.next
	w.next++
	w.listeners[id] = updates
	if w.known {
		offer(updates, w.list)
	}
	w.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil && c.log != nil {
				c.log("error", fmt.Sprintf("OnSimulatorsChange callback panicked: %v", r))
			}
		}()
		for list := range updates {
			fn(list)
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			w.mu.Lock()
			delete(w.listeners, id)
			close(updates)
			w.mu.Unlock()
		})
	}
}

// SimulatorConnection is a booted simulator's URLs and token, the fields an iOS
// instance's status gives.
type SimulatorConnection struct {
	APIURL               string
	EndpointWebSocketURL string
	// Token is the token of the macOS client's latest connection, which needs full control. It can
	// expire while that connection stays open, so give a client that starts later your own
	// ios.WithTokenSource.
	Token string
}

// SimulatorConnection returns a simulator's URLs and token. A booting
// simulator's stream waits for its screen, and every request works once it is
// booted. Pass APIURL
// and Token to ios.NewClient to drive the simulator as an iOS instance, or
// stream EndpointWebSocketURL into RemoteControl from @limrun/ui.
func (c *Client) SimulatorConnection(udid string) (SimulatorConnection, error) {
	u, err := url.Parse(c.http.URL)
	if err != nil {
		return SimulatorConnection{}, err
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/simulators/" + udid
	u.RawPath, u.RawQuery, u.Fragment = "", "", ""
	api := u.String()
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return SimulatorConnection{}, fmt.Errorf("unsupported apiUrl protocol for streaming: %s", u.Scheme)
	}
	u.Path += "/signaling"
	return SimulatorConnection{APIURL: api, EndpointWebSocketURL: u.String(), Token: c.signal.Token()}, nil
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
	defer w.mu.Unlock()
	w.known, w.list = true, msg.Simulators
	for _, updates := range w.listeners {
		offer(updates, w.list)
	}
}
