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

func TestStreamPerformanceDecodesAndroidSamples(t *testing.T) {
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
		if r.URL.Path != "/session/performance/events" || r.Header.Get("Authorization") != "Bearer test" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		// An Android sample from a runtime that reads disk counters, the main thread labelled "main".
		fmt.Fprint(w, `data: {"ts":1796034000000,"bundleId":"com.example.app","pid":4242,"startedAt":1796033990000,`+
			`"cpuPercent":12.5,"footprintBytes":104857600,"peakFootprintBytes":125829120,"threadCount":31,`+
			`"diskReadBytesPerSecond":1550761,"diskWriteBytesPerSecond":0,`+
			`"topThreads":[{"name":"main","cpuPercent":9.5},{"name":"RenderThread","cpuPercent":3}]}`+"\n\n")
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
	s := c.StreamPerformance(ctx)
	defer s.Stop()
	select {
	case sample := <-s.Entries():
		if sample.BundleID != "com.example.app" || sample.PID != 4242 || sample.FootprintBytes != 104857600 ||
			sample.PeakFootprintBytes != 125829120 || sample.ThreadCount != 31 {
			t.Fatalf("sample=%+v", sample)
		}
		if sample.CPUPercent == nil || *sample.CPUPercent != 12.5 {
			t.Fatalf("cpuPercent=%v", sample.CPUPercent)
		}
		if sample.DiskReadBytesPerSecond == nil || *sample.DiskReadBytesPerSecond != 1550761 {
			t.Fatalf("diskReadBytesPerSecond=%v", sample.DiskReadBytesPerSecond)
		}
		// An idle second reports zero, which must not decode as absent.
		if sample.DiskWriteBytesPerSecond == nil || *sample.DiskWriteBytesPerSecond != 0 {
			t.Fatalf("diskWriteBytesPerSecond=%v", sample.DiskWriteBytesPerSecond)
		}
		if len(sample.TopThreads) != 2 || sample.TopThreads[0].Name != "main" {
			t.Fatalf("topThreads=%+v", sample.TopThreads)
		}
	case err := <-s.Err():
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("no sample")
	}
}
