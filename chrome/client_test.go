package chrome_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/chrome"
	"github.com/limrun-inc/go-sdk/option"
	"github.com/limrun-inc/go-sdk/session"
	"github.com/limrun-inc/go-sdk/tunnel"
)

type recorded struct {
	Path, Auth string
}

// browser is what the fake instance's DevTools relay answers: the tabs
// Target.getTargets lists and the error text Page.navigate reports.
type browser struct {
	targets       []map[string]any
	navigateError string
	// stall makes Page.navigate never answer, as a site that never responds.
	stall bool
	// refuse makes the relay refuse every token, as for one without control.
	refuse bool
}

// instance stands in for a Chrome instance: the signaling WebSocket for screen
// commands, the DevTools relay at /cdp, and finished recordings at /files.
// signals returns each signaling request without its client-chosen id, and
// devtools each DevTools command without its id.
func instance(t *testing.T, b browser) (srv *httptest.Server, requests func() []recorded, signals, devtools func() []string) {
	t.Helper()
	var mu sync.Mutex
	var reqs []recorded
	var sigs, cdps []string
	blocked := []byte(`{"domains":[]}`)
	upgrader := websocket.Upgrader{}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/signaling":
			if r.URL.Query().Get("token") != "control" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			ws, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			for {
				var msg map[string]any
				if err := ws.ReadJSON(&msg); err != nil {
					return
				}
				id := msg["id"]
				delete(msg, "id")
				raw, _ := json.Marshal(msg)
				mu.Lock()
				sigs = append(sigs, string(raw))
				mu.Unlock()
				out := reply(msg)
				out["id"] = id
				if err := ws.WriteJSON(out); err != nil {
					return
				}
			}
		case "/cdp":
			// The relay takes the token only as a Bearer header.
			if r.Header.Get("Authorization") != "Bearer control" || r.URL.RawQuery != "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if b.refuse {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			ws, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			for {
				var msg map[string]any
				if err := ws.ReadJSON(&msg); err != nil {
					return
				}
				id := msg["id"]
				delete(msg, "id")
				raw, _ := json.Marshal(msg)
				mu.Lock()
				cdps = append(cdps, string(raw))
				mu.Unlock()
				// The browser sends events between replies, and replies to
				// other clients' ids never reach this one, so an event comes
				// first to check the client skips it.
				_ = ws.WriteJSON(map[string]any{"method": "Target.targetInfoChanged", "params": map[string]any{}})
				out := map[string]any{"id": id}
				switch msg["method"] {
				case "Target.getTargets":
					out["result"] = map[string]any{"targetInfos": b.targets}
				case "Target.createTarget":
					out["result"] = map[string]any{"targetId": "N1"}
				case "Target.attachToTarget":
					out["result"] = map[string]any{"sessionId": "S-" + msg["params"].(map[string]any)["targetId"].(string)}
				case "Page.navigate":
					if msg["params"].(map[string]any)["url"] == "not a url" {
						out["error"] = map[string]any{"code": -32000, "message": "Cannot navigate to invalid URL"}
						break
					}
					if b.stall {
						continue
					}
					result := map[string]any{"frameId": "F1", "loaderId": "L1"}
					if b.navigateError != "" {
						result["errorText"] = b.navigateError
					}
					out["result"] = result
				default:
					out["result"] = map[string]any{}
				}
				if err := ws.WriteJSON(out); err != nil {
					return
				}
			}
		case "/session/applogs/events":
			if r.Header.Get("Authorization") != "Bearer control" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("id: 1\ndata: {\"ts\":1,\"line\":\"low disk\",\"level\":\"warning\",\"source\":\"console\",\"url\":\"https://example.com/app.js\"}\n\nevent: replayed\ndata: {}\n\n"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/session/network/events":
			// EventSource sends no headers, so the stream takes the token in its query.
			if r.URL.Query().Get("token") != "control" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			frame, _ := json.Marshal(map[string]any{"sequence": 1, "type": "complete", "requestId": "1", "data": browserEntry})
			_, _ = w.Write([]byte("id: 1\ndata: " + string(frame) + "\n\n"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/blocked-domains":
			mu.Lock()
			defer mu.Unlock()
			if r.Method == http.MethodPut {
				blocked, _ = io.ReadAll(r.Body)
			}
			if bytes.Contains(blocked, []byte("https://")) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"message":"blocked domains take names, not URLs"}`))
				return
			}
			_, _ = w.Write(blocked)
		case "/files":
			mu.Lock()
			reqs = append(reqs, recorded{r.URL.RequestURI(), r.Header.Get("Authorization")})
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("mp4"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	requests = func() []recorded { mu.Lock(); defer mu.Unlock(); return append([]recorded(nil), reqs...) }
	signals = func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), sigs...) }
	devtools = func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), cdps...) }
	return srv, requests, signals, devtools
}

// reply is what a Chrome instance answers a signaling request with.
func reply(msg map[string]any) map[string]any {
	kind, _ := msg["type"].(string)
	result := map[string]any{"type": kind + "Result"}
	switch kind {
	case "screenshot":
		result["base64"] = base64.StdEncoding.EncodeToString([]byte{0xff, 0xd8, 0xff})
		result["width"], result["height"] = 1280, 800
	case "tap":
		if msg["x"] == float64(5000) {
			result["error"] = "(5000, 1) is outside the 1280x800 screen"
		}
	case "startVideoRecordingSession", "stopVideoRecordingSession":
		result["recordingId"] = "rec-1"
	case "startAppLogCapture":
		result["captureId"] = "applog-1"
	case "startNetworkCapture":
		result["captureId"] = "network-1"
	}
	return result
}

func connect(t *testing.T, apiURL string) *chrome.Client {
	t.Helper()
	c, err := chrome.NewClient(apiURL, "control")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestClientSendsEachCommand(t *testing.T) {
	srv, _, signals, _ := instance(t, browser{})
	ctx := context.Background()
	c := connect(t, srv.URL+"/")
	jpeg, err := c.Screenshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(jpeg, []byte{0xff, 0xd8, 0xff}) {
		t.Errorf("screenshot = %x", jpeg)
	}
	duration := 100
	for _, err := range []error{
		c.Tap(ctx, chrome.Point{X: 10, Y: 20}, &chrome.TapOptions{Button: chrome.ButtonRight}),
		c.Tap(ctx, chrome.Point{X: 7, Y: 8}, nil),
		c.TypeText(ctx, "hi"),
		c.PressKey(ctx, "l", chrome.ModifierMeta),
		c.PressKey(ctx, "tab", chrome.ModifierControl, chrome.ModifierShift),
		c.PressKey(ctx, "enter"),
		c.Scroll(ctx, chrome.ScrollOptions{DY: 300, At: &chrome.Point{X: 5, Y: 6}}),
		c.Scroll(ctx, chrome.ScrollOptions{DX: -4}),
		c.Drag(ctx, chrome.Point{X: 1, Y: 2}, chrome.Point{X: 3, Y: 4}, &chrome.DragOptions{DurationMs: &duration}),
		c.Drag(ctx, chrome.Point{X: 1, Y: 2}, chrome.Point{X: 3, Y: 4}, nil),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		`{"type":"screenshot"}`,
		`{"button":"right","type":"tap","x":10,"y":20}`,
		`{"type":"tap","x":7,"y":8}`,
		`{"text":"hi","type":"typeText"}`,
		`{"key":"l","modifiers":["meta"],"type":"pressKey"}`,
		`{"key":"tab","modifiers":["control","shift"],"type":"pressKey"}`,
		`{"key":"enter","type":"pressKey"}`,
		`{"coordinate":[5,6],"dx":0,"dy":300,"type":"scroll"}`,
		`{"dx":-4,"dy":0,"type":"scroll"}`,
		`{"durationMs":100,"fromX":1,"fromY":2,"toX":3,"toY":4,"type":"drag"}`,
		`{"fromX":1,"fromY":2,"toX":3,"toY":4,"type":"drag"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, want) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestChangesTheBlockedDomains(t *testing.T) {
	srv, _, _, _ := instance(t, browser{})
	ctx := context.Background()
	c := connect(t, srv.URL)
	for _, want := range [][]string{{"facebook.com", "*.facebook.com"}, {}} {
		set, err := c.SetBlockedDomains(ctx, want)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := c.GetBlockedDomains(ctx); err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(set, want) {
			t.Errorf("set %q, then read %q, %v; want %q", set, got, err, want)
		}
	}
	// No names unblocks everything; a null list would be refused.
	if set, err := c.SetBlockedDomains(ctx, nil); err != nil || set == nil || len(set) != 0 {
		t.Errorf("set nil = %q, %v; want an empty list", set, err)
	}
	if _, err := c.SetBlockedDomains(ctx, []string{"https://x.com"}); err == nil || !strings.Contains(err.Error(), "blocked domains take names, not URLs") {
		t.Errorf("a refused list = %v, want the instance's reason", err)
	}
}

func TestCommandErrorsCarryTheInstancesMessage(t *testing.T) {
	srv, _, _, _ := instance(t, browser{})
	err := connect(t, srv.URL).Tap(context.Background(), chrome.Point{X: 5000, Y: 1}, nil)
	var rejected *chrome.CommandError
	if !errors.As(err, &rejected) || rejected.Message != "(5000, 1) is outside the 1280x800 screen" {
		t.Errorf("err = %#v", err)
	}
}

func TestNewClientFailsWithoutTheSignalingSocket(t *testing.T) {
	srv, _, _, _ := instance(t, browser{})
	if _, err := chrome.NewClient(srv.URL, "wrong"); err == nil {
		t.Error("a refused signaling socket must fail NewClient")
	}
}

func TestCreateClientNeedsToken(t *testing.T) {
	srv, _, _, _ := instance(t, browser{})
	svc := limrun.NewChromeInstanceService()
	if _, err := svc.CreateClient(limrun.ChromeInstance{Status: limrun.ChromeInstanceStatus{APIURL: srv.URL}}); err == nil {
		t.Error("an instance without a token must fail")
	}
	c, err := svc.CreateClient(limrun.ChromeInstance{Status: limrun.ChromeInstanceStatus{APIURL: srv.URL, Token: "control"}})
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
}

func TestOpenURLNavigatesTheFirstTab(t *testing.T) {
	srv, _, signals, devtools := instance(t, browser{targets: []map[string]any{
		{"targetId": "W1", "type": "service_worker", "url": "https://example.com/sw.js"},
		{"targetId": "P1", "type": "page", "subtype": "prerender", "url": "https://example.com/next"},
		{"targetId": "T1", "type": "page", "url": "about:blank"},
		{"targetId": "T2", "type": "page", "url": "https://example.org/"},
	}})
	c := connect(t, srv.URL)
	if err := c.OpenURL(context.Background(), "https://example.com/", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`{"method":"Target.getTargets"}`,
		`{"method":"Target.attachToTarget","params":{"flatten":true,"targetId":"T1"}}`,
		`{"method":"Page.navigate","params":{"url":"https://example.com/"},"sessionId":"S-T1"}`,
		`{"method":"Target.activateTarget","params":{"targetId":"T1"}}`,
	}
	if got := devtools(); !reflect.DeepEqual(got, want) {
		t.Errorf("devtools =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := signals(); len(got) != 0 {
		t.Errorf("signals = %v, want none", got)
	}
}

func TestOpenURLOpensATabWhenTheBrowserHasNone(t *testing.T) {
	srv, _, _, devtools := instance(t, browser{targets: []map[string]any{{"targetId": "W1", "type": "service_worker"}}})
	if err := connect(t, srv.URL).OpenURL(context.Background(), "https://example.com/", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`{"method":"Target.getTargets"}`,
		`{"method":"Target.createTarget","params":{"url":"about:blank"}}`,
		`{"method":"Target.attachToTarget","params":{"flatten":true,"targetId":"N1"}}`,
		`{"method":"Page.navigate","params":{"url":"https://example.com/"},"sessionId":"S-N1"}`,
		`{"method":"Target.activateTarget","params":{"targetId":"N1"}}`,
	}
	if got := devtools(); !reflect.DeepEqual(got, want) {
		t.Errorf("devtools =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestOpenURLReportsWhyTheBrowserCouldNotOpenIt(t *testing.T) {
	tab := []map[string]any{{"targetId": "T1", "type": "page"}}
	for _, tc := range []struct {
		name    string
		browser browser
		url     string
		want    string
	}{
		{"failed navigation", browser{targets: tab, navigateError: "net::ERR_NAME_NOT_RESOLVED"}, "https://nowhere.invalid/", "net::ERR_NAME_NOT_RESOLVED"},
		{"refused command", browser{targets: tab}, "not a url", "Cannot navigate to invalid URL"},
		{"failed navigation in a new tab", browser{navigateError: "net::ERR_NAME_NOT_RESOLVED"}, "https://nowhere.invalid/", "net::ERR_NAME_NOT_RESOLVED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, _, _, devtools := instance(t, tc.browser)
			err := connect(t, srv.URL).OpenURL(context.Background(), tc.url, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one naming %q", err, tc.want)
			}
			// A tab that did not take the URL stays where it is.
			for _, sent := range devtools() {
				if strings.Contains(sent, "Target.activateTarget") {
					t.Errorf("a failed navigation brought its tab to the front: %s", sent)
				}
			}
		})
	}
}

func TestOpenURLRefusesAnEmptyURLBeforeConnecting(t *testing.T) {
	srv, _, _, devtools := instance(t, browser{})
	if err := connect(t, srv.URL).OpenURL(context.Background(), "", nil); err == nil {
		t.Error("an empty URL must fail")
	}
	if got := devtools(); len(got) != 0 {
		t.Errorf("devtools = %v, want none", got)
	}
}

func TestOpenURLStopsAtItsTimeout(t *testing.T) {
	srv, _, _, _ := instance(t, browser{targets: []map[string]any{{"targetId": "T1", "type": "page"}}, stall: true})
	err := connect(t, srv.URL).OpenURL(context.Background(), "https://example.com/", &chrome.OpenURLOptions{Timeout: 200 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the timeout", err)
	}
}

func TestOpenURLStopsWithItsContext(t *testing.T) {
	srv, _, _, _ := instance(t, browser{targets: []map[string]any{{"targetId": "T1", "type": "page"}}, stall: true})
	c := connect(t, srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := c.OpenURL(ctx, "https://example.com/", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the context's deadline", err)
	}
}

func TestOpenURLReportsARefusedRelay(t *testing.T) {
	srv, _, _, _ := instance(t, browser{refuse: true})
	err := connect(t, srv.URL).OpenURL(context.Background(), "https://example.com/", nil)
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("err = %v, want the relay's 403", err)
	}
}

func TestRecordingStopsIntoALocalFile(t *testing.T) {
	ctx := context.Background()
	srv, requests, signals, _ := instance(t, browser{})
	c := connect(t, srv.URL)
	quality := 8
	id, err := c.StartRecording(ctx, &chrome.RecordingOptions{Quality: &quality})
	if err != nil || id != "rec-1" {
		t.Fatalf("StartRecording = %q, %v", id, err)
	}
	local := filepath.Join(t.TempDir(), "run.mp4")
	got, err := c.StopRecording(ctx, "", &chrome.SaveRecordingTo{LocalPath: local, PresignedURL: "https://bucket.example/put"})
	if err != nil || got != srv.URL+"/files?name=recording_rec-1.mp4" {
		t.Fatalf("StopRecording = %q, %v", got, err)
	}
	if b, err := os.ReadFile(local); err != nil || string(b) != "mp4" {
		t.Errorf("the local file holds %q, %v", b, err)
	}
	ttl := int64(600)
	if _, err := c.StartRecording(ctx, &chrome.RecordingOptions{RecordingID: "kept", Persist: &chrome.PersistOption{TTLSeconds: &ttl}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StopRecording(ctx, "Not Valid", nil); err == nil {
		t.Error("StopRecording took an ID the instance refuses")
	}
	want := []string{
		`{"quality":8,"type":"startVideoRecordingSession"}`,
		`{"type":"stopVideoRecordingSession","upload":{"presignedUrl":"https://bucket.example/put"}}`,
		`{"persist":true,"recordingId":"kept","ttlSeconds":600,"type":"startVideoRecordingSession"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, want) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if reqs := requests(); len(reqs) != 1 || reqs[0].Path != "/files?name=recording_rec-1.mp4" || reqs[0].Auth != "Bearer control" {
		t.Errorf("requests = %+v", reqs)
	}
}

// browserEntry is a HAR entry of the browser's own network capture, which names no tunnel.
var browserEntry = map[string]any{
	"startedDateTime": "2026-12-18T00:00:00.000Z",
	"time":            12,
	"request": map[string]any{
		"method": "GET", "url": "https://example.com/", "httpVersion": "HTTP/2.0",
		"headers": []any{}, "queryString": []any{}, "cookies": []any{}, "headersSize": -1, "bodySize": 0,
	},
	"response": map[string]any{
		"status": 200, "statusText": "OK", "httpVersion": "HTTP/2.0", "headers": []any{}, "cookies": []any{},
		"content": map[string]any{"size": -1, "mimeType": "text/html"}, "redirectURL": "", "headersSize": -1, "bodySize": -1,
	},
	"cache":   map[string]any{},
	"timings": map[string]any{"blocked": -1, "dns": -1, "connect": -1, "ssl": -1, "send": 0, "wait": 10, "receive": 2},
	"_limrun": map[string]any{},
}

func TestCapturesTheConsoleAndNetwork(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv, _, signals, _ := instance(t, browser{})
	c := connect(t, srv.URL)

	ttl := int64(600)
	if id, err := c.StartAppLogCapture(ctx, &chrome.PersistOption{TTLSeconds: &ttl}); err != nil || id != "applog-1" {
		t.Fatalf("StartAppLogCapture = %q, %v", id, err)
	}
	lines := c.StreamAppLogCapture(ctx)
	select {
	case line := <-lines.Entries():
		want := session.LogLine{TS: 1, Line: "low disk", Level: "warning", Source: "console", URL: "https://example.com/app.js"}
		if line != want {
			t.Errorf("line = %+v, want %+v", line, want)
		}
	case err := <-lines.Err():
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("no console line arrived")
	}
	lines.Stop()
	if err := c.StopAppLogCapture(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := c.StartNetworkCapture(ctx, &chrome.NetworkCaptureOptions{BodyLimit: -1}); err == nil {
		t.Error("StartNetworkCapture took a negative body limit")
	}
	if id, err := c.StartNetworkCapture(ctx, &chrome.NetworkCaptureOptions{Persist: &chrome.PersistOption{}, BodyLimit: 1024}); err != nil || id != "network-1" {
		t.Fatalf("StartNetworkCapture = %q, %v", id, err)
	}
	entries := make(chan tunnel.HAREntry, 1)
	failures := make(chan error, 1)
	stream, err := c.StreamNetworkCapture(ctx, tunnel.InspectionStreamOptions{
		OnEvent: func(e tunnel.InspectionEvent) {
			if e.Type == "complete" {
				entries <- e.Complete
			}
		},
		OnError: func(err error) {
			select {
			case failures <- err:
			default:
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case entry := <-entries:
		if entry["request"].(map[string]any)["url"] != "https://example.com/" {
			t.Errorf("entry = %v", entry)
		}
	case err := <-failures:
		t.Fatalf("the browser's HAR entry was refused: %v", err)
	case <-ctx.Done():
		t.Fatal("no HAR entry arrived")
	}
	stream.Close()
	if err := c.StopNetworkCapture(ctx); err != nil {
		t.Fatal(err)
	}

	want := []string{
		`{"persist":true,"ttlSeconds":600,"type":"startAppLogCapture"}`,
		`{"type":"stopAppLogCapture"}`,
		`{"bodyLimit":1024,"persist":true,"type":"startNetworkCapture"}`,
		`{"type":"stopNetworkCapture"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, want) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestListsTheInstancesConsoleAndNetworkCaptures(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	client := limrun.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("key"))
	if _, err := client.ChromeInstances.ListAppLogs(context.Background(), "chrome_eu_01h"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ChromeInstances.ListNetworkLogs(context.Background(), "chrome_eu_01h"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/v1/chrome_instances/chrome_eu_01h/session_artifacts?kind=appLog",
		"/v1/chrome_instances/chrome_eu_01h/session_artifacts?kind=networkLog",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}

func TestListRecordingsReadsTheInstancesSessionArtifacts(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	client := limrun.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("key"))
	if _, err := client.ChromeInstances.ListRecordings(context.Background(), "chrome_eu_01h"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/v1/chrome_instances/chrome_eu_01h/session_artifacts?kind=recording"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}
