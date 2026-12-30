package limrun_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/option"
)

// saveServer streams each event with its data, then answers 404 as for an instance that is gone.
func saveServer(t *testing.T, path string, frames ...[2]string) limrun.Client {
	ended := len(frames) == 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ended {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Path != path || r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("request=%s accept=%s", r.URL, r.Header.Get("Accept"))
		}
		ended = true
		w.Header().Set("Content-Type", "text/event-stream")
		for _, f := range frames {
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", f[0], f[1])
		}
	}))
	t.Cleanup(server.Close)
	return limrun.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("key"))
}

func TestFollowSnapshotReportsTheSaveOutcome(t *testing.T) {
	frames := [][2]string{
		{"snapshot", `{}`},
		{"snapshot", `{"save":{"phase":"uploading"}}`},
		{"snapshot", `{"save":{"phase":"uploading"}}`},
		{"snapshot", `{"save":{"phase":"failed","reason":"transport","message":"no route"}}`},
	}
	ctx := context.Background()
	var phases []string
	opened := 0
	check := func(phase, reason, message string, gone bool, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if phase != "failed" || reason != "transport" || message != "no route" || gone {
			t.Errorf("outcome = %s/%s/%s gone=%v", phase, reason, message, gone)
		}
		if !reflect.DeepEqual(phases, []string{"", "uploading", "failed"}) || opened != 1 {
			t.Errorf("updates = %q, opened %d times", phases, opened)
		}
	}
	t.Run("macOS", func(t *testing.T) {
		phases, opened = nil, 0
		c := saveServer(t, "/v1/macos_instances/id_1/snapshot", frames...)
		got, err := c.MacosInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.MacosInstanceStatusSnapshot]{
			Timeout: 5 * time.Second,
			OnOpen:  func() { opened++ },
			OnUpdate: func(s limrun.MacosInstanceStatusSnapshot) {
				if s.Save == nil {
					phases = append(phases, "")
					return
				}
				phases = append(phases, s.Save.Phase)
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		check(got.Snapshot.Save.Phase, got.Snapshot.Save.Reason, got.Snapshot.Save.Message, got.Gone, err)
	})
	t.Run("Windows", func(t *testing.T) {
		phases, opened = nil, 0
		c := saveServer(t, "/v1/windows_instances/id_1/snapshot", frames...)
		got, err := c.WindowsInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.WindowsInstanceStatusSnapshot]{
			Timeout: 5 * time.Second,
			OnOpen:  func() { opened++ },
			OnUpdate: func(s limrun.WindowsInstanceStatusSnapshot) {
				if s.Save == nil {
					phases = append(phases, "")
					return
				}
				phases = append(phases, s.Save.Phase)
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		check(got.Snapshot.Save.Phase, got.Snapshot.Save.Reason, got.Snapshot.Save.Message, got.Gone, err)
	})
	t.Run("Chrome", func(t *testing.T) {
		phases, opened = nil, 0
		c := saveServer(t, "/v1/chrome_instances/id_1/snapshot", frames...)
		got, err := c.ChromeInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.ChromeInstanceStatusSnapshot]{
			Timeout: 5 * time.Second,
			OnOpen:  func() { opened++ },
			OnUpdate: func(s limrun.ChromeInstanceStatusSnapshot) {
				if s.Save == nil {
					phases = append(phases, "")
					return
				}
				phases = append(phases, s.Save.Phase)
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		check(got.Snapshot.Save.Phase, got.Snapshot.Save.Reason, got.Snapshot.Save.Message, got.Gone, err)
	})
}

func TestFollowSnapshotOfAnIosInstanceEndsWhenSaved(t *testing.T) {
	c := saveServer(t, "/v1/ios_instances/id_1/snapshot",
		[2]string{"snapshot", `{"restore":{"phase":"restored"},"save":{"phase":"idle"}}`},
		[2]string{"snapshot", `{"restore":{"phase":"restored"},"save":{"phase":"requested"}}`},
		[2]string{"snapshot", `{"restore":{"phase":"restored"},"save":{"phase":"saved","sizeBytes":42}}`})
	var phases []string
	got, err := c.IosInstances.FollowSnapshot(context.Background(), "id_1", limrun.SnapshotSaveFollowOptions[limrun.IosInstanceSnapshot]{
		Timeout:  5 * time.Second,
		OnUpdate: func(s limrun.IosInstanceSnapshot) { phases = append(phases, s.Save.Phase) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Gone || got.Snapshot.Save.Phase != "saved" || got.Snapshot.Save.SizeBytes == nil || *got.Snapshot.Save.SizeBytes != 42 {
		t.Errorf("outcome = %+v", got)
	}
	if !reflect.DeepEqual(phases, []string{"idle", "requested", "saved"}) {
		t.Errorf("updates = %q", phases)
	}
}

func TestFollowSnapshotReadsTheRecordedOutcomeOfAGoneInstance(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/ios_instances/id_1":
			_, _ = fmt.Fprint(w, `{"status":{"state":"terminated","deviceState":{"restore":{"phase":"empty"},"save":{"phase":"saved"}}}}`)
		case "/v1/chrome_instances/id_1":
			_, _ = fmt.Fprint(w, `{"status":{"state":"terminated","snapshot":{"save":{"phase":"failed","reason":"transport"}}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	c := limrun.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("key"))
	ios, err := c.IosInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.IosInstanceSnapshot]{})
	if err != nil || ios.Gone || ios.Snapshot.Save.Phase != "saved" {
		t.Errorf("iOS: %+v, %v", ios, err)
	}
	chrome, err := c.ChromeInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.ChromeInstanceStatusSnapshot]{})
	if err != nil || chrome.Gone || chrome.Snapshot.Save == nil || chrome.Snapshot.Save.Reason != "transport" {
		t.Errorf("Chrome: %+v, %v", chrome, err)
	}
}

func TestFollowSnapshotStopsReadingTheRecordedOutcomeAtTheTimeout(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/ios_instances/id_1" {
			<-release
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := limrun.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("key"))
	_, err := c.IosInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.IosInstanceSnapshot]{Timeout: 200 * time.Millisecond})
	var gone *limrun.SnapshotSaveGoneError
	if !errors.As(err, &gone) {
		t.Errorf("err = %v, want SnapshotSaveGoneError", err)
	}
}

func TestFollowSnapshotTellsAnUnknownOutcomeApart(t *testing.T) {
	ctx := context.Background()
	uploading := `{"save":{"phase":"uploading"}}`

	c := saveServer(t, "/v1/chrome_instances/id_1/snapshot", [2]string{"snapshot", uploading}, [2]string{"gone", uploading})
	got, err := c.ChromeInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.ChromeInstanceStatusSnapshot]{Timeout: 5 * time.Second})
	if err != nil || !got.Gone || got.Snapshot.Save == nil || got.Snapshot.Save.Phase != "uploading" {
		t.Errorf("an instance that left mid-save: %+v, %v", got, err)
	}

	c = saveServer(t, "/v1/chrome_instances/id_1/snapshot")
	_, err = c.ChromeInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.ChromeInstanceStatusSnapshot]{Timeout: 5 * time.Second})
	var gone *limrun.SnapshotSaveGoneError
	if !errors.As(err, &gone) {
		t.Errorf("an instance that was already gone: %v", err)
	}

	c = saveServer(t, "/v1/chrome_instances/id_1/snapshot", [2]string{"snapshot", uploading})
	_, err = c.ChromeInstances.FollowSnapshot(ctx, "id_1", limrun.SnapshotSaveFollowOptions[limrun.ChromeInstanceStatusSnapshot]{Timeout: 100 * time.Millisecond})
	var timedOut *limrun.SnapshotSaveTimeoutError
	if !errors.As(err, &timedOut) || timedOut.Phase != "uploading" {
		t.Errorf("a save that outlasts the wait: %v", err)
	}
}
