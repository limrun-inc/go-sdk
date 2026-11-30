package macos_test

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/klauspost/compress/zstd"
	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/macos"
	"github.com/limrun-inc/go-sdk/syncfolder"
)

// fileGuest stands in for limacvm's file routes; the signaling WebSocket only
// lets NewClient connect.
func fileGuest(t *testing.T, handle http.HandlerFunc) *macos.Client {
	t.Helper()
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
		if r.Header.Get("Authorization") != "Bearer control" {
			t.Errorf("%s %s: Authorization = %q", r.Method, r.URL, r.Header.Get("Authorization"))
		}
		handle(w, r)
	}))
	t.Cleanup(srv.Close)
	return connect(t, srv.URL)
}

type syncManifest struct {
	RootName string `json:"rootName"`
	Install  *bool  `json:"install"`
	Files    []struct {
		Path string  `json:"path"`
		Link *string `json:"link"`
	} `json:"files"`
}

func readManifest(t *testing.T, r *http.Request) syncManifest {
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
	var m syncManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSyncPostsToFolderSync(t *testing.T) {
	local := filepath.Join(t.TempDir(), "project")
	os.MkdirAll(filepath.Join(local, "src"), 0o755)
	os.WriteFile(filepath.Join(local, "src", "main.go"), []byte("package main"), 0o644)
	os.Symlink("src/main.go", filepath.Join(local, "entry"))

	var mu sync.Mutex
	var paths []string
	var manifests []syncManifest
	mac := fileGuest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/folder-sync" {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		m := readManifest(t, r)
		mu.Lock()
		paths = append(paths, r.URL.Query().Get("path"))
		manifests = append(manifests, m)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	ctx := context.Background()
	var completed int
	result, err := mac.Sync(ctx, local, &macos.SyncOptions{BasisCacheDir: t.TempDir(), OnSyncComplete: func(syncfolder.CompleteEvent) { completed++ }})
	if err != nil {
		t.Fatal(err)
	}
	if result.Destination != "project" || result.BytesSent != int64(len("package main")) || result.StopWatching != nil || completed != 1 {
		t.Errorf("result = %+v, completed = %d", result, completed)
	}
	if _, err := mac.Sync(ctx, local, &macos.SyncOptions{Destination: "/Users/limrun/work/app/", BasisCacheDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"project", "/Users/limrun/work/app"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
	// A shared cache still keeps each destination's basis apart: a new
	// destination gets every file.
	shared := t.TempDir()
	if _, err := mac.Sync(ctx, local, &macos.SyncOptions{Destination: "one", BasisCacheDir: shared}); err != nil {
		t.Fatal(err)
	}
	second, err := mac.Sync(ctx, local, &macos.SyncOptions{Destination: "two", BasisCacheDir: shared})
	if err != nil || second.BytesSent != int64(len("package main")) {
		t.Errorf("second destination = %+v, %v", second, err)
	}
	// A cache inside the synced folder stays out of the walk, every
	// destination's folder in it.
	inside := filepath.Join(local, ".limsync")
	for _, destination := range []string{"three", "four"} {
		if _, err := mac.Sync(ctx, local, &macos.SyncOptions{Destination: destination, BasisCacheDir: inside}); err != nil {
			t.Fatal(err)
		}
	}
	var synced []string
	for _, f := range manifests[len(manifests)-1].Files {
		synced = append(synced, f.Path)
	}
	sort.Strings(synced)
	if want := []string{"entry", "src/main.go"}; !reflect.DeepEqual(synced, want) {
		t.Errorf("files = %v, want %v", synced, want)
	}
	for i, want := range []string{"project", "app"} {
		m := manifests[i]
		if m.RootName != want || m.Install == nil || *m.Install {
			t.Errorf("manifest %d: rootName = %q, install = %v", i, m.RootName, m.Install)
		}
		files := map[string]string{}
		for _, f := range m.Files {
			files[f.Path] = ""
			if f.Link != nil {
				files[f.Path] = *f.Link
			}
		}
		if want := map[string]string{"entry": "src/main.go", "src/main.go": ""}; !reflect.DeepEqual(files, want) {
			t.Errorf("manifest %d: files = %v, want %v", i, files, want)
		}
	}
	if _, err := mac.Sync(ctx, local, &macos.SyncOptions{Destination: "~"}); err == nil {
		t.Error("a destination without a folder name must fail")
	}
}

func TestSyncCarriesTheInstanceError(t *testing.T) {
	local := t.TempDir()
	os.WriteFile(filepath.Join(local, "a"), []byte("a"), 0o644)
	mac := fileGuest(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"rootName must match the destination"}`))
	})
	_, err := mac.Sync(context.Background(), local, &macos.SyncOptions{BasisCacheDir: t.TempDir()})
	var he *limrun.DirectInstanceHTTPError
	if !errors.As(err, &he) || he.Status != http.StatusBadRequest || he.Body != "rootName must match the destination" {
		t.Errorf("err = %v", err)
	}
}

func TestFileRoutes(t *testing.T) {
	var mu sync.Mutex
	var got []string
	var pushed string
	mac := fileGuest(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/files":
			if r.Header.Get("Content-Encoding") != "zstd" {
				t.Errorf("Content-Encoding = %q", r.Header.Get("Content-Encoding"))
			}
			decoder, _ := zstd.NewReader(r.Body)
			b, _ := io.ReadAll(decoder)
			decoder.Close()
			pushed = string(b)
			_, _ = w.Write([]byte(`{"path":"/Users/limrun/Desktop/notes.txt"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/files/list":
			_, _ = w.Write([]byte(`{"entries":[{"name":"a","path":"Desktop/a","isDirectory":true},{"name":"b.txt","path":"Desktop/b.txt","isDirectory":false,"size":3}]}`))
		case r.Method == http.MethodDelete && r.URL.Query().Get("path") == "missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"no such file"}`))
		case r.Method == http.MethodDelete:
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	ctx := context.Background()
	local := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(local, []byte("hello"), 0o644)
	remote, err := mac.PushFile(ctx, local, "Desktop/notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	if remote != "/Users/limrun/Desktop/notes.txt" || pushed != "hello" {
		t.Errorf("remote = %q, pushed = %q", remote, pushed)
	}
	entries, err := mac.ListFiles(ctx, "Desktop")
	if err != nil {
		t.Fatal(err)
	}
	size := int64(3)
	want := []macos.FileEntry{{Name: "a", Path: "Desktop/a", IsDirectory: true}, {Name: "b.txt", Path: "Desktop/b.txt", Size: &size}}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("entries = %+v", entries)
	}
	if _, err := mac.ListFiles(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if err := mac.DeleteFile(ctx, "sync/my app"); err != nil {
		t.Fatal(err)
	}
	err = mac.DeleteFile(ctx, "missing")
	var he *limrun.DirectInstanceHTTPError
	if !errors.As(err, &he) || he.Status != http.StatusNotFound || he.Body != "no such file" {
		t.Errorf("err = %v", err)
	}
	wantRequests := []string{
		"PUT /files?path=Desktop%2Fnotes.txt",
		"GET /files/list?path=Desktop",
		"GET /files/list",
		"DELETE /files?path=sync%2Fmy+app",
		"DELETE /files?path=missing",
	}
	if !reflect.DeepEqual(got, wantRequests) {
		t.Errorf("requests =\n%v\nwant\n%v", got, wantRequests)
	}
}

func TestPullWritesAFileOrUnpacksAFolder(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range []*tar.Header{
		{Name: "src/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "src/deep/main.go", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
		{Name: "entry", Typeflag: tar.TypeSymlink, Linkname: "src/deep/main.go"},
	} {
		tw.WriteHeader(h)
		if h.Size > 0 {
			tw.Write([]byte("code"))
		}
	}
	tw.Close()
	folder := buf.Bytes()
	buf = bytes.Buffer{}
	tw = tar.NewWriter(&buf)
	tw.WriteHeader(&tar.Header{Name: "../escape", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	tw.Write([]byte("x"))
	tw.Close()
	malicious := buf.Bytes()

	var requests []string
	mac := fileGuest(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.RequestURI())
		switch r.URL.Query().Get("path") {
		case "sync/project":
			// The folder comes compressed, as the guest sends it; the file below
			// comes as a server that predates compression sends it.
			w.Header().Set("Content-Type", "application/x-tar")
			w.Header().Set("X-Limrun-Compression", "zstd")
			encoder, _ := zstd.NewWriter(w)
			_, _ = encoder.Write(folder)
			encoder.Close()
		case "evil":
			w.Header().Set("Content-Type", "application/x-tar")
			_, _ = w.Write(malicious)
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"no such file"}`))
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("log line"))
		}
	})
	ctx := context.Background()
	dir := t.TempDir()

	file := filepath.Join(dir, "out.log")
	got, err := mac.Pull(ctx, "Library/Logs/app.log", file)
	if err != nil {
		t.Fatal(err)
	}
	if *got != (macos.PullResult{Path: file}) {
		t.Errorf("result = %+v", got)
	}
	if b, _ := os.ReadFile(file); string(b) != "log line" {
		t.Errorf("file = %q", b)
	}

	// An existing folder gets the pull inside it, under the remote's name.
	got, err = mac.Pull(ctx, "sync/project", dir)
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(dir, "project")
	if *got != (macos.PullResult{Path: project, IsDirectory: true}) {
		t.Errorf("result = %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(project, "src/deep/main.go")); string(b) != "code" {
		t.Errorf("main.go = %q", b)
	}
	if link, _ := os.Readlink(filepath.Join(project, "entry")); link != "src/deep/main.go" {
		t.Errorf("entry -> %q", link)
	}
	got, err = mac.Pull(ctx, "Library/Logs/app.log", dir)
	if err != nil || got.Path != filepath.Join(dir, "app.log") {
		t.Errorf("Pull into a folder = %+v, %v", got, err)
	}

	if _, err := mac.Pull(ctx, "evil", filepath.Join(dir, "evil")); err == nil {
		t.Error("a tar entry outside the folder must fail the pull")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape")); err == nil {
		t.Error("the malicious entry was written")
	}
	_, err = mac.Pull(ctx, "/missing", filepath.Join(dir, "missing"))
	var he *limrun.DirectInstanceHTTPError
	if !errors.As(err, &he) || he.Status != http.StatusNotFound || he.Body != "no such file" {
		t.Errorf("err = %v", err)
	}
	want := []string{
		"/files?path=Library%2FLogs%2Fapp.log&archive=tar&compression=zstd",
		"/files?path=sync%2Fproject&archive=tar&compression=zstd",
		"/files?path=Library%2FLogs%2Fapp.log&archive=tar&compression=zstd",
		"/files?path=evil&archive=tar&compression=zstd",
		"/files?path=%2Fmissing&archive=tar&compression=zstd",
	}
	if !reflect.DeepEqual(requests, want) {
		t.Errorf("requests =\n%v\nwant\n%v", requests, want)
	}
}
