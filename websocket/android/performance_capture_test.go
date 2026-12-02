package android

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestPerformanceCaptureMessages(t *testing.T) {
	frames := make(chan map[string]json.RawMessage, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var req map[string]json.RawMessage
			if ws.ReadJSON(&req) != nil {
				return
			}
			frames <- req
			var id, kind string
			json.Unmarshal(req["id"], &id)
			json.Unmarshal(req["type"], &kind)
			payload := map[string]any{}
			if kind == "startPerformanceCapture" {
				payload["captureId"] = "perf-1"
			}
			_ = ws.WriteJSON(map[string]any{"type": kind + "Result", "id": id, "payload": payload})
		}
	}))
	defer srv.Close()
	c, err := NewClient(srv.URL, "test", WithReconnect(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ttl := int64(3600)
	if err := c.StartPerformanceCapture(ctx, &ttl); err != nil {
		t.Fatal(err)
	}
	start := <-frames
	if string(start["type"]) != `"startPerformanceCapture"` || string(start["ttlSeconds"]) != "3600" {
		t.Fatalf("start=%v", start)
	}
	// A performance capture always persists, so the start carries no persist field.
	if _, ok := start["persist"]; ok {
		t.Fatalf("start sent persist: %v", start)
	}
	if err := c.StopPerformanceCapture(ctx); err != nil {
		t.Fatal(err)
	}
	if stop := <-frames; string(stop["type"]) != `"stopPerformanceCapture"` {
		t.Fatalf("stop=%v", stop)
	}

	zero := int64(0)
	if err := c.StartPerformanceCapture(ctx, &zero); err == nil {
		t.Fatal("a zero TTL was accepted")
	}
	select {
	case frame := <-frames:
		t.Fatalf("a rejected TTL was sent: %v", frame)
	default:
	}
}
