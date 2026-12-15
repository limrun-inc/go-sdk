package daemonsnapshot_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/limrun-inc/go-sdk/internal/apierror"
	"github.com/limrun-inc/go-sdk/internal/daemonsnapshot"
	"github.com/limrun-inc/go-sdk/internal/direct"
)

type status struct {
	Phase string `json:"phase"`
	Done  int64  `json:"done"`
}

func follow(t *testing.T, srv *httptest.Server) ([]status, error) {
	t.Helper()
	var seen []status
	err := daemonsnapshot.Follow(context.Background(), direct.Client{URL: srv.URL, Token: "t"}, map[string]string{"key": "k"}, func(s status) bool {
		seen = append(seen, s)
		return s.Phase == "restored"
	})
	return seen, err
}

func TestFollowReadsAnOlderDaemonsJSONAgain(t *testing.T) {
	var gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"phase":"pending"}`))
			return
		}
		// An image from before the stream ignores Accept and answers JSON.
		if gets.Add(1) < 2 {
			_, _ = w.Write([]byte(`{"phase":"downloading"}`))
			return
		}
		_, _ = w.Write([]byte(`{"phase":"restored"}`))
	}))
	defer srv.Close()
	seen, err := follow(t, srv)
	want := []status{{Phase: "pending"}, {Phase: "downloading"}, {Phase: "restored"}}
	if err != nil || !reflect.DeepEqual(seen, want) {
		t.Fatalf("Follow = %+v, %v; want %+v", seen, err, want)
	}
}

func TestFollowOpensAnEndedStreamAgain(t *testing.T) {
	var gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"phase":"pending"}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		n := gets.Add(1)
		phase := "downloading"
		if n > 1 {
			phase = "restored"
		}
		// Other event types and comments are not statuses.
		_, _ = fmt.Fprintf(w, ": keepalive\n\nevent: other\ndata: {}\n\nevent: snapshot\ndata: {\"phase\":%q,\"done\":%d}\n\n", phase, n)
	}))
	defer srv.Close()
	seen, err := follow(t, srv)
	want := []status{{Phase: "pending"}, {Phase: "downloading", Done: 1}, {Phase: "restored", Done: 2}}
	if err != nil || !reflect.DeepEqual(seen, want) {
		t.Fatalf("Follow = %+v, %v; want %+v", seen, err, want)
	}
}

func TestFollowReportsAnUnavailableDaemon(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := follow(t, srv); !errors.Is(err, daemonsnapshot.ErrUnavailable) {
		t.Fatalf("Follow = %v, want ErrUnavailable", err)
	}
}

func TestFollowReturnsTheDaemonsReason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "encryptionKey must be 32 bytes", http.StatusBadRequest)
	}))
	defer srv.Close()
	_, err := follow(t, srv)
	if !direct.IsHTTPError(err, http.StatusBadRequest) {
		t.Fatalf("Follow = %v, want the 400", err)
	}
}

func TestFollowDoesNotCallAMissingStatusUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"phase":"pending"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	// The request was taken, so the caller must not send it again another way.
	// Nor is the instance gone, so the error is not the REST client's 404.
	_, err := follow(t, srv)
	var missing *apierror.Error
	if err == nil || errors.Is(err, daemonsnapshot.ErrUnavailable) || errors.As(err, &missing) || !strings.Contains(err.Error(), "404") {
		t.Fatalf("Follow = %v, want a plain error naming the 404", err)
	}
}
