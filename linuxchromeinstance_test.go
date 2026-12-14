package limrun_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/option"
)

// TestLinuxChromeInstanceRoutes checks the routes, query parameters, list cursor and
// conditional update against a local server, like the TypeScript SDK's test.
func TestLinuxChromeInstanceRoutes(t *testing.T) {
	const instance = `{"metadata":{"id":"linuxchrome_eu_01h","organizationId":"org","createdAt":"2026-12-14T00:00:00Z","name":"u/u1/chrome"},` +
		`"spec":{"region":"eu","inactivityTimeout":"3m"},` +
		`"status":{"state":"ready","apiUrl":"https://example.test/v1/linuxchrome_eu_01h/api","token":"control",` +
		`"endpointWebSocketUrl":"wss://example.test/v1/linuxchrome_eu_01h/endpointWebSocket","streamToken":"stream"}}`
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		q := r.URL.Query()
		switch {
		case r.Method == http.MethodPost:
			if q.Get("wait") != "true" || q.Get("reuseIfExists") != "true" {
				t.Errorf("create query=%s", r.URL.RawQuery)
			}
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if string(body["metadata"]) != `{"name":"u/u1/chrome","labels":{"env":"test"}}` || string(body["spec"]) != `{"inactivityTimeout":"5m","jurisdiction":"eu"}` {
				t.Errorf("create body=%v", body)
			}
		case r.Method == http.MethodGet && r.URL.Path == "/v1/linux_chrome_instances":
			if q.Get("state") != "ready" || q.Get("labelSelector") != "env=test" {
				t.Errorf("list query=%s", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			if q.Has("startingAfter") {
				if q.Get("startingAfter") != "linuxchrome_eu_01h" {
					t.Errorf("cursor=%s", r.URL.RawQuery)
				}
				w.Write([]byte(`[]`))
			} else {
				w.Write([]byte("[" + instance + "]"))
			}
			return
		case r.Method == http.MethodPatch:
			if r.Header.Get("If-Match") != `"v1"` {
				t.Errorf("If-Match=%s", r.Header.Get("If-Match"))
			}
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if len(body) != 2 || string(body["metadata"]) != `{"labels":{}}` || string(body["spec"]) != `{"role":{"permissions":[]}}` {
				t.Errorf("update body=%v", body)
			}
			w.WriteHeader(http.StatusNoContent)
			return
		case r.Method == http.MethodDelete:
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(instance))
	}))
	defer srv.Close()
	client := limrun.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"))
	ctx := context.Background()

	created, err := client.LinuxChromeInstances.New(ctx, limrun.LinuxChromeInstanceNewParams{
		Wait:          limrun.Bool(true),
		ReuseIfExists: limrun.Bool(true),
		Metadata:      limrun.LinuxChromeInstanceNewParamsMetadata{Name: limrun.String("u/u1/chrome"), Labels: map[string]string{"env": "test"}},
		Spec:          limrun.LinuxChromeInstanceNewParamsSpec{InactivityTimeout: limrun.String("5m"), Jurisdiction: "eu"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Status.APIURL != "https://example.test/v1/linuxchrome_eu_01h/api" || created.Status.Token != "control" ||
		created.Status.EndpointWebSocketURL != "wss://example.test/v1/linuxchrome_eu_01h/endpointWebSocket" ||
		created.Status.StreamToken != "stream" || created.Metadata.Name != "u/u1/chrome" {
		t.Errorf("created=%s", created.RawJSON())
	}

	var listed []string
	pages := client.LinuxChromeInstances.ListAutoPaging(ctx, limrun.LinuxChromeInstanceListParams{State: limrun.String("ready"), LabelSelector: limrun.String("env=test")})
	for pages.Next() {
		listed = append(listed, pages.Current().Metadata.ID)
	}
	if err := pages.Err(); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0] != "linuxchrome_eu_01h" {
		t.Errorf("listed=%v", listed)
	}

	if _, err := client.LinuxChromeInstances.Get(ctx, "linuxchrome_eu_01h"); err != nil {
		t.Fatal(err)
	}
	if err := client.LinuxChromeInstances.Update(ctx, "linuxchrome_eu_01h", limrun.LinuxChromeInstanceUpdateParams{
		IfMatch:  `"v1"`,
		Metadata: limrun.LinuxChromeInstanceUpdateParamsMetadata{Labels: map[string]string{}},
		Spec:     limrun.LinuxChromeInstanceUpdateParamsSpec{Role: limrun.LinuxChromeInstanceUpdateParamsSpecRole{Permissions: []string{}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := client.LinuxChromeInstances.Delete(ctx, "linuxchrome_eu_01h"); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"POST /v1/linux_chrome_instances",
		"GET /v1/linux_chrome_instances",
		"GET /v1/linux_chrome_instances",
		"GET /v1/linux_chrome_instances/linuxchrome_eu_01h",
		"PATCH /v1/linux_chrome_instances/linuxchrome_eu_01h",
		"DELETE /v1/linux_chrome_instances/linuxchrome_eu_01h",
	}
	if len(calls) != len(want) {
		t.Fatalf("calls=%v", calls)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("call %d=%s, want %s", i, calls[i], want[i])
		}
	}
}
