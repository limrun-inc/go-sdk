package windows_test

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
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/build"
	"github.com/limrun-inc/go-sdk/option"
	"github.com/limrun-inc/go-sdk/windows"
)

type recorded struct {
	Method, Path, Auth, ContentType string
	Body                            any
}

// guest stands in for a Windows instance: HTTP for /agent/exec and /trusted-cas,
// and the signaling WebSocket for commands. signals returns each signaling
// request, without its client-chosen id.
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
				out := reply(msg)
				out["id"] = id
				if err := ws.WriteJSON(out); err != nil {
					return
				}
			}
		}
		raw, _ := io.ReadAll(r.Body)
		var body any
		if len(raw) > 0 && json.Unmarshal(raw, &body) != nil {
			body = string(raw)
		}
		mu.Lock()
		reqs = append(reqs, recorded{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), r.Header.Get("Content-Type"), body})
		mu.Unlock()
		switch r.URL.Path {
		case "/exec":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"execId":"run-1"}`))
		case "/exec/run-1/events":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("id: 0\nevent: command\ndata: Get-Date\n\n" +
				"id: 1\nevent: stdout\ndata: Friday\n\n" +
				"id: 2\nevent: exitCode\ndata: 0\n\n"))
		case "/agent/exec":
			if m, _ := body.(map[string]any); m["command"] == "fail" {
				http.Error(w, "agent: no_session: no user is logged on", http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"exitCode":1,"stdout":"Microsoft Windows\r\n","stderr":"oops"}` + "\n"))
		case "/files":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("mp4"))
		case "/trusted-cas":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sha256":"abc"}` + "\n"))
		case "/snapshot":
			// A key of "plain" stands for an image that keeps no snapshots.
			if m, _ := body.(map[string]any); m["key"] == "plain" {
				http.Error(w, "this instance keeps no disk snapshots", http.StatusNotFound)
				return
			}
			if r.Method == http.MethodPost {
				w.Header().Set("Content-Type", "application/json")
				// An encryption key of "b2xk" stands for an instance from before create-time keys:
				// given no key to restore, it leaves its restore disabled.
				if m, _ := body.(map[string]any); m["encryptionKey"] == "b2xk" && m["key"] == nil {
					_, _ = w.Write([]byte(`{"restore":{"phase":"disabled"},"save":{"phase":"idle"}}`))
					return
				}
				_, _ = w.Write([]byte(`{"restore":{"phase":"resolving"},"save":{"phase":"idle"}}`))
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: snapshot\ndata: {\"restore\":{\"phase\":\"downloading\",\"key\":\"my-pc\",\"bytes\":10,\"doneBytes\":4},\"save\":{\"phase\":\"idle\"}}\n\n" +
				"event: snapshot\ndata: {\"restore\":{\"phase\":\"restored\",\"key\":\"my-pc\",\"matchKind\":\"prefix_hit\",\"bytes\":10,\"doneBytes\":10},\"save\":{\"phase\":\"idle\"}}\n\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	requests = func() []recorded { mu.Lock(); defer mu.Unlock(); return append([]recorded(nil), reqs...) }
	signals = func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), sigs...) }
	return srv, requests, signals
}

// reply is what a Windows instance answers a signaling request with.
func reply(msg map[string]any) map[string]any {
	kind, _ := msg["type"].(string)
	result := map[string]any{"type": kind + "Result"}
	switch kind {
	case "screenshot":
		result["base64"] = base64.StdEncoding.EncodeToString([]byte{0xff, 0xd8, 0xff})
		result["width"], result["height"] = 3, 1
	case "listApps":
		// The list travels as JSON text, and pid only for a running app.
		result["apps"] = `[{"bundleId":"Microsoft.WindowsCalculator_8wekyb3d8bbwe!App","name":"Calculator","installType":"system"},` +
			`{"bundleId":"C:\\Program Files\\Example\\example.exe","name":"Example","installType":"user","pid":4242}]`
	case "launchApp":
		result["bundleId"], result["pid"], result["launched"] = `C:\Windows\System32\notepad.exe`, 42, true
	case "enableSsh":
		result["user"], result["port"] = "limrun", 22
	case "terminateApp":
		if msg["bundleId"] == "busy" {
			result["error"], result["code"] = "the guest agent is busy", "unavailable"
		}
	case "startVideoRecordingSession", "stopVideoRecordingSession":
		result["recordingId"] = "rec-1"
	case "appInstallation":
		result["url"], result["assetName"] = msg["url"], msg["assetName"]
		if msg["assetName"] == "denied" {
			result["error"] = "asset denied is not found, not readable by this instance, or has no uploaded file"
			break
		}
		result["bundleId"] = `C:\Program Files\Example\example.exe`
	default:
		answerElementCommand(kind, msg, result)
	}
	return result
}

func connect(t *testing.T, apiURL string) *windows.Client {
	t.Helper()
	c, err := windows.NewClient(apiURL, "control")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestClientSendsEachCommand(t *testing.T) {
	srv, requests, signals := guest(t)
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
		c.Tap(ctx, windows.Point{X: 10, Y: 20}, &windows.TapOptions{Button: windows.ButtonRight}),
		c.Tap(ctx, windows.Point{X: 7, Y: 8}, nil),
		c.TypeText(ctx, "hi"),
		c.PressKey(ctx, "c", windows.ModifierMeta),
		c.PressKey(ctx, "f4", windows.ModifierAlt),
		c.PressKey(ctx, "enter"),
		c.Scroll(ctx, windows.ScrollOptions{DY: 300, At: &windows.Point{X: 5, Y: 6}}),
		c.Scroll(ctx, windows.ScrollOptions{DX: -4}),
		c.Drag(ctx, windows.Point{X: 1, Y: 2}, windows.Point{X: 3, Y: 4}, &windows.DragOptions{DurationMs: &duration}),
		c.Drag(ctx, windows.Point{X: 1, Y: 2}, windows.Point{X: 3, Y: 4}, nil),
		c.TerminateApp(ctx, "notepad"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	apps, err := c.ListApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantApps := []windows.InstalledApp{
		{BundleID: "Microsoft.WindowsCalculator_8wekyb3d8bbwe!App", Name: "Calculator", InstallType: "system"},
		{BundleID: `C:\Program Files\Example\example.exe`, Name: "Example", InstallType: "user", PID: 4242},
	}
	if !reflect.DeepEqual(apps, wantApps) {
		t.Errorf("apps = %+v, want %+v", apps, wantApps)
	}
	launched, err := c.LaunchApp(ctx, "notepad", &windows.LaunchAppOptions{
		Mode: windows.RelaunchIfRunning, Arguments: []string{"C:\\notes.txt"}, Env: map[string]string{"A": "b"},
	})
	if err != nil || *launched != (windows.LaunchAppResult{BundleID: `C:\Windows\System32\notepad.exe`, PID: 42, Launched: true}) {
		t.Fatalf("LaunchApp = %+v, %v", launched, err)
	}
	if _, err := c.LaunchApp(ctx, "notepad", nil); err != nil {
		t.Fatal(err)
	}

	if got := requests(); len(got) != 0 {
		t.Errorf("HTTP requests = %+v, want none", got)
	}
	want := []string{
		`{"type":"screenshot"}`,
		`{"button":"right","type":"tap","x":10,"y":20}`,
		`{"type":"tap","x":7,"y":8}`,
		`{"text":"hi","type":"typeText"}`,
		`{"key":"c","modifiers":["meta"],"type":"pressKey"}`,
		`{"key":"f4","modifiers":["alt"],"type":"pressKey"}`,
		`{"key":"enter","type":"pressKey"}`,
		`{"coordinate":[5,6],"dx":0,"dy":300,"type":"scroll"}`,
		`{"dx":-4,"dy":0,"type":"scroll"}`,
		`{"durationMs":100,"fromX":1,"fromY":2,"toX":3,"toY":4,"type":"drag"}`,
		`{"fromX":1,"fromY":2,"toX":3,"toY":4,"type":"drag"}`,
		`{"bundleId":"notepad","type":"terminateApp"}`,
		`{"type":"listApps"}`,
		`{"args":["C:\\notes.txt"],"bundleId":"notepad","env":{"A":"b"},"mode":"RelaunchIfRunning","type":"launchApp"}`,
		`{"bundleId":"notepad","type":"launchApp"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, want) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestInstallAppSendsAppInstallation(t *testing.T) {
	ctx := context.Background()
	srv, _, signals := guest(t)
	c := connect(t, srv.URL)
	installed, err := c.InstallApp(ctx, "https://storage.example/example.msi", &windows.InstallAppOptions{
		MD5: "abc", LaunchMode: windows.ForegroundIfRunning,
	})
	if err != nil || *installed != (windows.InstallAppResult{BundleID: `C:\Program Files\Example\example.exe`, URL: "https://storage.example/example.msi"}) {
		t.Fatalf("InstallApp = %+v, %v", installed, err)
	}
	byName, err := c.InstallAppByName(ctx, "builds/example", nil)
	if err != nil || *byName != (windows.InstallAppResult{BundleID: `C:\Program Files\Example\example.exe`, AssetName: "builds/example"}) {
		t.Fatalf("InstallAppByName = %+v, %v", byName, err)
	}
	if _, err := c.InstallAppByName(ctx, "denied", nil); err == nil || !strings.Contains(err.Error(), "not readable by this instance") {
		t.Fatalf("InstallAppByName of an asset the role cannot read = %v", err)
	}
	if _, err := c.InstallApp(ctx, "", nil); err == nil {
		t.Fatal("InstallApp accepted an empty URL")
	}
	if _, err := c.InstallAppByName(ctx, "", nil); err == nil {
		t.Fatal("InstallAppByName accepted an empty name")
	}
	want := []string{
		`{"launchMode":"ForegroundIfRunning","md5":"abc","type":"appInstallation","url":"https://storage.example/example.msi"}`,
		`{"assetName":"builds/example","type":"appInstallation"}`,
		`{"assetName":"denied","type":"appInstallation"}`,
	}
	if got := signals(); !reflect.DeepEqual(got, want) {
		t.Errorf("signals =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestExecAndTrustedCAsGoOverHTTP(t *testing.T) {
	ctx := context.Background()
	srv, requests, signals := guest(t)
	c := connect(t, srv.URL)

	result, err := c.Exec(ctx, "ver", &windows.ExecOptions{Shell: windows.ShellCmd, TimeoutSeconds: 30})
	if err != nil {
		t.Fatal(err)
	}
	if *result != (windows.ExecResult{ExitCode: 1, Stdout: "Microsoft Windows\r\n", Stderr: "oops"}) {
		t.Errorf("Exec = %+v", result)
	}
	if _, err := c.Exec(ctx, "Get-Date", nil); err != nil {
		t.Fatal(err)
	}
	_, err = c.Exec(ctx, "fail", nil)
	if err == nil || !strings.Contains(err.Error(), "502 agent: no_session: no user is logged on") {
		t.Errorf("Exec error = %v", err)
	}
	if !limrun.IsDirectInstanceHTTPError(err, http.StatusBadGateway) {
		t.Errorf("Exec error %v is not a 502 instance error", err)
	}
	trusted, err := c.AddCACertificate(ctx, "-----BEGIN CERTIFICATE-----")
	if err != nil || trusted.SHA256 != "abc" {
		t.Fatalf("AddCACertificate = %+v, %v", trusted, err)
	}

	want := []recorded{
		{"POST", "/agent/exec", "Bearer control", "application/json", map[string]any{"command": "ver", "shell": "cmd", "timeoutSeconds": float64(30)}},
		{"POST", "/agent/exec", "Bearer control", "application/json", map[string]any{"command": "Get-Date"}},
		{"POST", "/agent/exec", "Bearer control", "application/json", map[string]any{"command": "fail"}},
		{"POST", "/trusted-cas", "Bearer control", "application/x-pem-file", "-----BEGIN CERTIFICATE-----"},
	}
	if got := requests(); !reflect.DeepEqual(got, want) {
		t.Errorf("requests = %+v, want %+v", got, want)
	}
	if got := signals(); len(got) != 0 {
		t.Errorf("signals = %v, want none", got)
	}
}

func TestRestoreSnapshotWithoutKeysFollowsTheKeysOfTheCreate(t *testing.T) {
	ctx := context.Background()
	srv, requests, _ := guest(t)
	c := connect(t, srv.URL)

	restored, err := c.RestoreSnapshot(ctx, windows.RestoreSnapshotOptions{EncryptionKey: "a2V5"})
	if err != nil {
		t.Fatal(err)
	}
	if *restored != (windows.SnapshotProgress{Phase: "restored", Key: "my-pc", MatchKind: "prefix_hit", TotalBytes: 10, DoneBytes: 10}) {
		t.Errorf("restored = %+v", restored)
	}
	// An instance that restores no keys of its own reports the save, and is not followed.
	save, err := c.RestoreSnapshot(ctx, windows.RestoreSnapshotOptions{EncryptionKey: "b2xk"})
	if err != nil || *save != (windows.SnapshotProgress{Phase: "idle"}) {
		t.Fatalf("RestoreSnapshot on an instance that restores no keys of its own = %+v, %v", save, err)
	}

	want := []recorded{
		{"POST", "/snapshot", "Bearer control", "application/json", map[string]any{"encryptionKey": "a2V5"}},
		{"GET", "/snapshot", "Bearer control", "", nil},
		{"POST", "/snapshot", "Bearer control", "application/json", map[string]any{"encryptionKey": "b2xk"}},
	}
	if got := requests(); !reflect.DeepEqual(got, want) {
		t.Errorf("requests = %+v, want %+v", got, want)
	}
}

func TestRestoreSnapshotFollowsTheInstancesStream(t *testing.T) {
	ctx := context.Background()
	srv, requests, signals := guest(t)
	c := connect(t, srv.URL)

	var progress []windows.SnapshotProgress
	restored, err := c.RestoreSnapshot(ctx, windows.RestoreSnapshotOptions{
		Key:           "my-pc",
		RestoreKeys:   []string{"my-pc", "base-"},
		EncryptionKey: "a2V5",
		ExcludePaths:  []string{`~\**\node_modules`},
		OnProgress:    func(p windows.SnapshotProgress) { progress = append(progress, p) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if *restored != (windows.SnapshotProgress{Phase: "restored", Key: "my-pc", MatchKind: "prefix_hit", TotalBytes: 10, DoneBytes: 10}) {
		t.Errorf("restored = %+v", restored)
	}
	wantProgress := []windows.SnapshotProgress{
		{Phase: "resolving"},
		{Phase: "downloading", Key: "my-pc", TotalBytes: 10, DoneBytes: 4},
		{Phase: "restored", Key: "my-pc", MatchKind: "prefix_hit", TotalBytes: 10, DoneBytes: 10},
	}
	if !reflect.DeepEqual(progress, wantProgress) {
		t.Errorf("progress = %+v, want %+v", progress, wantProgress)
	}
	// An image that keeps no snapshots answers the request with 404.
	if got, err := c.RestoreSnapshot(ctx, windows.RestoreSnapshotOptions{Key: "plain"}); !errors.Is(err, windows.ErrSnapshotsUnavailable) || got != nil {
		t.Fatalf("RestoreSnapshot on an image without snapshots = %+v, %v", got, err)
	}

	want := []recorded{
		{"POST", "/snapshot", "Bearer control", "application/json", map[string]any{
			"key": "my-pc", "restoreKeys": []any{"my-pc", "base-"}, "encryptionKey": "a2V5", "excludePaths": []any{`~\**\node_modules`},
		}},
		{"GET", "/snapshot", "Bearer control", "", nil},
		{"POST", "/snapshot", "Bearer control", "application/json", map[string]any{"key": "plain"}},
	}
	if got := requests(); !reflect.DeepEqual(got, want) {
		t.Errorf("requests = %+v, want %+v", got, want)
	}
	if got := signals(); len(got) != 0 {
		t.Errorf("signals = %v, want none", got)
	}
}

func TestNewClientFailsWithoutTheSignalingSocket(t *testing.T) {
	srv, _, _ := guest(t)
	if _, err := windows.NewClient(srv.URL, "wrong"); err == nil {
		t.Error("a refused signaling socket must fail NewClient")
	}
}

func TestCreateClientNeedsToken(t *testing.T) {
	srv, _, _ := guest(t)
	svc := limrun.NewWindowsInstanceService()
	if _, err := svc.CreateClient(limrun.WindowsInstance{Status: limrun.WindowsInstanceStatus{APIURL: srv.URL}}); err == nil {
		t.Error("an instance without a token must fail")
	}
	c, err := svc.CreateClient(limrun.WindowsInstance{Status: limrun.WindowsInstanceStatus{APIURL: srv.URL, Token: "control"}})
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
}

func TestRunStreamsTheCommand(t *testing.T) {
	srv, requests, _ := guest(t)
	ctx := context.Background()
	var stdout bytes.Buffer
	c, err := windows.NewClient(srv.URL, "control", build.WithExecutionOptions(build.ExecOptions{Stdout: &stdout}))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	timeout := float64(30)
	proc, err := c.Run(ctx, "Get-Date", &windows.RunOptions{Cwd: `C:\work`, Env: []string{"A=b"}, TimeoutSeconds: &timeout})
	if err != nil {
		t.Fatal(err)
	}
	result, err := proc.Wait(ctx)
	if err != nil || result.ExitCode != 0 || stdout.String() != "Friday" {
		t.Fatalf("result = %+v, %v, stdout = %q", result, err, stdout.String())
	}
	run := requests()[0]
	want := map[string]any{"command": "run", "commandLine": "Get-Date", "cwd": `C:\work`, "env": []any{"A=b"}, "timeoutSeconds": float64(30)}
	if run.Path != "/exec" || run.Auth != "Bearer control" || !reflect.DeepEqual(run.Body, want) {
		t.Errorf("run request = %+v", run)
	}
}

func TestCommandErrorsCarryTheirCode(t *testing.T) {
	srv, _, _ := guest(t)
	err := connect(t, srv.URL).TerminateApp(context.Background(), "busy")
	var rejected *windows.CommandError
	if !errors.As(err, &rejected) || rejected.Code != "unavailable" || rejected.Message != "the guest agent is busy" {
		t.Errorf("err = %#v", err)
	}
}

func TestSSHThroughAPortForward(t *testing.T) {
	type handshake struct{ path, port, mode, auth string }
	seen := make(chan handshake, 1)
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/signaling" {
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
				out := reply(msg)
				out["id"] = msg["id"]
				if err := ws.WriteJSON(out); err != nil {
					return
				}
			}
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
			// Multiplexed frames are a 4-byte connection id and the payload; echo
			// data frames back on the same connection.
			if kind == websocket.BinaryMessage && len(data) > 4 {
				if err := ws.WriteMessage(websocket.BinaryMessage, data); err != nil {
					return
				}
			}
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	c := connect(t, srv.URL)
	access, err := c.EnableSSH(ctx, "ssh-ed25519 AAAA test")
	if err != nil || *access != (windows.SSHAccess{User: "limrun", Port: 22}) {
		t.Fatalf("EnableSSH = %+v, %v", access, err)
	}
	tun, err := c.StartPortForward(ctx, 0, access.Port, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tun.Close()
	if h := <-seen; h != (handshake{"/port-forward", "22", "multiplexed", "Bearer control"}) {
		t.Errorf("handshake = %+v", h)
	}
	conn, err := net.Dial("tcp", tun.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("SSH-2.0")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 7)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "SSH-2.0" {
		t.Errorf("echo = %q, %v", buf, err)
	}
	if _, err := c.StartPortForward(ctx, 0, 0, nil); err == nil {
		t.Error("remote port 0 must fail")
	}
}

func TestRecordingStopsIntoALocalFile(t *testing.T) {
	ctx := context.Background()
	srv, requests, signals := guest(t)
	c := connect(t, srv.URL)
	quality := 8
	id, err := c.StartRecording(ctx, &windows.RecordingOptions{Quality: &quality})
	if err != nil || id != "rec-1" {
		t.Fatalf("StartRecording = %q, %v", id, err)
	}
	local := filepath.Join(t.TempDir(), "run.mp4")
	got, err := c.StopRecording(ctx, "", &windows.SaveRecordingTo{LocalPath: local, PresignedURL: "https://bucket.example/put"})
	if err != nil || got != srv.URL+"/files?name=recording_rec-1.mp4" {
		t.Fatalf("StopRecording = %q, %v", got, err)
	}
	if b, err := os.ReadFile(local); err != nil || string(b) != "mp4" {
		t.Errorf("the local file holds %q, %v", b, err)
	}
	if _, err := c.StartRecording(ctx, &windows.RecordingOptions{RecordingID: "kept", Persist: &windows.PersistOption{TTLSeconds: ptrInt64(600)}}); err != nil {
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

func TestListRecordingsReadsTheInstancesSessionArtifacts(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	client := limrun.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("key"))
	if _, err := client.WindowsInstances.ListRecordings(context.Background(), "windows_eu_01h"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/v1/windows_instances/windows_eu_01h/session_artifacts?kind=recording"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}

func ptrInt64(v int64) *int64 { return &v }
