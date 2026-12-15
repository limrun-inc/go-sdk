package build_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/limrun-inc/go-sdk/build"
)

func TestGradleRestoreSnapshotFollowsTheStream(t *testing.T) {
	encryptionKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	var calls []string
	var posted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path+" "+r.Header.Get("Accept")+" "+r.Header.Get("Authorization"))
		save := `"save":{"phase":"idle"}`
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &posted)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"restore":{"phase":"restoring"},` + save + `}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for i, restore := range []string{
			`{"phase":"restoring"}`,
			`{"phase":"downloading","key":"app","bytes":100,"doneBytes":40}`,
			`{"phase":"restored","key":"app","bytes":100,"doneBytes":100}`,
		} {
			_, _ = fmt.Fprintf(w, "id: %d\nevent: snapshot\ndata: {\"restore\":%s,%s}\n\n", i+1, restore, save)
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()

	var updates []string
	result, err := build.NewGradleClient(srv.URL, "gradle-token").RestoreSnapshot(context.Background(), build.GradleSnapshotRestoreOptions{
		Key:           "app",
		EncryptionKey: encryptionKey,
		OnUpdate: func(s build.GradleInstanceSnapshot) {
			done := int64(0)
			if s.Restore.DoneBytes != nil {
				done = *s.Restore.DoneBytes
			}
			updates = append(updates, fmt.Sprintf("%s %d", s.Restore.Phase, done))
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Restore.Phase != "restored" || result.Restore.MatchedKey != "app" || *result.Restore.DoneBytes != 100 || *result.Restore.Bytes != 100 {
		t.Errorf("result = %+v", result.Restore)
	}
	// An older image's single restoring phase reads as downloading, and repeats are reported once.
	if want := []string{"downloading 0", "downloading 40", "restored 100"}; !reflect.DeepEqual(updates, want) {
		t.Errorf("updates = %v, want %v", updates, want)
	}
	if want := []string{"POST /snapshot  Bearer gradle-token", "GET /snapshot text/event-stream Bearer gradle-token"}; !reflect.DeepEqual(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	if want := map[string]any{"key": "app", "encryptionKey": encryptionKey}; !reflect.DeepEqual(posted, want) {
		t.Errorf("posted = %v, want %v", posted, want)
	}
}

func TestGradleRestoreSnapshotErrors(t *testing.T) {
	ctx := context.Background()
	missing := httptest.NewServer(http.NotFoundHandler())
	defer missing.Close()
	if _, err := build.NewGradleClient(missing.URL, "t").RestoreSnapshot(ctx, build.GradleSnapshotRestoreOptions{Key: "app"}); !errors.Is(err, build.ErrGradleSnapshotRequestUnavailable) {
		t.Errorf("RestoreSnapshot on an older image = %v, want ErrGradleSnapshotRequestUnavailable", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"restore":{"phase":"downloading"},"save":{"phase":"idle"}}`))
	}))
	defer slow.Close()
	last, err := build.NewGradleClient(slow.URL, "t").RestoreSnapshot(ctx, build.GradleSnapshotRestoreOptions{Key: "app", Timeout: 1500 * time.Millisecond})
	var timeout *build.GradleSnapshotTimeoutError
	if !errors.As(err, &timeout) || timeout.Snapshot == nil || timeout.Snapshot.Restore.Phase != "downloading" || last == nil {
		t.Errorf("RestoreSnapshot past its timeout = %+v, %v", last, err)
	}
}
