package windows_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/klauspost/compress/zstd"
	"github.com/limrun-inc/go-sdk/windows"
)

// fileGuest stands in for a Windows instance's file and folder sync routes;
// the signaling WebSocket only lets NewClient connect. It records each
// request, and the root name of each folder sync.
func fileGuest(t *testing.T) (c *windows.Client, requests func() []string, rootNames func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got, roots []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/signaling" {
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
		mu.Lock()
		got = append(got, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/folder-sync":
			name := rootName(t, r)
			mu.Lock()
			roots = append(roots, name)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true}`))
		case r.Method == http.MethodPut:
			_, _ = io.Copy(io.Discard, r.Body)
			_, _ = w.Write([]byte(`{"path":"C:\\work\\notes.txt"}`))
		case r.URL.Path == "/files/list":
			_, _ = w.Write([]byte(`{"entries":[{"name":"a.txt","path":"~\\Desktop\\a.txt","isDirectory":false,"size":3}]}`))
		case r.Method == http.MethodDelete:
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("log line"))
		}
	}))
	t.Cleanup(srv.Close)
	c = connect(t, srv.URL)
	requests = func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), got...) }
	rootNames = func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), roots...) }
	return c, requests, rootNames
}

// rootName reads the root name from a folder sync request's manifest.
func rootName(t *testing.T, r *http.Request) string {
	t.Helper()
	var input io.Reader = r.Body
	if r.Header.Get("Content-Encoding") == "zstd" {
		decoder, err := zstd.NewReader(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		defer decoder.Close()
		input = decoder
	}
	var prefix [4]byte
	if _, err := io.ReadFull(input, prefix[:]); err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, binary.BigEndian.Uint32(prefix[:]))
	if _, err := io.ReadFull(input, raw); err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, input)
	var m struct {
		RootName string `json:"rootName"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m.RootName
}

func TestFileRoutesTakeWindowsPaths(t *testing.T) {
	c, requests, _ := fileGuest(t)
	ctx := context.Background()
	dir := t.TempDir()
	local := filepath.Join(dir, "notes.txt")
	os.WriteFile(local, []byte("hello"), 0o644)
	if remote, err := c.PushFile(ctx, local, `C:\work\notes.txt`); err != nil || remote != `C:\work\notes.txt` {
		t.Fatalf("PushFile = %q, %v", remote, err)
	}
	entries, err := c.ListFiles(ctx, `~\Desktop`)
	size := int64(3)
	if err != nil || !reflect.DeepEqual(entries, []windows.FileEntry{{Name: "a.txt", Path: `~\Desktop\a.txt`, Size: &size}}) {
		t.Fatalf("ListFiles = %+v, %v", entries, err)
	}
	if err := c.DeleteFile(ctx, `C:\temp\old dir`); err != nil {
		t.Fatal(err)
	}
	// An existing folder gets the pull inside it, under the remote's last name.
	got, err := c.Pull(ctx, `C:\Users\limrun\Logs\app.log\`, dir)
	if err != nil || *got != (windows.PullResult{Path: filepath.Join(dir, "app.log")}) {
		t.Fatalf("Pull = %+v, %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "app.log")); string(b) != "log line" {
		t.Errorf("app.log = %q", b)
	}
	// A drive's root has no name to save it under.
	if _, err := c.Pull(ctx, `C:\`, dir); err == nil {
		t.Error("a pull of a drive's root into a folder must fail")
	}
	want := []string{
		"PUT /files?path=C%3A%5Cwork%5Cnotes.txt",
		"GET /files/list?path=~%5CDesktop",
		"DELETE /files?path=C%3A%5Ctemp%5Cold+dir",
		"GET /files?path=C%3A%5CUsers%5Climrun%5CLogs%5Capp.log%5C&archive=tar&compression=zstd",
	}
	if got := requests(); !reflect.DeepEqual(got, want) {
		t.Errorf("requests =\n%v\nwant\n%v", got, want)
	}
}

func TestSyncNamesTheFolderByItsWindowsName(t *testing.T) {
	c, requests, rootNames := fileGuest(t)
	ctx := context.Background()
	local := filepath.Join(t.TempDir(), "project")
	os.MkdirAll(local, 0o755)
	os.WriteFile(filepath.Join(local, "main.ps1"), []byte("Write-Output 1"), 0o644)
	for _, destination := range []string{`C:\work\App\`, `~\app`, ""} {
		result, err := c.Sync(ctx, local, &windows.SyncOptions{Destination: destination, BasisCacheDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		if destination == "" && result.Destination != "project" {
			t.Errorf("default destination = %q, want project", result.Destination)
		}
	}
	for _, destination := range []string{`C:\`, `~\`, "D:"} {
		if _, err := c.Sync(ctx, local, &windows.SyncOptions{Destination: destination}); err == nil {
			t.Errorf("destination %q must fail: it names no folder of its own", destination)
		}
	}
	if want := []string{"App", "app", "project"}; !reflect.DeepEqual(rootNames(), want) {
		t.Errorf("root names = %v, want %v", rootNames(), want)
	}
	wantRequests := []string{
		"POST /folder-sync?path=C%3A%5Cwork%5CApp",
		"POST /folder-sync?path=~%5Capp",
		"POST /folder-sync?path=project",
	}
	if got := requests(); !reflect.DeepEqual(got, wantRequests) {
		t.Errorf("requests =\n%v\nwant\n%v", got, wantRequests)
	}
}
