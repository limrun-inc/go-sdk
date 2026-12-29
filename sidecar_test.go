package limrun_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/option"
)

func TestCreateAsksForAgentDeviceAndReturnsItsURLAndTheAdapter(t *testing.T) {
	const (
		agentDeviceURL = "https://device.example.test/agent-device"
		t3codeURL      = "https://device.example.test/adapters/t3code"
	)
	var path, body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(data)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"instance"},"spec":{},"status":{"state":"ready",`+
			`"sidecar":{"agentDevice":{"url":"`+agentDeviceURL+`","version":"0.22.0"}},`+
			`"adapters":{"t3code":{"url":"`+t3codeURL+`"}}}}`)
	}))
	defer server.Close()
	client := limrun.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("key"))
	sidecar := limrun.InstanceSidecar{AgentDevice: limrun.InstanceSidecarAgentDevice{
		Enabled: limrun.Bool(true), Version: limrun.String("0.22.0"),
	}}

	check := func(wantPath string, status limrun.InstanceSidecarStatus, adapters limrun.InstanceAdapters) {
		t.Helper()
		if want := `{"spec":{"sidecar":{"agentDevice":{"enabled":true,"version":"0.22.0"}}}}`; path != wantPath || body != want {
			t.Fatalf("sent %s to %s, want %s to %s", body, path, want, wantPath)
		}
		if status.AgentDevice.URL != agentDeviceURL || adapters.T3code.URL != t3codeURL {
			t.Fatalf("got agent-device %q and T3 Code %q", status.AgentDevice.URL, adapters.T3code.URL)
		}
	}
	ios, err := client.IosInstances.New(context.Background(), limrun.IosInstanceNewParams{
		Spec: limrun.IosInstanceNewParamsSpec{Sidecar: sidecar},
	})
	if err != nil {
		t.Fatal(err)
	}
	check("/v1/ios_instances", ios.Status.Sidecar, ios.Status.Adapters)
	android, err := client.AndroidInstances.New(context.Background(), limrun.AndroidInstanceNewParams{
		Spec: limrun.AndroidInstanceNewParamsSpec{Sidecar: sidecar},
	})
	if err != nil {
		t.Fatal(err)
	}
	check("/v1/android_instances", android.Status.Sidecar, android.Status.Adapters)
}
