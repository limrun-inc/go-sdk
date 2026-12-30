package android

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestStreamBatteryEstimateDecodesSamples(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			// The control socket NewClient opens; this test sends nothing on it.
			ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			for {
				if _, _, err := ws.ReadMessage(); err != nil {
					return
				}
			}
		}
		if r.URL.Path != "/session/battery/events" || r.Header.Get("Authorization") != "Bearer test" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		// A home screen second: the screen is charged to the launcher on top.
		fmt.Fprint(w, `data: {"ts":1796034001000,"startedAt":1796034000000,"device":"Pixel 7","capacityMilliampHours":4356,`+
			`"drawMilliamps":385.6,"usedMilliampHours":0.107,"usedPercent":0.002,"parts":{"screen":330,"idle":48.9,"cpu":6.7},`+
			`"apps":[{"uid":10023,"packages":["app.lawnchair"],"foreground":true,"drawMilliamps":330,"usedMilliampHours":0.092,`+
			`"usedPercent":0.002,"backgroundMilliampHours":0,"parts":{"screen":330}}]}`+"\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, "test", WithReconnect(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := c.StreamBatteryEstimate(ctx)
	defer s.Stop()
	select {
	case sample := <-s.Entries():
		if sample.Device != "Pixel 7" || sample.CapacityMilliampHours != 4356 || sample.DrawMilliamps != 385.6 ||
			sample.Parts["screen"] != 330 || sample.CPUOverloadPercent != nil || sample.OnCharger {
			t.Fatalf("sample=%+v", sample)
		}
		if len(sample.Apps) != 1 || !sample.Apps[0].Foreground || sample.Apps[0].Packages[0] != "app.lawnchair" ||
			sample.Apps[0].UsedMilliampHours != 0.092 {
			t.Fatalf("apps=%+v", sample.Apps)
		}
	case err := <-s.Err():
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("no sample")
	}
}
