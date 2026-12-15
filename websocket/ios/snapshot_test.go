package ios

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

	"github.com/limrun-inc/go-sdk/internal/direct"
)

func snapshotClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &Client{apiURL: srv.URL, token: "t", httpClient: http.DefaultClient}
}

func TestRestoreSnapshotFollowsTheStream(t *testing.T) {
	encryptionKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	var calls []string
	var posted map[string]any
	c := snapshotClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path+" "+r.Header.Get("Accept")+" "+r.Header.Get("Authorization"))
		save := `"save":{"phase":"idle"}`
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &posted)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"restore":{"phase":"downloading","key":"app"},`+save+`}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, restore := range []string{
			`{"phase":"downloading","key":"app"}`,
			`{"phase":"restored","key":"app","bytes":100,"durationMs":900}`,
		} {
			_, _ = fmt.Fprintf(w, "event: snapshot\ndata: {\"restore\":%s,%s}\n\n", restore, save)
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})

	var updates []string
	result, err := c.RestoreSnapshot(context.Background(), RestoreSnapshotOptions{
		Key:           "app",
		EncryptionKey: encryptionKey,
		OnUpdate:      func(s SnapshotRequestStatus) { updates = append(updates, s.Restore.Phase) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Restore.Phase != "restored" || result.Restore.Key != "app" || *result.Restore.Bytes != 100 || result.Save.Phase != "idle" {
		t.Errorf("result = %+v", *result)
	}
	// The answer to the request and the stream's first event are the same state, reported once.
	if want := []string{"downloading", "restored"}; !reflect.DeepEqual(updates, want) {
		t.Errorf("updates = %v, want %v", updates, want)
	}
	if want := []string{"POST /snapshot  Bearer t", "GET /snapshot text/event-stream Bearer t"}; !reflect.DeepEqual(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	if want := map[string]any{"key": "app", "encryptionKey": encryptionKey}; !reflect.DeepEqual(posted, want) {
		t.Errorf("posted = %v, want %v", posted, want)
	}
}

func TestRestoreSnapshotEndsOnAFailedKey(t *testing.T) {
	// A wrong encryption key ends the restore; the caller decides whether to try another.
	c := snapshotClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"restore":{"phase":"failed","reason":"key_mismatch","key":"app"},"save":{"phase":"idle"}}`)
	})
	result, err := c.RestoreSnapshot(context.Background(), RestoreSnapshotOptions{Key: "app", EncryptionKey: "a2V5", Timeout: 5 * time.Second})
	if err != nil || result.Restore.Phase != "failed" || result.Restore.Reason != "key_mismatch" {
		t.Fatalf("RestoreSnapshot = %+v, %v", result, err)
	}
}

func TestRestoreSnapshotErrors(t *testing.T) {
	ctx := context.Background()
	encryptionKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("s", 32)))

	older := snapshotClient(t, http.NotFoundHandler().ServeHTTP)
	if _, err := older.RestoreSnapshot(ctx, RestoreSnapshotOptions{Key: "app", EncryptionKey: encryptionKey}); !errors.Is(err, ErrSnapshotRequestUnavailable) {
		t.Errorf("RestoreSnapshot on an older image = %v, want ErrSnapshotRequestUnavailable", err)
	}

	taken := snapshotClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "the instance's snapshot request already named another key", http.StatusConflict)
	})
	_, err := taken.RestoreSnapshot(ctx, RestoreSnapshotOptions{Key: "other", EncryptionKey: encryptionKey})
	var refused *direct.HTTPError
	if !errors.As(err, &refused) || refused.Status != http.StatusConflict || !strings.Contains(err.Error(), "another key") {
		t.Errorf("RestoreSnapshot with another key = %v, want the 409 and its reason", err)
	}
	if err != nil && strings.Contains(err.Error(), encryptionKey) {
		t.Errorf("error %q repeats the encryption key", err)
	}

	slow := snapshotClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"restore":{"phase":"downloading"},"save":{"phase":"idle"}}`)
	})
	last, err := slow.RestoreSnapshot(ctx, RestoreSnapshotOptions{Key: "app", Timeout: 1500 * time.Millisecond})
	var timeout *SnapshotTimeoutError
	if !errors.As(err, &timeout) || timeout.Snapshot == nil || timeout.Snapshot.Restore.Phase != "downloading" || last == nil {
		t.Errorf("RestoreSnapshot past its timeout = %+v, %v", last, err)
	}
}
