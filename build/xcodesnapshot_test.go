package build_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/limrun-inc/go-sdk/build"
)

// limbuild answers POST /snapshot with its status, then GET /snapshot with one JSON status a call.
func TestXcodeRestoreSnapshotSendsOnlyTheKeyAndReadsLikeGetCache(t *testing.T) {
	encryptionKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	var calls []string
	var posted map[string]any
	reports := []string{
		`{"restore":{"phase":"restoring"},"save":{"phase":"idle"}}`,
		`{"restore":{"phase":"extracting","key":"app","source":"direct"},"save":{"phase":"idle"}}`,
		`{"restore":{"phase":"restored","key":"app","source":"direct","bytes":100},"save":{"phase":"requested","key":"app","reason":"save_deadline"}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &posted)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reports[0]))
		reports = reports[1:]
	}))
	defer srv.Close()

	var phases []string
	result, err := build.NewXcodeClient(srv.URL, "xcode-token").RestoreSnapshot(context.Background(), build.XcodeSnapshotRestoreOptions{
		EncryptionKey: encryptionKey,
		OnUpdate:      func(s build.XcodeInstanceSnapshot) { phases = append(phases, s.Restore.Phase) },
	})
	if err != nil {
		t.Fatal(err)
	}
	// Director renames the same phases, reasons and sources when it mirrors the report.
	if want := []string{"placing", "materializing", "restored"}; !reflect.DeepEqual(phases, want) {
		t.Errorf("phases = %v, want %v", phases, want)
	}
	if r := result.Restore; r.MatchedKey != "app" || r.Source != "tigris" || *r.Bytes != 100 {
		t.Errorf("restore = %+v", r)
	}
	if s := result.Save; s.Phase != "quiescing" || s.SnapshotKey != "app" || s.Reason != "publish_deadline" {
		t.Errorf("save = %+v", s)
	}
	if want := map[string]any{"encryptionKey": encryptionKey}; !reflect.DeepEqual(posted, want) {
		t.Errorf("posted = %v, want %v", posted, want)
	}
	if calls[0] != "POST /snapshot Bearer xcode-token" || calls[1] != "GET /snapshot Bearer xcode-token" {
		t.Errorf("calls = %q", calls)
	}
}

// An image from before encrypted Xcode snapshots serves GET /snapshot only, so it answers 405.
func TestXcodeRestoreSnapshotOnAnOlderImage(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusMethodNotAllowed} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		_, err := build.NewXcodeClient(srv.URL, "t").RestoreSnapshot(context.Background(), build.XcodeSnapshotRestoreOptions{EncryptionKey: "k"})
		srv.Close()
		if !errors.Is(err, build.ErrXcodeSnapshotRequestUnavailable) {
			t.Errorf("%d: err = %v, want ErrXcodeSnapshotRequestUnavailable", status, err)
		}
	}
}

func TestXcodeRestoreSnapshotRefusalNeverRepeatsTheKey(t *testing.T) {
	encryptionKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("s", 32)))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "the instance already holds another encryption key", http.StatusConflict)
	}))
	defer srv.Close()
	_, err := build.NewXcodeClient(srv.URL, "t").RestoreSnapshot(context.Background(), build.XcodeSnapshotRestoreOptions{EncryptionKey: encryptionKey})
	if err == nil || errors.Is(err, build.ErrXcodeSnapshotRequestUnavailable) || strings.Contains(err.Error(), encryptionKey) {
		t.Errorf("err = %v", err)
	}
}
