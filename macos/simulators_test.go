package macos_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/macos"
)

// TestSimulators stands in for limacvm, which tells each signaling socket the
// booted simulators on connect and serves the same list at /simulators.
func TestSimulators(t *testing.T) {
	const list = `[{"udid":"A1B2","name":"iPhone 17 Pro","deviceType":"com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro","runtime":"com.apple.CoreSimulator.SimRuntime.iOS-27-2","state":"booted","streamable":true}]`
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/signaling":
			ws, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"simulatorsChanged","simulators":`+list+`}`))
			for {
				if _, _, err := ws.ReadMessage(); err != nil {
					return
				}
			}
		case "/simulators":
			if r.Header.Get("Authorization") != "Bearer control" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(list))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := macos.NewClient(srv.URL, "control")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })

	changed := make(chan []macos.Simulator, 1)
	stop := c.OnSimulatorsChange(func(s []macos.Simulator) { changed <- s })
	defer stop()
	select {
	case got := <-changed:
		if len(got) != 1 || got[0].UDID != "A1B2" || got[0].State != "booted" || !got[0].Streamable {
			t.Fatalf("OnSimulatorsChange got %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OnSimulatorsChange never fired")
	}
	// A callback registered after the report hears the list at once.
	late := make(chan []macos.Simulator, 1)
	c.OnSimulatorsChange(func(s []macos.Simulator) { late <- s })()
	if got := <-late; len(got) != 1 {
		t.Fatalf("a late OnSimulatorsChange got %+v", got)
	}

	listed, err := c.ListSimulators(context.Background())
	if err != nil || len(listed) != 1 || listed[0].Name != "iPhone 17 Pro" {
		t.Fatalf("ListSimulators = %+v, %v", listed, err)
	}
	conn, err := c.SimulatorConnection("A1B2")
	if err != nil || conn.APIURL != srv.URL+"/simulators/A1B2" ||
		conn.EndpointWebSocketURL != strings.Replace(srv.URL, "http://", "ws://", 1)+"/simulators/A1B2/signaling" {
		t.Fatalf("SimulatorConnection = %+v, %v", conn, err)
	}
}
