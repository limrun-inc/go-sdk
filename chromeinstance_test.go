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

// TestChromeInstanceRoutes checks the routes, query parameters, list cursor and
// conditional update against a local server, like the TypeScript SDK's test.
func TestChromeInstanceRoutes(t *testing.T) {
	const instance = `{"metadata":{"id":"chrome_eu_01h","organizationId":"org","createdAt":"2026-12-14T00:00:00Z","name":"u/u1/chrome"},` +
		`"spec":{"region":"eu","inactivityTimeout":"3m"},` +
		`"status":{"state":"ready","apiUrl":"https://example.test/v1/chrome_eu_01h/api","token":"control",` +
		`"endpointWebSocketUrl":"wss://example.test/v1/chrome_eu_01h/endpointWebSocket","streamToken":"stream",` +
		`"snapshot":{"save":{"phase":"uploading"}}}}`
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
			if string(body["metadata"]) != `{"name":"u/u1/chrome","labels":{"env":"test"}}` || string(body["spec"]) != `{"inactivityTimeout":"5m","locale":"de-DE","timezone":"Europe/Berlin",`+
				`"initialAssets":[{"kind":"Extension","source":"AssetName","assetName":"ext.zip"}],"jurisdiction":"eu","screen":{"height":1080,"width":1920},"snapshot":{"key":"logged-in","restoreKeys":["logged-in","team-"]}}` {
				t.Errorf("create body=%v", body)
			}
		case r.Method == http.MethodGet && r.URL.Path == "/v1/chrome_instances":
			if q.Get("state") != "ready" || q.Get("labelSelector") != "env=test" {
				t.Errorf("list query=%s", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			if q.Has("startingAfter") {
				if q.Get("startingAfter") != "chrome_eu_01h" {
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

	created, err := client.ChromeInstances.New(ctx, limrun.ChromeInstanceNewParams{
		Wait:          limrun.Bool(true),
		ReuseIfExists: limrun.Bool(true),
		Metadata:      limrun.ChromeInstanceNewParamsMetadata{Name: limrun.String("u/u1/chrome"), Labels: map[string]string{"env": "test"}},
		Spec: limrun.ChromeInstanceNewParamsSpec{
			InactivityTimeout: limrun.String("5m"),
			Jurisdiction:      "eu",
			Locale:            limrun.String("de-DE"),
			Timezone:          limrun.String("Europe/Berlin"),
			Screen:            limrun.ChromeInstanceNewParamsSpecScreen{Width: 1920, Height: 1080},
			InitialAssets:     []limrun.ChromeInstanceNewParamsSpecInitialAsset{{Kind: "Extension", Source: "AssetName", AssetName: limrun.String("ext.zip")}},
			Snapshot:          limrun.ChromeInstanceNewParamsSpecSnapshot{Key: limrun.String("logged-in"), RestoreKeys: []string{"logged-in", "team-"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Status.APIURL != "https://example.test/v1/chrome_eu_01h/api" || created.Status.Token != "control" ||
		created.Status.EndpointWebSocketURL != "wss://example.test/v1/chrome_eu_01h/endpointWebSocket" ||
		created.Status.StreamToken != "stream" || created.Metadata.Name != "u/u1/chrome" ||
		created.Status.Snapshot.Save == nil || created.Status.Snapshot.Save.Phase != "uploading" {
		t.Errorf("created=%s", created.RawJSON())
	}

	var listed []string
	pages := client.ChromeInstances.ListAutoPaging(ctx, limrun.ChromeInstanceListParams{State: limrun.String("ready"), LabelSelector: limrun.String("env=test")})
	for pages.Next() {
		listed = append(listed, pages.Current().Metadata.ID)
	}
	if err := pages.Err(); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0] != "chrome_eu_01h" {
		t.Errorf("listed=%v", listed)
	}

	if _, err := client.ChromeInstances.Get(ctx, "chrome_eu_01h"); err != nil {
		t.Fatal(err)
	}
	if err := client.ChromeInstances.Update(ctx, "chrome_eu_01h", limrun.ChromeInstanceUpdateParams{
		IfMatch:  `"v1"`,
		Metadata: limrun.ChromeInstanceUpdateParamsMetadata{Labels: map[string]string{}},
		Spec:     limrun.ChromeInstanceUpdateParamsSpec{Role: limrun.ChromeInstanceUpdateParamsSpecRole{Permissions: []string{}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := client.ChromeInstances.Delete(ctx, "chrome_eu_01h"); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"POST /v1/chrome_instances",
		"GET /v1/chrome_instances",
		"GET /v1/chrome_instances",
		"GET /v1/chrome_instances/chrome_eu_01h",
		"PATCH /v1/chrome_instances/chrome_eu_01h",
		"DELETE /v1/chrome_instances/chrome_eu_01h",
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

func TestChromeCaptchaOptionPreservesExplicitFalse(t *testing.T) {
	for _, value := range []string{"true", "false", "unset"} {
		t.Run(value, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Spec map[string]json.RawMessage `json:"spec"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				got, present := body.Spec["solveCaptchas"]
				if value == "unset" {
					if present {
						t.Error("unset option was sent")
					}
				} else if string(got) != value {
					t.Errorf("solveCaptchas=%s, want %s", got, value)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"metadata":{"id":"chrome_eu_test"},"spec":{"region":"eu"},"status":{"state":"ready"}}`))
			}))
			defer srv.Close()
			client := limrun.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"))
			spec := limrun.ChromeInstanceNewParamsSpec{}
			if value != "unset" {
				spec.SolveCaptchas = limrun.Bool(value == "true")
			}
			if _, err := client.ChromeInstances.New(context.Background(), limrun.ChromeInstanceNewParams{Spec: spec}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
