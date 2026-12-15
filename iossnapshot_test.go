package limrun_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/option"
)

func TestIosSnapshotCreateUsesTheWireContract(t *testing.T) {
	var sent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/ios_instances" || r.URL.Query().Get("wait") != "true" {
			t.Errorf("request=%s", r.URL)
		}
		body, _ := io.ReadAll(r.Body)
		sent = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"id":"ios_1"},"spec":{"region":"us-west","inactivityTimeout":"3m"},` +
			`"status":{"state":"ready","deviceState":{"restore":{"phase":"failed","message":"iOS version mismatch"},"save":{"phase":"disabled"}}}}`))
	}))
	defer server.Close()
	client := limrun.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("test"))
	instance, err := client.IosInstances.New(context.Background(), limrun.IosInstanceNewParams{
		Wait: limrun.Bool(true),
		Spec: limrun.IosInstanceNewParamsSpec{Snapshot: &limrun.IosSnapshotConfig{Key: "myapp-signed-in"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Spec map[string]json.RawMessage `json:"spec"`
	}
	if err := json.Unmarshal([]byte(sent), &body); err != nil {
		t.Fatal(err)
	}
	if got := string(body.Spec["deviceState"]); got != `{"key":"myapp-signed-in"}` {
		t.Errorf("spec.deviceState=%s in %s", got, sent)
	}
	if _, ok := body.Spec["snapshot"]; ok {
		t.Errorf("spec.snapshot leaked onto the wire: %s", sent)
	}
	snapshot := instance.Status.Snapshot
	if !instance.Status.JSON.Snapshot.Valid() || snapshot.Restore.Phase != "failed" ||
		snapshot.Restore.Message != "iOS version mismatch" || snapshot.Save.Phase != "disabled" {
		t.Errorf("status.snapshot=%+v", snapshot)
	}
}

func TestIosInstanceWithoutSnapshotHasNoSnapshotStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var sent struct {
			Spec map[string]json.RawMessage `json:"spec"`
		}
		_ = json.Unmarshal(body, &sent)
		if _, ok := sent.Spec["deviceState"]; ok {
			t.Errorf("unexpected deviceState in %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"metadata":{"id":"ios_1"},"spec":{"region":"us-west","inactivityTimeout":"3m"},"status":{"state":"ready"}}`))
	}))
	defer server.Close()
	client := limrun.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("test"))
	instance, err := client.IosInstances.New(context.Background(), limrun.IosInstanceNewParams{})
	if err != nil {
		t.Fatal(err)
	}
	if instance.Status.JSON.Snapshot.Valid() {
		t.Errorf("status.snapshot reported without a snapshot: %+v", instance.Status.Snapshot)
	}
}
