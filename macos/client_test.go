package macos_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/build"
	"github.com/limrun-inc/go-sdk/macos"
	"github.com/limrun-inc/go-sdk/option"
	"github.com/limrun-inc/go-sdk/session"
)

type recorded struct {
	Method, Path, Auth string
	Body               any
}

// guest stands in for limacvm: HTTP for the routes that stay HTTP, and the
// signaling WebSocket for commands. signals returns each signaling request,
// without its client-chosen id.
func guest(t *testing.T) (srv *httptest.Server, requests func() []recorded, signals func() []string) {
	t.Helper()
	var mu sync.Mutex
	var reqs []recorded
	var sigs []string
	upgrader := websocket.Upgrader{}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/signaling" {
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
				for _, out := range replies(msg) {
					out["id"] = id
					if err := ws.WriteJSON(out); err != nil {
						return
					}
				}
			}
		}
		raw, _ := io.ReadAll(r.Body)
		var body any
		if len(raw) > 0 && json.Unmarshal(raw, &body) != nil {
			body = string(raw)
		}
		mu.Lock()
		reqs = append(reqs, recorded{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), body})
		mu.Unlock()
		switch {
		case r.URL.Path == "/exec":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"execId":"run-1"}`))
		case r.URL.Path == "/exec/run-1/events":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("id: 0\nevent: command\ndata: sw_vers\n\n" +
				"id: 1\nevent: stdout\ndata: 27.2.1\n\n" +
				"id: 2\nevent: exitCode\ndata: 3\n\n"))
		case r.URL.Path == "/app-logs/stream" && r.URL.Query().Get("bundleId") == "com.missing":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"no app com.missing is installed"}`))
		case r.URL.Path == "/app-logs/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: a\n\n: keepalive\n\ndata: b1\ndata: b2\n\n"))
		case r.URL.Path == "/files":
			_, _ = w.Write([]byte("mp4"))
		case r.URL.Path == "/egress-headers" && r.Method == http.MethodPut:
			// As limacvm answers: the set it applied, or a refusal in Vapor's error shape.
			set, _ := body.(map[string]any)
			w.Header().Set("Content-Type", "application/json")
			if headers, _ := set["headers"].(map[string]any); headers["Authorization"] != nil {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":true,"reason":"Authorization is both a value and a secret"}`))
				return
			}
			applied := map[string]any{"domains": set["domains"], "headers": map[string]any{}, "headersFromSecret": map[string]any{}}
			for _, key := range []string{"headers", "headersFromSecret"} {
				if set[key] != nil {
					applied[key] = set[key]
				}
			}
			_ = json.NewEncoder(w).Encode(applied)
		case r.URL.Path == "/trusted-cas":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sha256":"abc"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	requests = func() []recorded { mu.Lock(); defer mu.Unlock(); return append([]recorded(nil), reqs...) }
	signals = func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), sigs...) }
	return srv, requests, signals
}

// replies are what limacvm answers a signaling request with, in order.
func replies(msg map[string]any) []map[string]any {
	kind, _ := msg["type"].(string)
	result := map[string]any{"type": kind + "Result"}
	switch kind {
	case "screenshot":
		result["base64"] = base64.StdEncoding.EncodeToString([]byte{0xff, 0xd8, 0xff})
		result["width"], result["height"] = 3, 1
	case "typeText":
		if msg["text"] == "fail" {
			result["error"] = "no session"
		}
	case "enableSsh":
		result["user"], result["port"] = "limrun", 22
	case "restoreSnapshot":
		if msg["key"] == "broken" {
			return []map[string]any{
				{"type": "restoreSnapshotProgress", "progress": map[string]any{"phase": "failed", "reason": "download_failed"}},
				{"type": "restoreSnapshotResult", "error": "download failed"},
			}
		}
		if msg["key"] == nil {
			// A request that restores nothing reports the save.
			return []map[string]any{
				{"type": "restoreSnapshotProgress", "progress": map[string]any{"phase": "idle"}},
				{"type": "restoreSnapshotResult", "progress": map[string]any{"phase": "idle"}},
			}
		}
		return []map[string]any{
			{"type": "restoreSnapshotProgress", "progress": map[string]any{"phase": "resolving"}},
			{"type": "restoreSnapshotProgress", "progress": map[string]any{"phase": "downloading", "totalBytes": 10, "doneBytes": 4}},
			{"type": "restoreSnapshotResult", "progress": map[string]any{"phase": "restored", "key": "my-mac", "matchKind": "exact_hit"}},
		}
	case "startVideoRecordingSession":
		result["recordingId"], result["captureId"] = "rec-1", "rec-123"
	case "stopVideoRecordingSession":
		result["recordingId"] = "rec-1"
	case "launchApp":
		result["bundleId"], result["pid"], result["launched"] = "com.example.app", 42, true
	case "acceptAuthDialog":
		result["app"], result["message"] = "SecurityAgent", "Allow administrator access for a script started by bash?"
	case "setPermissions":
		var out []any
		for _, p := range msg["permissions"].([]any) {
			p := p.(map[string]any)
			if p["app"] == "Missing" {
				result["error"] = "no app named Missing"
				return []map[string]any{result}
			}
			out = append(out, map[string]any{"permission": p["permission"], "app": p["app"], "client": "com.example.App", "allowed": p["allowed"]})
		}
		result["permissions"] = out
	case "elementTree":
		result["json"] = elementTreeJSON
		if msg["waitForIdleTimeoutMs"] != nil {
			result["idle"] = true
		}
	case "focusedElement":
		result["json"] = nil
		if !noFocus.Load() {
			result["json"] = `{"type":"TextField","role":"AXTextField","role_description":"text field","AXValue":"hi","enabled":true,"focused":true,"pid":7,"actions":[],"frame":{"x":1,"y":2,"width":3,"height":4},"AXFrame":"{{1, 2}, {3, 4}}"}`
		}
	case "tapElement":
		if sel := msg["selector"].(map[string]any); sel["label"] == "Twice" {
			result["error"], result["code"] = "2 elements match AXLabel=\"Twice\"", "ambiguous_selector"
			break
		}
		result["elementLabel"], result["elementType"], result["method"] = "Save", "Button", "click"
		if msg["activate"] != nil {
			result["method"] = msg["activate"]
		}
	case "incrementElement", "decrementElement":
		result["elementLabel"] = "Volume"
	case "setElementValue":
		if msg["selector"] == nil {
			result["error"], result["code"] = "nothing has keyboard focus", "no_focused_element"
			break
		}
		result["elementLabel"] = "Name"
	case "axPerform":
		return []map[string]any{axPerformReply(msg)}
	case "appLogTail":
		result["bundleId"], result["logs"] = msg["bundleId"], "one\ntwo"
	case "appInstallation":
		if msg["url"] == "https://storage.example/ios.tar.gz" {
			result["error"] = "the asset holds no macOS app"
			break
		}
		result["url"], result["assetName"], result["bundleId"] = msg["url"], msg["assetName"], "com.example.hello"
	}
	return []map[string]any{result}
}

func connect(t *testing.T, apiURL string, opts ...build.Option) *macos.Client {
	t.Helper()
	mac, err := macos.NewClient(apiURL, "control", opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mac.Close() })
	return mac
}

func TestClientSendsEachRequest(t *testing.T) {
	srv, requests, signals := guest(t)
	ctx := context.Background()
	var stdout, command bytes.Buffer
	mac := connect(t, srv.URL+"/", build.WithExecutionOptions(build.ExecOptions{Stdout: &stdout, Command: &command}))
	if mac.ConnectionState() != "connected" {
		t.Errorf("state = %s", mac.ConnectionState())
	}

	timeout := float64(30)
	proc, err := mac.Run(ctx, "sw_vers", &macos.RunOptions{Cwd: "Desktop", Env: []string{"A=b"}, TimeoutSeconds: &timeout})
	if err != nil {
		t.Fatal(err)
	}
	result, err := proc.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 3 || result.Status != "FAILED" {
		t.Errorf("result = %+v, want exit code 3", result)
	}
	if stdout.String() != "27.2.1" || command.String() != "sw_vers" {
		t.Errorf("stdout = %q, command = %q", stdout.String(), command.String())
	}

	access, err := mac.EnableSSH(ctx, "ssh-ed25519 AAAA test")
	if err != nil {
		t.Fatal(err)
	}
	if *access != (macos.SSHAccess{User: "limrun", Port: 22}) {
		t.Errorf("access = %+v", access)
	}
	jpeg, err := mac.Screenshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(jpeg, []byte{0xff, 0xd8, 0xff}) {
		t.Errorf("screenshot = %x", jpeg)
	}
	var progress []macos.SnapshotProgress
	restored, err := mac.RestoreSnapshot(ctx, macos.RestoreSnapshotOptions{
		Key:         "my-mac",
		RestoreKeys: []string{"my-mac", "base-"},
		OnProgress:  func(p macos.SnapshotProgress) { progress = append(progress, p) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if *restored != (macos.SnapshotProgress{Phase: "restored", Key: "my-mac", MatchKind: "exact_hit"}) {
		t.Errorf("restored = %+v", restored)
	}
	wantProgress := []macos.SnapshotProgress{
		{Phase: "resolving"},
		{Phase: "downloading", TotalBytes: 10, DoneBytes: 4},
		{Phase: "restored", Key: "my-mac", MatchKind: "exact_hit"},
	}
	if !reflect.DeepEqual(progress, wantProgress) {
		t.Errorf("progress = %+v, want %+v", progress, wantProgress)
	}
	// Empty fields stay out of the request, and a request that restores nothing reports the save.
	if save, err := mac.RestoreSnapshot(ctx, macos.RestoreSnapshotOptions{}); err != nil || save.Phase != "idle" {
		t.Fatalf("RestoreSnapshot = %+v, %v", save, err)
	}
	// This instance predates POST /snapshot, so it would ignore an encryption key: nothing is sent.
	if got, err := mac.RestoreSnapshot(ctx, macos.RestoreSnapshotOptions{Key: "my-mac", EncryptionKey: "a2V5"}); !errors.Is(err, macos.ErrSnapshotEncryptionUnsupported) || got != nil {
		t.Fatalf("RestoreSnapshot with a key on an older instance = %+v, %v", got, err)
	}
	duration := 100
	for _, err := range []error{
		mac.Tap(ctx, macos.Point{X: 10, Y: 20}, &macos.TapOptions{Button: macos.ButtonRight}),
		mac.Tap(ctx, macos.Point{X: 7, Y: 8}, nil),
		mac.TypeText(ctx, "hi"),
		mac.PressKey(ctx, "q", macos.ModifierCommand),
		mac.PressKey(ctx, "enter"),
		mac.Scroll(ctx, macos.ScrollOptions{DY: 300, At: &macos.Point{X: 5, Y: 6}}),
		mac.Scroll(ctx, macos.ScrollOptions{DX: -4}),
		mac.Drag(ctx, macos.Point{X: 1, Y: 2}, macos.Point{X: 3, Y: 4}, &macos.DragOptions{DurationMs: &duration}),
		mac.Drag(ctx, macos.Point{X: 1, Y: 2}, macos.Point{X: 3, Y: 4}, nil),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	var http []string
	for _, r := range requests() {
		if r.Auth != "Bearer control" {
			t.Errorf("%s %s: Authorization = %q", r.Method, r.Path, r.Auth)
		}
		http = append(http, r.Method+" "+r.Path)
	}
	// This instance predates POST /snapshot, so the restores without a key fall back to signaling.
	if want := []string{"POST /exec", "GET /exec/run-1/events?follow=true", "POST /snapshot", "POST /snapshot", "POST /snapshot"}; !reflect.DeepEqual(http, want) {
		t.Errorf("HTTP requests = %v, want %v", http, want)
	}
	want := []string{
		`{"publicKey":"ssh-ed25519 AAAA test","type":"enableSsh"}`,
		`{"type":"screenshot"}`,
		`{"key":"my-mac","restoreKeys":["my-mac","base-"],"type":"restoreSnapshot"}`,
		`{"type":"restoreSnapshot"}`,
		`{"button":"right","type":"tap","x":10,"y":20}`,
		`{"type":"tap","x":7,"y":8}`,
		`{"text":"hi","type":"typeText"}`,
		`{"key":"q","modifiers":["command"],"type":"pressKey"}`,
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

func TestRunDefaultsCwdToHome(t *testing.T) {
	srv, requests, _ := guest(t)
	proc, err := connect(t, srv.URL).Run(context.Background(), "true", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := proc.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	body := requests()[0].Body.(map[string]any)
	if body["cwd"] != "." {
		t.Errorf("cwd = %v, want .", body["cwd"])
	}
}

func TestErrorsCarryTheInstanceMessage(t *testing.T) {
	srv, _, _ := guest(t)
	err := connect(t, srv.URL).TypeText(context.Background(), "fail")
	if err == nil || err.Error() != "no session" {
		t.Errorf("err = %v, want no session", err)
	}
}

func TestSetPermissions(t *testing.T) {
	ctx := context.Background()
	srv, _, signals := guest(t)
	mac := connect(t, srv.URL)
	got, err := mac.SetPermissions(ctx, []macos.PermissionChange{
		{Permission: macos.PermissionAccessibility, App: "com.example.App", Allowed: true},
		{Permission: macos.PermissionScreenRecording, App: "Example", Allowed: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []macos.PermissionResult{
		{Permission: macos.PermissionAccessibility, App: "com.example.App", Client: "com.example.App", Allowed: true},
		{Permission: macos.PermissionScreenRecording, App: "Example", Client: "com.example.App", Allowed: false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SetPermissions = %+v, want %+v", got, want)
	}
	_, err = mac.SetPermissions(ctx, []macos.PermissionChange{{Permission: macos.PermissionFullDiskAccess, App: "Missing", Allowed: true}})
	if err == nil || err.Error() != "no app named Missing" {
		t.Errorf("err = %v, want no app named Missing", err)
	}
	wantSignals := []string{
		`{"permissions":[{"allowed":true,"app":"com.example.App","permission":"accessibility"},{"allowed":false,"app":"Example","permission":"screenRecording"}],"type":"setPermissions"}`,
		`{"permissions":[{"allowed":true,"app":"Missing","permission":"fullDiskAccess"}],"type":"setPermissions"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, wantSignals) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantSignals, "\n"))
	}
}

func TestNewClientFailsWithoutTheSignalingSocket(t *testing.T) {
	srv, _, _ := guest(t)
	if _, err := macos.NewClient(srv.URL, "wrong"); err == nil {
		t.Error("a refused signaling socket must fail NewClient")
	}
}

func TestRestoreSnapshotReturnsAFailedRestore(t *testing.T) {
	srv, _, _ := guest(t)
	last, err := connect(t, srv.URL).RestoreSnapshot(context.Background(), macos.RestoreSnapshotOptions{Key: "broken"})
	if err != nil || last.Phase != "failed" || last.Reason != "download_failed" {
		t.Fatalf("RestoreSnapshot = %+v, %v", last, err)
	}
}

func TestRestoreSnapshotFollowsTheStatusStream(t *testing.T) {
	var mu sync.Mutex
	var reqs []recorded
	var signaled []string
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/signaling" {
			ws, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer ws.Close()
			for {
				_, raw, err := ws.ReadMessage()
				if err != nil {
					return
				}
				mu.Lock()
				signaled = append(signaled, string(raw))
				mu.Unlock()
			}
		}
		raw, _ := io.ReadAll(r.Body)
		var body any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		reqs = append(reqs, recorded{r.Method, r.URL.Path + " " + r.Header.Get("Accept"), r.Header.Get("Authorization"), body})
		mu.Unlock()
		save := `"save":{"phase":"idle"}`
		if r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"restore":{"phase":"resolving"},` + save + `}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(": keepalive\n\n" +
			`id: 1` + "\nevent: snapshot\ndata: " + `{"restore":{"phase":"downloading","key":"my-mac","doneBytes":2},` + save + "}\n\n" +
			`id: 2` + "\nevent: snapshot\ndata: " + `{"restore":{"phase":"downloading","key":"my-mac","bytes":10,"doneBytes":4},` + save + "}\n\n" +
			`id: 3` + "\nevent: snapshot\ndata: " + `{"restore":{"phase":"restored","key":"my-mac","matchKind":"exact_hit","bytes":10,"doneBytes":10},` + save + "}\n\n"))
		w.(http.Flusher).Flush()
		// The instance keeps the stream open; the client closes it once the restore ended.
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)

	encryptionKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	var progress []macos.SnapshotProgress
	restored, err := connect(t, srv.URL).RestoreSnapshot(context.Background(), macos.RestoreSnapshotOptions{
		Key:           "my-mac",
		EncryptionKey: encryptionKey,
		ExcludePaths:  []string{"~/**/node_modules"},
		OnProgress:    func(p macos.SnapshotProgress) { progress = append(progress, p) },
	})
	if err != nil {
		t.Fatal(err)
	}
	want := macos.SnapshotProgress{Phase: "restored", Key: "my-mac", MatchKind: "exact_hit", TotalBytes: 10, DoneBytes: 10}
	if *restored != want {
		t.Errorf("restored = %+v, want %+v", restored, want)
	}
	wantProgress := []macos.SnapshotProgress{
		{Phase: "resolving"},
		// A download that has not learned its total yet still reports its progress.
		{Phase: "downloading", Key: "my-mac", DoneBytes: 2},
		{Phase: "downloading", Key: "my-mac", TotalBytes: 10, DoneBytes: 4},
		want,
	}
	if !reflect.DeepEqual(progress, wantProgress) {
		t.Errorf("progress = %+v, want %+v", progress, wantProgress)
	}
	mu.Lock()
	defer mu.Unlock()
	wantReqs := []recorded{
		{"POST", "/snapshot ", "Bearer control", map[string]any{"key": "my-mac", "encryptionKey": encryptionKey, "excludePaths": []any{"~/**/node_modules"}}},
		{"GET", "/snapshot text/event-stream", "Bearer control", nil},
	}
	if !reflect.DeepEqual(reqs, wantReqs) {
		t.Errorf("requests = %+v, want %+v", reqs, wantReqs)
	}
	if len(signaled) != 0 {
		t.Errorf("signaled %v, want nothing", signaled)
	}
}

func TestStreamAppLogFollowsServerSentEvents(t *testing.T) {
	srv, requests, signals := guest(t)
	mac := connect(t, srv.URL)
	stream := mac.StreamAppLog(context.Background(), "com.apple.TextEdit")
	var lines []string
	for line := range stream.Entries() {
		lines = append(lines, line)
	}
	if err := <-stream.Err(); err == nil || err.Error() != "the app log stream ended" {
		t.Errorf("err = %v, want the app log stream ended", err)
	}
	if !reflect.DeepEqual(lines, []string{"a", "b1\nb2"}) {
		t.Errorf("lines = %q", lines)
	}
	refused := mac.StreamAppLog(context.Background(), "com.missing")
	for range refused.Entries() {
	}
	if err := <-refused.Err(); err == nil || !strings.Contains(err.Error(), "404 no app com.missing is installed") {
		t.Errorf("err = %v", err)
	}
	var http []string
	for _, r := range requests() {
		http = append(http, r.Method+" "+r.Path+" "+r.Auth)
	}
	want := []string{
		"GET /app-logs/stream?bundleId=com.apple.TextEdit Bearer control",
		"GET /app-logs/stream?bundleId=com.missing Bearer control",
	}
	if !reflect.DeepEqual(http, want) {
		t.Errorf("HTTP requests = %v", http)
	}
	if got := signals(); len(got) != 0 {
		t.Errorf("signals = %v", got)
	}
}

func TestDerivePortForwardURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://mac.example.test/v1/abc/": "wss://mac.example.test/v1/abc/port-forward?port=22",
		"http://127.0.0.1:8080":            "ws://127.0.0.1:8080/port-forward?port=22",
	} {
		got, err := macos.DerivePortForwardURL(in, 22)
		if err != nil || got != want {
			t.Errorf("DerivePortForwardURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := macos.DerivePortForwardURL("ftp://x", 22); err == nil {
		t.Error("ftp URL must fail")
	}
}

// TestStartPortForwardCarriesBytes runs a multiplexed tunnel against a server
// that echoes each connection's payload back, and checks the handshake asks
// for the remote port with the instance token.
func TestStartPortForwardCarriesBytes(t *testing.T) {
	type handshake struct{ path, port, mode, auth string }
	seen := make(chan handshake, 1)
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/signaling" {
			// The client's signaling socket: accept it and wait.
			if ws, err := upgrader.Upgrade(w, r, nil); err == nil {
				defer ws.Close()
				for {
					if _, _, err := ws.ReadMessage(); err != nil {
						return
					}
				}
			}
			return
		}
		seen <- handshake{r.URL.Path, r.URL.Query().Get("port"), r.URL.Query().Get("mode"), r.Header.Get("Authorization")}
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			kind, data, err := ws.ReadMessage()
			if err != nil {
				return
			}
			// Multiplexed frames are a 4-byte connection id followed by the
			// payload; echo data frames back on the same connection.
			if kind == websocket.BinaryMessage && len(data) > 4 {
				if err := ws.WriteMessage(websocket.BinaryMessage, data); err != nil {
					return
				}
			}
		}
	}))
	defer srv.Close()

	mac := connect(t, srv.URL)
	tun, err := mac.StartPortForward(context.Background(), 0, 22, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tun.Close()
	h := <-seen
	if h != (handshake{"/port-forward", "22", "multiplexed", "Bearer control"}) {
		t.Errorf("handshake = %+v", h)
	}
	if !strings.HasPrefix(tun.Addr(), "127.0.0.1:") {
		t.Errorf("listening on %s, want 127.0.0.1", tun.Addr())
	}
	conn, err := net.Dial("tcp", tun.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "ping" {
		t.Errorf("echo = %q", buf)
	}
}

func TestStartPortForwardRejectsBadRemotePort(t *testing.T) {
	srv, _, _ := guest(t)
	if _, err := connect(t, srv.URL).StartPortForward(context.Background(), 0, 0, nil); err == nil {
		t.Error("remote port 0 must fail")
	}
}

func TestCreateClientNeedsToken(t *testing.T) {
	srv, _, _ := guest(t)
	svc := limrun.NewMacosInstanceService()
	if _, err := svc.CreateClient(limrun.MacosInstance{Status: limrun.MacosInstanceStatus{APIURL: srv.URL}}); err == nil {
		t.Error("an instance without a token must fail")
	}
	mac, err := svc.CreateClientWithCredentials(srv.URL, "control")
	if err != nil || mac == nil {
		t.Fatalf("CreateClientWithCredentials = %v, %v", mac, err)
	}
	_ = mac.Close()
}

func TestRecordingsCapturesAndTrustedCAs(t *testing.T) {
	srv, requests, signals := guest(t)
	ctx := context.Background()
	mac := connect(t, srv.URL)

	quality, ttl := 7, int64(600)
	id, err := mac.StartRecording(ctx, &macos.RecordingOptions{Quality: &quality, Persist: &macos.PersistOption{TTLSeconds: &ttl}})
	if err != nil || id != "rec-1" {
		t.Fatalf("StartRecording = %q, %v", id, err)
	}
	local := t.TempDir() + "/out.mp4"
	downloadURL, err := mac.StopRecording(ctx, "", &macos.SaveRecordingTo{LocalPath: local})
	if err != nil || downloadURL != srv.URL+"/files?name=recording_rec-1.mp4" {
		t.Fatalf("StopRecording = %q, %v", downloadURL, err)
	}
	if _, err := mac.StopRecording(ctx, "rec-1", &macos.SaveRecordingTo{PresignedURL: "https://bucket.example/put"}); err != nil {
		t.Fatal(err)
	}
	if _, err := mac.StopRecording(ctx, "Not Valid", nil); err == nil {
		t.Error("an invalid recording ID was sent")
	}
	launched, err := mac.LaunchApp(ctx, "Example", &macos.LaunchAppOptions{
		Mode: macos.RelaunchIfRunning, Arguments: []string{"-v"}, Env: map[string]string{"A": "b"},
	})
	if err != nil || *launched != (macos.LaunchAppResult{BundleID: "com.example.app", PID: 42, Launched: true}) {
		t.Fatalf("LaunchApp = %+v, %v", launched, err)
	}
	if err := mac.TerminateApp(ctx, "com.example.app"); err != nil {
		t.Fatal(err)
	}
	logs, err := mac.AppLogTail(ctx, "com.apple.TextEdit", 50)
	if err != nil || logs != "one\ntwo" {
		t.Fatalf("AppLogTail = %q, %v", logs, err)
	}
	for _, call := range []func() error{
		func() error { return mac.StartAppLogCapture(ctx, "com.apple.TextEdit", &macos.PersistOption{}) },
		func() error { return mac.StopAppLogCapture(ctx) },
		func() error { return mac.StartEventCapture(ctx, nil) },
		func() error { return mac.StopEventCapture(ctx) },
		func() error { hour := int64(3600); return mac.StartPerformanceCapture(ctx, &hour) },
		func() error { return mac.StopPerformanceCapture(ctx) },
	} {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	trusted, err := mac.AddCACertificate(ctx, "-----BEGIN CERTIFICATE-----")
	if err != nil || trusted.SHA256 != "abc" {
		t.Fatalf("AddCACertificate = %+v, %v", trusted, err)
	}
	dialog, err := mac.AcceptAuthDialog(ctx)
	if err != nil || *dialog != (macos.AuthDialogResult{App: "SecurityAgent", Message: "Allow administrator access for a script started by bash?"}) {
		t.Fatalf("AcceptAuthDialog = %+v, %v", dialog, err)
	}

	var http []string
	for _, r := range requests() {
		http = append(http, r.Method+" "+r.Path)
	}
	if want := []string{"GET /files?name=recording_rec-1.mp4", "POST /trusted-cas"}; !reflect.DeepEqual(http, want) {
		t.Errorf("HTTP requests = %v, want %v", http, want)
	}
	want := []string{
		`{"persist":true,"quality":7,"ttlSeconds":600,"type":"startVideoRecordingSession"}`,
		`{"type":"stopVideoRecordingSession"}`,
		`{"recordingId":"rec-1","type":"stopVideoRecordingSession","upload":{"presignedUrl":"https://bucket.example/put"}}`,
		`{"args":["-v"],"bundleId":"Example","env":{"A":"b"},"mode":"RelaunchIfRunning","type":"launchApp"}`,
		`{"bundleId":"com.example.app","type":"terminateApp"}`,
		`{"bundleId":"com.apple.TextEdit","lines":50,"type":"appLogTail"}`,
		`{"bundleId":"com.apple.TextEdit","persist":true,"type":"startAppLogCapture"}`,
		`{"type":"stopAppLogCapture"}`,
		`{"type":"startEventCapture"}`,
		`{"type":"stopEventCapture"}`,
		`{"ttlSeconds":3600,"type":"startPerformanceCapture"}`,
		`{"type":"stopPerformanceCapture"}`,
		`{"type":"acceptAuthDialog"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, want) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestInstallAppSendsAppInstallation(t *testing.T) {
	ctx := context.Background()
	srv, _, signals := guest(t)
	mac := connect(t, srv.URL)
	installed, err := mac.InstallApp(ctx, "https://storage.example/hello.tar.gz", &macos.InstallAppOptions{
		MD5: "abc", LaunchMode: macos.RelaunchIfRunning,
	})
	if err != nil || *installed != (macos.InstallAppResult{BundleID: "com.example.hello", URL: "https://storage.example/hello.tar.gz"}) {
		t.Fatalf("InstallApp = %+v, %v", installed, err)
	}
	named, err := mac.InstallAppByName(ctx, "preview/pr-1-macos", nil)
	if err != nil || *named != (macos.InstallAppResult{BundleID: "com.example.hello", AssetName: "preview/pr-1-macos"}) {
		t.Fatalf("InstallAppByName = %+v, %v", named, err)
	}
	if _, err := mac.InstallApp(ctx, "https://storage.example/ios.tar.gz", nil); err == nil || !strings.Contains(err.Error(), "the asset holds no macOS app") {
		t.Fatalf("InstallApp of an iOS build = %v", err)
	}
	if _, err := mac.InstallApp(ctx, "", nil); err == nil {
		t.Fatal("InstallApp accepted an empty URL")
	}
	want := []string{
		`{"launchMode":"RelaunchIfRunning","md5":"abc","type":"appInstallation","url":"https://storage.example/hello.tar.gz"}`,
		`{"assetName":"preview/pr-1-macos","type":"appInstallation"}`,
		`{"type":"appInstallation","url":"https://storage.example/ios.tar.gz"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, want) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestListSessionArtifactsByKind(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	client := limrun.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("key"))
	ctx := context.Background()
	for _, list := range []func(context.Context, string, ...option.RequestOption) ([]session.Artifact, error){
		client.MacosInstances.ListRecordings, client.MacosInstances.ListAppLogs,
		client.MacosInstances.ListEvents, client.MacosInstances.ListPerformanceCaptures,
	} {
		if _, err := list(ctx, "macos_eu_01h"); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"/v1/macos_instances/macos_eu_01h/session_artifacts?kind=recording",
		"/v1/macos_instances/macos_eu_01h/session_artifacts?kind=appLog",
		"/v1/macos_instances/macos_eu_01h/session_artifacts?kind=eventLog",
		"/v1/macos_instances/macos_eu_01h/session_artifacts?kind=performance",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v", paths)
	}
}

func TestSetEgressHeaders(t *testing.T) {
	srv, requests, _ := guest(t)
	ctx := context.Background()
	mac := connect(t, srv.URL+"/")

	set := macos.EgressHeaders{
		Domains:    []string{"api.example.com"},
		Values:     map[string]string{"X-Run-Id": "run-4812"},
		FromSecret: map[string]string{"Authorization": "name/api-key"},
	}
	applied, err := mac.SetEgressHeaders(ctx, set)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*applied, set) {
		t.Errorf("applied = %+v, want %+v", applied, set)
	}
	if _, err := mac.SetEgressHeaders(ctx, macos.EgressHeaders{}); err != nil {
		t.Fatal(err)
	}
	_, err = mac.SetEgressHeaders(ctx, macos.EgressHeaders{
		Domains: []string{"api.example.com"},
		Values:  map[string]string{"Authorization": "Bearer x"},
	})
	if !limrun.IsDirectInstanceHTTPError(err, http.StatusBadRequest) ||
		!strings.Contains(err.Error(), "Authorization is both a value and a secret") {
		t.Errorf("err = %v, want the instance's 400 with its reason", err)
	}

	var got []string
	for _, r := range requests() {
		if r.Method != http.MethodPut || r.Path != "/egress-headers" || r.Auth != "Bearer control" {
			t.Errorf("request = %s %s, Authorization %q", r.Method, r.Path, r.Auth)
		}
		raw, _ := json.Marshal(r.Body)
		got = append(got, string(raw))
	}
	want := []string{
		`{"domains":["api.example.com"],"headers":{"X-Run-Id":"run-4812"},"headersFromSecret":{"Authorization":"name/api-key"}}`,
		`{"domains":[]}`,
		`{"domains":["api.example.com"],"headers":{"Authorization":"Bearer x"}}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("bodies = %v, want %v", got, want)
	}
}

// elementTreeJSON is a trimmed elementTree reply from a guest showing Finder,
// with a number and a bool AXValue added.
const elementTreeJSON = `[{"actions":[],"AXFrame":"{{0.0, 1116.0}, {0.0, 0.0}}","AXLabel":"Finder","children":[` +
	`{"actions":["press","showMenu"],"AXFrame":"{{449.0, 227.0}, {81.0, 20.0}}","AXLabel":"Recents","url":"file:///Users/limrun/","domId":"recents","AXValue":"Recents","AXUniqueId":"recents","enabled":true,"focused":true,"frame":{"height":20,"width":81,"x":449,"y":227},"pid":353,"role":"AXStaticText","role_description":"text","type":"StaticText"},` +
	`{"actions":["increment","decrement"],"AXFrame":"{{10.0, 20.0}, {100.0, 20.0}}","AXValue":24,"enabled":true,"frame":{"height":20,"width":100,"x":10,"y":20},"pid":353,"role":"AXSlider","role_description":"slider","type":"Slider"},` +
	`{"actions":["press","Archive"],"AXFrame":"{{10.0, 50.0}, {20.0, 20.0}}","AXValue":true,"shortcut":"⌘⇧E","edited":true,"required":true,"invalid":"spelling","minimized":true,"fullScreen":true,"expanded":false,"enabled":true,"frame":{"height":20,"width":20,"x":10,"y":50},"pid":353,"role":"AXCheckBox","role_description":"checkbox","subrole":"AXSwitch","type":"CheckBox"}` +
	`],"enabled":true,"frame":{"height":0,"width":0,"x":0,"y":1116},"has_offscreen_children":true,"pid":353,"role":"AXApplication","role_description":"application","type":"Application"}]`

// noFocus makes the fake guest report that nothing has keyboard focus.
var noFocus atomic.Bool

func TestElementTreeAndElementCommands(t *testing.T) {
	ctx := context.Background()
	srv, _, signals := guest(t)
	mac := connect(t, srv.URL)

	raw, err := mac.ElementTree(ctx, nil)
	if err != nil || raw != elementTreeJSON {
		t.Fatalf("ElementTree = %q, %v", raw, err)
	}
	tree, err := mac.ElementTreeNodes(ctx, &macos.AccessibilityPoint{X: 450, Y: 230})
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 1 || tree[0].Type != "Application" || !tree[0].HasOffscreenChildren || len(tree[0].Children) != 3 {
		t.Fatalf("ElementTreeNodes = %+v", tree)
	}
	text, slider, check := tree[0].Children[0], tree[0].Children[1], tree[0].Children[2]
	if text.AXValue != "Recents" || *text.AXUniqueID != "recents" || !text.Focused || text.Frame != (macos.ElementTreeFrame{X: 449, Y: 227, Width: 81, Height: 20}) {
		t.Errorf("static text = %+v", text)
	}
	if *text.URL != "file:///Users/limrun/" || *text.DomID != "recents" || text.Shortcut != nil || text.Invalid != nil || text.Edited {
		t.Errorf("static text's web fields = %+v", text)
	}
	if !check.Minimized || !check.FullScreen || check.Expanded == nil || *check.Expanded || slider.Expanded != nil || slider.Minimized {
		t.Errorf("window state fields = %+v, %+v", check, slider)
	}
	if *check.Shortcut != "⌘⇧E" || !check.Edited || !check.Required || *check.Invalid != "spelling" || !reflect.DeepEqual(check.Actions, []string{"press", "Archive"}) {
		t.Errorf("checkbox's state fields = %+v", check)
	}
	if slider.AXValue != float64(24) || check.AXValue != true || *check.Subrole != "AXSwitch" || slider.Subrole != nil {
		t.Errorf("AXValue = %#v, %#v; subroles %v, %v", slider.AXValue, check.AXValue, slider.Subrole, check.Subrole)
	}
	// The nodes encode back to the server's JSON.
	var want, got any
	again, _ := json.Marshal(tree)
	_ = json.Unmarshal([]byte(elementTreeJSON), &want)
	_ = json.Unmarshal(again, &got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip =\n%s\nwant\n%s", again, elementTreeJSON)
	}

	read, err := mac.ReadElementTree(ctx, nil, macos.ElementTreeOptions{VisibleOnly: true, WaitForIdleTimeout: 2 * time.Second})
	if err != nil || read.Idle == nil || !*read.Idle || len(read.Tree) != 1 {
		t.Fatalf("ReadElementTree = %+v, %v", read, err)
	}
	if read, _ := mac.ReadElementTree(ctx, nil); read.Idle != nil {
		t.Errorf("Idle = %v without an idle wait", *read.Idle)
	}

	focused, err := mac.FocusedElement(ctx)
	if err != nil || focused.Element == nil || focused.Element.Type != "TextField" || focused.Element.AXValue != "hi" {
		t.Fatalf("FocusedElement = %+v, %v", focused, err)
	}
	noFocus.Store(true)
	defer noFocus.Store(false)
	if focused, err := mac.FocusedElement(ctx); err != nil || focused.Element != nil {
		t.Errorf("FocusedElement with nothing focused = %+v, %v", focused, err)
	}

	tapped, err := mac.TapElement(ctx, macos.AccessibilitySelector{AccessibilityID: "save"})
	if err != nil || *tapped != (macos.TapElementResult{Method: "click", ElementLabel: "Save", ElementType: "Button"}) {
		t.Errorf("TapElement = %+v, %v", tapped, err)
	}
	tapped, err = mac.TapElement(ctx, macos.AccessibilitySelector{ElementType: "button", TitleContains: "sav"}, macos.TapElementOptions{Activate: "ax"})
	if err != nil || tapped.Method != "ax" {
		t.Errorf("TapElement ax = %+v, %v", tapped, err)
	}
	_, err = mac.TapElement(ctx, macos.AccessibilitySelector{Label: "Twice"})
	var rejected *macos.CommandError
	if !errors.As(err, &rejected) || rejected.Code != "ambiguous_selector" || err.Error() != `2 elements match AXLabel="Twice"` {
		t.Errorf("ambiguous TapElement err = %#v", err)
	}
	up, err := mac.IncrementElement(ctx, macos.AccessibilitySelector{ElementType: "Slider"})
	if err != nil || up.ElementLabel != "Volume" {
		t.Errorf("IncrementElement = %+v, %v", up, err)
	}
	down, err := mac.DecrementElement(ctx, macos.AccessibilitySelector{LabelContains: "vol", Value: "24"})
	if err != nil || down.ElementLabel != "Volume" {
		t.Errorf("DecrementElement = %+v, %v", down, err)
	}
	set, err := mac.SetElementValue(ctx, "Ada", macos.AccessibilitySelector{AccessibilityID: "name", Title: "Name"})
	if err != nil || set.ElementLabel != "Name" {
		t.Errorf("SetElementValue = %+v, %v", set, err)
	}
	_, err = mac.SetElementValue(ctx, "Ada")
	if !errors.As(err, &rejected) || rejected.Code != "no_focused_element" {
		t.Errorf("SetElementValue on the focused element err = %#v", err)
	}

	wantSignals := []string{
		`{"type":"elementTree"}`,
		`{"point":{"x":450,"y":230},"type":"elementTree"}`,
		`{"type":"elementTree","visibleOnly":true,"waitForIdleTimeoutMs":2000}`,
		`{"type":"elementTree"}`,
		`{"type":"focusedElement"}`,
		`{"type":"focusedElement"}`,
		`{"selector":{"accessibilityId":"save"},"type":"tapElement"}`,
		`{"activate":"ax","selector":{"elementType":"button","titleContains":"sav"},"type":"tapElement"}`,
		`{"selector":{"label":"Twice"},"type":"tapElement"}`,
		`{"selector":{"elementType":"Slider"},"type":"incrementElement"}`,
		`{"selector":{"labelContains":"vol","value":"24"},"type":"decrementElement"}`,
		`{"selector":{"accessibilityId":"name","title":"Name"},"text":"Ada","type":"setElementValue"}`,
		`{"text":"Ada","type":"setElementValue"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, wantSignals) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantSignals, "\n"))
	}
}

// axPerformReply is what limacvm answers an axPerform command with.
func axPerformReply(msg map[string]any) map[string]any {
	result := map[string]any{"type": "axPerformResult"}
	sel, _ := msg["selector"].(map[string]any)
	element := map[string]any{"type": "Button", "role": "AXButton", "role_description": "button", "AXLabel": "Save", "enabled": true, "pid": 7, "actions": []string{"press"}, "frame": map[string]any{"x": 1, "y": 2, "width": 3, "height": 4}, "AXFrame": "{{1, 2}, {3, 4}}"}
	switch msg["action"] {
	case "findText":
		result["ranges"] = []any{
			map[string]any{"location": 4, "length": 5, "frame": map[string]any{"x": 10, "y": 20, "width": 30, "height": 12}},
			map[string]any{"location": 40, "length": 5},
		}
	case "selectMenuItem":
		path := msg["path"].([]any)
		if path[0] == "Nope" {
			result["error"], result["code"] = `no menu "Nope"; the menu bar holds Apple, Finder, File`, "element_not_found"
			break
		}
		result["path"], result["shortcut"] = []string{"File", "Export as PDF…"}, "⌘⇧E"
	case "listMenuItems":
		result["menu"] = []any{
			map[string]any{"title": "New Folder", "enabled": true, "shortcut": "⌘⇧N", "children": []any{}},
			map[string]any{"title": "Open With", "enabled": false, "children": []any{
				map[string]any{"title": "TextEdit", "enabled": true, "checked": true, "children": []any{}},
			}},
		}
	case "waitForElement":
		if sel["label"] == "Spinner" {
			result["error"], result["code"] = "no element matched within 1s", "timeout"
			break
		}
		if msg["gone"] == true {
			result["element"] = nil
			break
		}
		result["element"] = element
	case "replaceText", "selectText":
		if sel == nil {
			element["focused"] = true
		}
		result["element"] = element
	default:
		result["element"] = element
	}
	return result
}

func TestAXActions(t *testing.T) {
	ctx := context.Background()
	srv, _, signals := guest(t)
	mac := connect(t, srv.URL)
	save := macos.AccessibilitySelector{AccessibilityID: "save"}
	window := macos.AccessibilitySelector{ElementType: "Window", Title: "Untitled"}
	type node = *macos.ElementTreeNode

	wantElement := macos.ElementTreeNode{Type: "Button", Role: "AXButton", RoleDescription: "button", AXLabel: ptr("Save"), Enabled: true, PID: 7, Actions: []string{"press"}, Frame: macos.Rect{X: 1, Y: 2, Width: 3, Height: 4}, AXFrame: "{{1, 2}, {3, 4}}"}
	var wantSignals []string
	for _, step := range []struct {
		call   func() (node, error)
		signal string
	}{
		{func() (node, error) { return mac.AXPress(ctx, save) }, `{"action":"press","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXIncrement(ctx, save) }, `{"action":"increment","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXDecrement(ctx, save) }, `{"action":"decrement","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXConfirm(ctx, save) }, `{"action":"confirm","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXCancel(ctx, save) }, `{"action":"cancel","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXRaise(ctx, window) }, `{"action":"raise","selector":{"elementType":"Window","title":"Untitled"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXShowMenu(ctx, save) }, `{"action":"showMenu","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXPick(ctx, save) }, `{"action":"pick","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXScrollToVisible(ctx, save) }, `{"action":"scrollToVisible","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXShowAlternateUI(ctx, save) }, `{"action":"showAlternateUI","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXShowDefaultUI(ctx, save) }, `{"action":"showDefaultUI","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXAction(ctx, save, macos.AXActionPress) }, `{"action":"press","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXCustom(ctx, save, "Archive") }, `{"action":"custom","name":"Archive","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXFocus(ctx, save) }, `{"action":"focus","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXSelect(ctx, save, false) }, `{"action":"select","selected":false,"selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXExpand(ctx, save) }, `{"action":"expand","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXCollapse(ctx, save) }, `{"action":"collapse","selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXSelectText(ctx, &save, 2, 3) }, `{"action":"selectText","length":3,"location":2,"selector":{"accessibilityId":"save"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXReplaceText(ctx, &save, "Ada") }, `{"action":"replaceText","selector":{"accessibilityId":"save"},"text":"Ada","type":"axPerform"}`},
		{func() (node, error) {
			return mac.AXSetFrame(ctx, window, macos.Rect{X: 0, Y: 25, Width: 800, Height: 600})
		}, `{"action":"setFrame","frame":{"height":600,"width":800,"x":0,"y":25},"selector":{"elementType":"Window","title":"Untitled"},"type":"axPerform"}`},
		{func() (node, error) { return mac.AXSetWindowState(ctx, window, macos.WindowStateFullScreen) }, `{"action":"setWindowState","selector":{"elementType":"Window","title":"Untitled"},"state":"fullScreen","type":"axPerform"}`},
		{func() (node, error) { return mac.AXWaitForElement(ctx, save) }, `{"action":"waitForElement","selector":{"accessibilityId":"save"},"timeoutMs":10000,"type":"axPerform"}`},
	} {
		got, err := step.call()
		if err != nil || got == nil || !reflect.DeepEqual(*got, wantElement) {
			t.Errorf("%s = %+v, %v", step.signal, got, err)
		}
		wantSignals = append(wantSignals, step.signal)
	}
	// A nil selector targets the focused element.
	replaced, err := mac.AXReplaceText(ctx, nil, "Ada")
	if err != nil || !replaced.Focused {
		t.Errorf("AXReplaceText = %+v, %v", replaced, err)
	}
	if _, err := mac.AXAction(ctx, save, "custom"); err == nil || !strings.Contains(err.Error(), "AXCustom") {
		t.Errorf("AXAction with a nonstandard name err = %v", err)
	}

	ranges, err := mac.AXFindText(ctx, &save, "hello", macos.AXFindTextOptions{IgnoreCase: true})
	wantRanges := []macos.TextRange{
		{Location: 4, Length: 5, Frame: &macos.Rect{X: 10, Y: 20, Width: 30, Height: 12}},
		{Location: 40, Length: 5},
	}
	if err != nil || !reflect.DeepEqual(ranges, wantRanges) {
		t.Errorf("AXFindText = %+v, %v", ranges, err)
	}
	if _, err := mac.AXSelectText(ctx, nil, ranges[0].Location, ranges[0].Length); err != nil {
		t.Fatal(err)
	}
	if _, err := mac.AXFindText(ctx, nil, "hello"); err != nil {
		t.Fatal(err)
	}

	picked, err := mac.AXSelectMenuItem(ctx, []string{"file", "Export as PDF..."}, macos.AXMenuOptions{BundleID: "com.apple.Preview"})
	if err != nil || !reflect.DeepEqual(*picked, macos.MenuSelection{Path: []string{"File", "Export as PDF…"}, Shortcut: "⌘⇧E"}) {
		t.Errorf("AXSelectMenuItem = %+v, %v", picked, err)
	}
	_, err = mac.AXSelectMenuItem(ctx, []string{"Nope"})
	var rejected *macos.CommandError
	if !errors.As(err, &rejected) || rejected.Code != "element_not_found" || !strings.Contains(err.Error(), "Finder, File") {
		t.Errorf("AXSelectMenuItem of a missing menu err = %#v", err)
	}
	menu, err := mac.AXListMenuItems(ctx, []string{"File"})
	wantMenu := []macos.MenuItem{
		{Title: "New Folder", Enabled: true, Shortcut: "⌘⇧N", Children: []macos.MenuItem{}},
		{Title: "Open With", Children: []macos.MenuItem{{Title: "TextEdit", Enabled: true, Checked: true, Children: []macos.MenuItem{}}}},
	}
	if err != nil || !reflect.DeepEqual(menu, wantMenu) {
		t.Errorf("AXListMenuItems = %+v, %v", menu, err)
	}
	if _, err := mac.AXListMenuItems(ctx, nil); err != nil {
		t.Fatal(err)
	}

	gone, err := mac.AXWaitForElement(ctx, save, macos.AXWaitForElementOptions{Gone: true, Timeout: 5 * time.Second})
	if err != nil || gone != nil {
		t.Errorf("AXWaitForElement gone = %+v, %v", gone, err)
	}
	_, err = mac.AXWaitForElement(ctx, macos.AccessibilitySelector{Label: "Spinner"}, macos.AXWaitForElementOptions{Timeout: time.Second})
	if !errors.As(err, &rejected) || rejected.Code != "timeout" {
		t.Errorf("AXWaitForElement timing out err = %#v", err)
	}

	wantSignals = append(wantSignals,
		`{"action":"replaceText","text":"Ada","type":"axPerform"}`,
		`{"action":"findText","ignoreCase":true,"selector":{"accessibilityId":"save"},"text":"hello","type":"axPerform"}`,
		`{"action":"selectText","length":5,"location":4,"type":"axPerform"}`,
		`{"action":"findText","text":"hello","type":"axPerform"}`,
		`{"action":"selectMenuItem","bundleId":"com.apple.Preview","path":["file","Export as PDF..."],"type":"axPerform"}`,
		`{"action":"selectMenuItem","path":["Nope"],"type":"axPerform"}`,
		`{"action":"listMenuItems","path":["File"],"type":"axPerform"}`,
		`{"action":"listMenuItems","type":"axPerform"}`,
		`{"action":"waitForElement","gone":true,"selector":{"accessibilityId":"save"},"timeoutMs":5000,"type":"axPerform"}`,
		`{"action":"waitForElement","selector":{"label":"Spinner"},"timeoutMs":1000,"type":"axPerform"}`,
	)
	if got := signals(); !reflect.DeepEqual(got, wantSignals) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantSignals, "\n"))
	}
}

func ptr[T any](v T) *T { return &v }
