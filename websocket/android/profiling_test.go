package android

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// profilingServer stands in for an instance and records each request as path and body.
func profilingServer(t *testing.T, status int, answer string) (string, *[]string) {
	t.Helper()
	for _, v := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY"} {
		t.Setenv(v, "")
	}
	requests := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer t" {
			t.Errorf("request = %s with Authorization %q", r.Method, r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		*requests = append(*requests, r.URL.Path+" "+string(body))
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, requests
}

func TestReportMemory(t *testing.T) {
	url, requests := profilingServer(t, http.StatusOK, `{"bundleId":"com.example.app","pid":7,"footprintBytes":10,`+
		`"javaHeap":{"sizeBytes":4,"allocatedBytes":3},"objects":{"activities":3},"openActivities":1}`)
	report, err := ReportMemory(context.Background(), url, "t", &MemoryReportOptions{BundleID: "com.example.app"})
	if err != nil {
		t.Fatal(err)
	}
	if report.PID != 7 || report.JavaHeap == nil || report.JavaHeap.AllocatedBytes != 3 || report.NativeHeap != nil ||
		report.Objects == nil || report.Objects.Activities != 3 || report.OpenActivities == nil || *report.OpenActivities != 1 {
		t.Fatalf("report = %+v", *report)
	}
	if want := []string{`/performance/memory {"bundleId":"com.example.app"}`}; !reflect.DeepEqual(*requests, want) {
		t.Fatalf("requests = %v, want %v", *requests, want)
	}
}

func TestDumpHeapSavesTheFile(t *testing.T) {
	url, requests := profilingServer(t, http.StatusOK, "JAVA PROFILE\x00\xff")
	path := filepath.Join(t.TempDir(), "heap.hprof")
	if err := DumpHeap(context.Background(), url, "t", path, nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "JAVA PROFILE\x00\xff" {
		t.Fatalf("file = %q", data)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("file info = %v, %v, want mode 0600", info, err)
	}
	if want := []string{"/performance/heap {}"}; !reflect.DeepEqual(*requests, want) {
		t.Fatalf("requests = %v, want %v", *requests, want)
	}
}

func TestProfilingRefusals(t *testing.T) {
	url, _ := profilingServer(t, http.StatusUnprocessableEntity, `{"message":"com.example.app is not debuggable"}`)
	path := filepath.Join(t.TempDir(), "heap.hprof")
	err := DumpHeap(context.Background(), url, "t", path, nil)
	if err == nil || !strings.Contains(err.Error(), "not debuggable") {
		t.Fatalf("error = %v, want the instance message", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a refused dump left a file behind")
	}

	url, _ = profilingServer(t, http.StatusNotFound, "Not found")
	if _, err := ReportMemory(context.Background(), url, "t", nil); !errors.Is(err, ErrAppProfilingUnavailable) {
		t.Fatalf("error = %v, want ErrAppProfilingUnavailable", err)
	}
}

func TestMonitorAppReportsEveryEventInOrderUntilStopped(t *testing.T) {
	events := make(chan string, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var req map[string]any
			if ws.ReadJSON(&req) != nil {
				return
			}
			_ = ws.WriteJSON(map[string]any{"type": req["type"].(string) + "Result", "id": req["id"], "payload": map[string]any{}})
			event := func(kind string, fields string) {
				var msg map[string]any
				_ = json.Unmarshal([]byte(fields), &msg)
				msg["type"], msg["execId"], msg["packageName"] = kind, req["execId"], "com.test"
				_ = ws.WriteJSON(msg)
			}
			switch req["type"] {
			case "monitorApp":
				event("monitorExit", `{"reason":"crash"}`)
				event("appHang", `{"hang":{"pid":7,"hangId":1,"durationMs":1001}}`)
				event("monitorExit", `{"reason":"exit"}`)
			case "launchApp":
				if req["hangs"] != true {
					t.Errorf("launchApp with OnHang sent hangs=%v", req["hangs"])
				}
				event("appHang", `{"hang":{"pid":8,"hangId":2,"durationMs":3000}}`)
				event("appExit", `{"reason":"exit"}`)
				event("appHang", `{"hang":{"pid":8,"hangId":3,"durationMs":1000}}`)
			case "unwatchApp":
				event("monitorExit", `{"reason":"terminated"}`)
			}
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
	callbacks := AppMonitorCallbacks{
		OnExit: func(_ []string, info AppExitInfo) { events <- string(info.Reason) },
		OnHang: func(hang AppHangInfo) { events <- hang.PackageName + " hang" },
	}
	expect := func(want ...string) {
		t.Helper()
		for _, w := range want {
			select {
			case got := <-events:
				if got != w {
					t.Fatalf("event = %q, want %q", got, w)
				}
			case <-ctx.Done():
				t.Fatalf("no event, want %q", w)
			}
		}
	}
	watch, err := c.MonitorApp(ctx, "com.test", callbacks)
	if err != nil {
		t.Fatal(err)
	}
	expect("crash", "com.test hang", "exit")
	if err := watch.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	// The launch's events come next, so the stopped monitor's last exit was dropped.
	if _, err := c.LaunchApp(ctx, "com.test", &LaunchAppOptions{OnHang: callbacks.OnHang, OnExit: callbacks.OnExit}); err != nil {
		t.Fatal(err)
	}
	expect("com.test hang", "exit")
	// A round trip, so that anything sent after the exit has arrived.
	if _, err := c.ListApps(ctx); err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("event %q after the app exited", <-events)
	}
}

func TestDumpHeapKeepsAnEarlierFileWhenTheTransferBreaks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "JAVA PROFILE")
	}))
	defer srv.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "heap.hprof")
	if err := os.WriteFile(path, []byte("earlier"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := DumpHeap(context.Background(), srv.URL, "t", path, nil); err == nil {
		t.Fatal("a cut-off heap dump was saved without an error")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "earlier" || len(entries) != 1 {
		t.Fatalf("file = %q among %d entries", got, len(entries))
	}
}

func TestStopDropsEventsThatWaitForACallback(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	calls := make(chan int, 2)
	callbacks := &appCallbacks{}
	callbacks.deliver(slog.Default(), func(AppMonitorCallbacks) { close(entered); <-release; calls <- 1 })
	callbacks.deliver(slog.Default(), func(AppMonitorCallbacks) { calls <- 2 })
	<-entered
	callbacks.stop()
	close(release)
	<-calls
	callbacks.deliver(slog.Default(), func(AppMonitorCallbacks) { calls <- 3 })
	select {
	case call := <-calls:
		t.Fatalf("event %d was delivered after stop", call)
	case <-time.After(50 * time.Millisecond):
	}
}
