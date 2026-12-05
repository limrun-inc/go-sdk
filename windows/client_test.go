package windows_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
	limrun "github.com/limrun-inc/go-sdk"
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
		case "/agent/exec":
			if m, _ := body.(map[string]any); m["command"] == "fail" {
				http.Error(w, "agent: no_session: no user is logged on", http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"exitCode":1,"stdout":"Microsoft Windows\r\n","stderr":"oops"}` + "\n"))
		case "/trusted-cas":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sha256":"abc"}` + "\n"))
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
	case "appInstallation":
		result["url"] = msg["url"]
		if !strings.HasSuffix(msg["url"].(string), ".msi") {
			result["error"] = "the app's URL must name an .msi or .exe installer"
			break
		}
		result["bundleId"] = `C:\Program Files\Example\example.exe`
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
	if c.ConnectionState() != "connected" {
		t.Errorf("state = %s", c.ConnectionState())
	}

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
	if _, err := c.InstallApp(ctx, "https://storage.example/example.zip", nil); err == nil || err.Error() != "the app's URL must name an .msi or .exe installer" {
		t.Fatalf("InstallApp of a zip = %v", err)
	}
	if _, err := c.InstallApp(ctx, "", nil); err == nil {
		t.Fatal("InstallApp accepted an empty URL")
	}
	want := []string{
		`{"launchMode":"ForegroundIfRunning","md5":"abc","type":"appInstallation","url":"https://storage.example/example.msi"}`,
		`{"type":"appInstallation","url":"https://storage.example/example.zip"}`,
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
