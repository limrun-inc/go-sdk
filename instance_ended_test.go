package limrun_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/option"
)

// An instance that ran out of memory answers 404 on every reconnect. The
// instance's API record explains it, so the command must end with that reason
// at once instead of after the five-minute give-up window.
func TestCommandEndsWithTheReasonItsInstanceWasTerminated(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exec":
			fmt.Fprint(w, `{"execId":"run-1"}`)
		case "/v1/gradle_instances/gradle_test":
			fmt.Fprint(w, `{"metadata":{"id":"gradle_test"},"status":{"state":"terminated","terminationReason":"OutOfMemory"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := limrun.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("test"))
	instance := limrun.GradleInstance{}
	instance.Metadata.ID = "gradle_test"
	instance.Status.APIURL = server.URL
	instance.Status.Token = "token"
	gradle, err := client.GradleInstances.CreateClient(instance)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	process, err := gradle.Run(ctx, "true", nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := process.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := "instance gradle_test was terminated while the command was running (OutOfMemory)"
	if result.Incomplete == nil || result.Incomplete.Reason != "instance-ended" || result.Incomplete.Message != want {
		t.Fatalf("incomplete=%+v", result.Incomplete)
	}
}

// The API answers 404 for a running instance that the caller's key cannot see,
// so a missing record must not end the command.
func TestCommandKeepsWaitingWhenTheAPIDoesNotFindItsInstance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/exec" {
			fmt.Fprint(w, `{"execId":"run-1"}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"instance is not found"}`)
	}))
	defer server.Close()
	client := limrun.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("test"), option.WithMaxRetries(0))
	instance := limrun.GradleInstance{}
	instance.Metadata.ID = "gradle_test"
	instance.Status.APIURL = server.URL
	instance.Status.Token = "token"
	gradle, err := client.GradleInstances.CreateClient(instance)
	if err != nil {
		t.Fatal(err)
	}
	run, stop := context.WithCancel(context.Background())
	defer stop()
	process, err := gradle.Run(run, "true", nil)
	if err != nil {
		t.Fatal(err)
	}
	wait, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if result, err := process.Wait(wait); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("command ended early: result=%+v err=%v", result, err)
	}
}
