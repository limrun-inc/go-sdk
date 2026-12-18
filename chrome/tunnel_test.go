package chrome_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/chrome"
	"github.com/limrun-inc/go-sdk/tunnel"
)

// The browser's tunnel inspects nothing, so a start turns inspection off even
// when the caller asks for it, and dials the instance with its token.
func TestTunnelStartsWithoutInspection(t *testing.T) {
	type start struct {
		path, auth string
		message    map[string]any
	}
	starts := make(chan start, 1)
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/signaling" {
			ws, err := upgrader.Upgrade(w, r, nil)
			if err == nil {
				defer ws.Close()
				for _, _, err := ws.ReadMessage(); err == nil; _, _, err = ws.ReadMessage() {
				}
			}
			return
		}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		_, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		var message map[string]any
		_ = json.Unmarshal(data, &message)
		starts <- start{r.URL.Path, r.Header.Get("Authorization"), message}
		_ = ws.WriteJSON(map[string]any{"type": "error", "code": "TEST_DONE"})
	}))
	t.Cleanup(srv.Close)
	client := connect(t, srv.URL)

	_, _ = client.StartTunnel(context.Background(), chrome.TunnelOptions{
		Selectors:  []string{"localhost:3000"},
		Inspection: &tunnel.InspectionConfig{Enabled: true, CaptureBodies: true},
	})
	got := <-starts
	if got.path != "/tunnel" || got.auth != "Bearer control" {
		t.Errorf("dialed %s with %q, want /tunnel with the instance token", got.path, got.auth)
	}
	inspection, _ := got.message["inspection"].(map[string]any)
	if inspection["enabled"] != false || inspection["captureBodies"] != false {
		t.Errorf("start asked for inspection %v", inspection)
	}
}
