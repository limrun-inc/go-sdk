package ios

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/limrun-inc/go-sdk/internal/direct"
)

func TestPullSendsArchiveAndUnpacksAFolder(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	tw.WriteHeader(&tar.Header{Name: "logs/", Typeflag: tar.TypeDir, Mode: 0o755})
	tw.WriteHeader(&tar.Header{Name: "logs/a.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	tw.Write([]byte("a"))
	tw.WriteHeader(&tar.Header{Name: "current", Typeflag: tar.TypeSymlink, Linkname: "logs/a.txt"})
	tw.Close()
	folder := buf.Bytes()

	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/signaling" {
			conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		requests = append(requests, r.URL.RequestURI())
		switch r.URL.Query().Get("name") {
		case "Documents":
			w.Header().Set("Content-Type", "application/x-tar")
			_, _ = w.Write(folder)
		case "missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("bytes"))
		}
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL, "test", WithReconnect(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	ctx := context.Background()
	dir := t.TempDir()

	got, err := c.Pull(ctx, "Documents", dir, &ContainerTargetOptions{BundleID: "com.example", ContainerType: "data"})
	if err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(dir, "Documents")
	if *got != (PullResult{Path: docs, IsDirectory: true}) {
		t.Errorf("result = %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(docs, "current")); string(b) != "a" {
		t.Errorf("current = %q", b)
	}
	file := filepath.Join(dir, "photo.jpg")
	if got, err = c.Pull(ctx, "photo.jpg", file, nil); err != nil || *got != (PullResult{Path: file}) {
		t.Errorf("Pull = %+v, %v", got, err)
	}
	if b, _ := os.ReadFile(file); string(b) != "bytes" {
		t.Errorf("photo.jpg = %q", b)
	}
	_, err = c.Pull(ctx, "missing", filepath.Join(dir, "missing"), nil)
	var he *direct.HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusNotFound || he.Body != "not found" {
		t.Errorf("err = %v", err)
	}
	want := []string{
		"/files?bundleId=com.example&containerType=data&name=Documents&archive=tar&compression=zstd",
		"/files?name=photo.jpg&archive=tar&compression=zstd",
		"/files?name=missing&archive=tar&compression=zstd",
	}
	if !reflect.DeepEqual(requests, want) {
		t.Errorf("requests =\n%v\nwant\n%v", requests, want)
	}
}

func TestFileURLSendsSpaceAsPercent20(t *testing.T) {
	c := &Client{apiURL: "https://example.test/v1/ios_123"}
	got, err := c.fileURL("files", "name", "Library/Application Support/a+b.json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://example.test/v1/ios_123/files?name=Library%2FApplication%20Support%2Fa%2Bb.json"; got != want {
		t.Fatalf("fileURL = %q, want %q", got, want)
	}
}
