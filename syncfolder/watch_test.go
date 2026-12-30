package syncfolder

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestWatchSyncsAChangeMadeDuringTheFirstSync(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.txt")
	if err := os.WriteFile(file, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	second := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		switch requests.Add(1) {
		case 1:
			if err := os.WriteFile(file, []byte("two"), 0o644); err != nil {
				t.Error(err)
			}
			// Longer than the watcher waits for changes to settle.
			time.Sleep(700 * time.Millisecond)
		case 2:
			close(second)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	install := false
	result, err := Sync(t.Context(), dir, Options{APIURL: srv.URL, Token: "test", UDID: "test", BasisCacheDir: t.TempDir(), Install: &install, Watch: true})
	if err != nil {
		t.Fatal(err)
	}
	defer result.StopWatching()
	select {
	case <-second:
	case <-time.After(5 * time.Second):
		t.Fatal("the change made during the first sync was not sent")
	}
}

func TestWatchEndsWhenTheFirstSyncFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "disk full", http.StatusInsufficientStorage)
	}))
	defer srv.Close()
	install := false
	if _, err := Sync(t.Context(), dir, Options{APIURL: srv.URL, Token: "test", UDID: "test", BasisCacheDir: t.TempDir(), Install: &install, Watch: true}); err == nil {
		t.Fatal("Sync returned no error")
	}
	failed := requests.Load()
	if err := os.WriteFile(filepath.Join(dir, "app.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if got := requests.Load(); got != failed {
		t.Fatalf("an edit after the failure sent %d more requests", got-failed)
	}
}
