package limrun_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/internal/testutil"
	"github.com/limrun-inc/go-sdk/option"
)

func TestWindowsInstanceNewWithOptionalParams(t *testing.T) {
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := limrun.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
	)
	_, err := client.WindowsInstances.New(context.TODO(), limrun.WindowsInstanceNewParams{
		ReuseIfExists: limrun.Bool(true),
		Wait:          limrun.Bool(true),
		Metadata: limrun.WindowsInstanceNewParamsMetadata{
			DisplayName: limrun.String("displayName"),
			Labels: map[string]string{
				"foo": "string",
			},
			Name: limrun.String("u/u123/preview"),
		},
		Spec: limrun.WindowsInstanceNewParamsSpec{
			Clues: []limrun.WindowsInstanceNewParamsSpecClue{{
				Kind:     "ClientIP",
				ClientIP: limrun.String("clientIp"),
			}},
			HardTimeout:       limrun.String("hardTimeout"),
			InactivityTimeout: limrun.String("inactivityTimeout"),
			Jurisdiction:      "us",
			Role: limrun.WindowsInstanceNewParamsSpecRole{
				Permissions: []string{"string"},
			},
		},
	})
	if err != nil {
		var apierr *limrun.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestWindowsInstanceListWithOptionalParams(t *testing.T) {
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := limrun.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
	)
	_, err := client.WindowsInstances.List(context.TODO(), limrun.WindowsInstanceListParams{
		EndingBefore:  limrun.String("endingBefore"),
		LabelSelector: limrun.String("env=prod,version=1.2"),
		Limit:         limrun.Int(50),
		StartingAfter: limrun.String("startingAfter"),
		State:         limrun.String("assigned,ready"),
	})
	if err != nil {
		var apierr *limrun.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestWindowsInstanceDelete(t *testing.T) {
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := limrun.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
	)
	err := client.WindowsInstances.Delete(context.TODO(), "id")
	if err != nil {
		var apierr *limrun.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestWindowsInstanceGet(t *testing.T) {
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := limrun.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
	)
	_, err := client.WindowsInstances.Get(context.TODO(), "id")
	if err != nil {
		var apierr *limrun.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestWindowsInstanceUpdate(t *testing.T) {
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := limrun.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
	)
	err := client.WindowsInstances.Update(context.TODO(), "id", limrun.WindowsInstanceUpdateParams{
		IfMatch: `"v1"`,
		Metadata: limrun.WindowsInstanceUpdateParamsMetadata{
			Labels: map[string]string{"foo": "string"},
		},
		Spec: limrun.WindowsInstanceUpdateParamsSpec{
			Role: limrun.WindowsInstanceUpdateParamsSpecRole{Permissions: []string{"string"}},
		},
	})
	if err != nil {
		var apierr *limrun.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

// TestWindowsInstanceRoutes checks the routes, query parameters, list cursor and
// conditional update against a local server, like the TypeScript SDK's test.
func TestWindowsInstanceRoutes(t *testing.T) {
	const instance = `{"metadata":{"id":"windows_eu_01h","organizationId":"org","createdAt":"2026-12-06T00:00:00Z","name":"u/u123/preview"},` +
		`"spec":{"region":"eu","inactivityTimeout":"3m"},` +
		`"status":{"state":"ready","apiUrl":"https://example.test/v1/windows_eu_01h","token":"control",` +
		`"endpointWebSocketUrl":"wss://example.test/v1/windows_eu_01h/endpointWebSocket","streamToken":"stream"}}`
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
			if string(body["metadata"]) != `{"labels":{"env":"test"}}` || string(body["spec"]) != `{"snapshot":{"key":"my-pc","restoreKeys":["my-pc","base-"]},"inactivityTimeout":"5m","jurisdiction":"eu"}` {
				t.Errorf("create body=%v", body)
			}
		case r.Method == http.MethodGet && r.URL.Path == "/v1/windows_instances":
			if q.Get("state") != "ready" || q.Get("labelSelector") != "env=test" {
				t.Errorf("list query=%s", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			if q.Has("startingAfter") {
				if q.Get("startingAfter") != "windows_eu_01h" {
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
			if string(body["metadata"]) != `{"labels":{}}` || string(body["spec"]) != `{"role":{"permissions":[]}}` {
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

	created, err := client.WindowsInstances.New(ctx, limrun.WindowsInstanceNewParams{
		Wait:          limrun.Bool(true),
		ReuseIfExists: limrun.Bool(true),
		Metadata:      limrun.WindowsInstanceNewParamsMetadata{Labels: map[string]string{"env": "test"}},
		Spec: limrun.WindowsInstanceNewParamsSpec{
			InactivityTimeout: limrun.String("5m"), Jurisdiction: "eu",
			Snapshot: &limrun.DesktopSnapshotConfig{Key: limrun.String("my-pc"), RestoreKeys: []string{"my-pc", "base-"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Status.APIURL != "https://example.test/v1/windows_eu_01h" || created.Status.Token != "control" ||
		created.Status.EndpointWebSocketURL != "wss://example.test/v1/windows_eu_01h/endpointWebSocket" ||
		created.Status.StreamToken != "stream" || created.Metadata.Name != "u/u123/preview" {
		t.Errorf("created=%s", created.RawJSON())
	}

	var listed []string
	pages := client.WindowsInstances.ListAutoPaging(ctx, limrun.WindowsInstanceListParams{State: limrun.String("ready"), LabelSelector: limrun.String("env=test")})
	for pages.Next() {
		listed = append(listed, pages.Current().Metadata.ID)
	}
	if err := pages.Err(); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0] != "windows_eu_01h" {
		t.Errorf("listed=%v", listed)
	}

	if _, err := client.WindowsInstances.Get(ctx, "windows_eu_01h"); err != nil {
		t.Fatal(err)
	}
	if err := client.WindowsInstances.Update(ctx, "windows_eu_01h", limrun.WindowsInstanceUpdateParams{
		IfMatch:  `"v1"`,
		Metadata: limrun.WindowsInstanceUpdateParamsMetadata{Labels: map[string]string{}},
		Spec:     limrun.WindowsInstanceUpdateParamsSpec{Role: limrun.WindowsInstanceUpdateParamsSpecRole{Permissions: []string{}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := client.WindowsInstances.Delete(ctx, "windows_eu_01h"); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"POST /v1/windows_instances",
		"GET /v1/windows_instances",
		"GET /v1/windows_instances",
		"GET /v1/windows_instances/windows_eu_01h",
		"PATCH /v1/windows_instances/windows_eu_01h",
		"DELETE /v1/windows_instances/windows_eu_01h",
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
