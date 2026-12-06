package limrun_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/option"
)

type egressCall struct {
	Method, Path, Query, Auth string
	Body                      map[string]any
}

// egressAPI stands in for the API and the instance it creates: answers are the
// instance's replies to PUT /egress-headers, in order, then 200 with the set.
func egressAPI(t *testing.T, answers ...[2]any) (*limrun.Client, func() []egressCall) {
	t.Helper()
	return egressAPIWith(t, nil, answers...)
}

// egressAPIWith is egressAPI with more client options.
func egressAPIWith(t *testing.T, opts []option.RequestOption, answers ...[2]any) (*limrun.Client, func() []egressCall) {
	t.Helper()
	t.Cleanup(limrun.SetEgressHeaderRetryDelays([]time.Duration{0, 0, 0}))
	var mu sync.Mutex
	var calls []egressCall
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		calls = append(calls, egressCall{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), body})
		var answer *[2]any
		if r.URL.Path == "/instance/egress-headers" && len(answers) > 0 {
			answer = &answers[0]
			answers = answers[1:]
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/instance/egress-headers" && answer != nil:
			w.WriteHeader(answer[0].(int))
			_ = json.NewEncoder(w).Encode(map[string]any{"error": true, "reason": answer[1]})
		case r.URL.Path == "/instance/egress-headers":
			_ = json.NewEncoder(w).Encode(body)
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"metadata": map[string]any{"id": "macos_test"},
				"status":   map[string]any{"state": "ready", "apiUrl": srv.URL + "/instance", "token": "control"},
			})
		}
	}))
	t.Cleanup(srv.Close)
	client := limrun.NewClient(append([]option.RequestOption{option.WithBaseURL(srv.URL), option.WithAPIKey("key"), option.WithMaxRetries(0)}, opts...)...)
	return &client, func() []egressCall { mu.Lock(); defer mu.Unlock(); return append([]egressCall(nil), calls...) }
}

var egressSet = limrun.MacosEgressHeaders{
	Domains:    []string{"api.example.com"},
	Values:     map[string]string{"X-Run-Id": "run-4812"},
	FromSecret: map[string]string{"Authorization": "name/api-key"},
}

func summary(calls []egressCall) []string {
	var out []string
	for _, c := range calls {
		out = append(out, c.Method+" "+c.Path)
	}
	return out
}

func TestMacosNewAppliesEgressHeadersToTheReadyInstance(t *testing.T) {
	client, calls := egressAPI(t)
	set := egressSet
	instance, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{
		Wait:     limrun.Bool(false),
		Metadata: limrun.MacosInstanceNewParamsMetadata{Labels: map[string]string{"env": "ci"}},
		Spec:     limrun.MacosInstanceNewParamsSpec{InactivityTimeout: limrun.String("5m"), Egress: &limrun.MacosEgress{Headers: &set}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if instance.Metadata.ID != "macos_test" {
		t.Errorf("instance = %+v", instance)
	}
	got := calls()
	if want := []string{"POST /v1/macos_instances", "PUT /instance/egress-headers"}; !reflect.DeepEqual(summary(got), want) {
		t.Fatalf("calls = %v, want %v", summary(got), want)
	}
	if !strings.Contains(got[0].Query, "wait=true") {
		t.Errorf("query = %q, want wait=true", got[0].Query)
	}
	wantBody := map[string]any{
		"metadata": map[string]any{"labels": map[string]any{"env": "ci", "egress-headers": limrun.MacosEgressHeadersLabelValue(set)}},
		"spec":     map[string]any{"inactivityTimeout": "5m"},
	}
	if !reflect.DeepEqual(got[0].Body, wantBody) {
		t.Errorf("create body = %v, want %v", got[0].Body, wantBody)
	}
	wantSet := map[string]any{
		"domains":           []any{"api.example.com"},
		"headers":           map[string]any{"X-Run-Id": "run-4812"},
		"headersFromSecret": map[string]any{"Authorization": "name/api-key"},
	}
	if got[1].Auth != "Bearer control" || !reflect.DeepEqual(got[1].Body, wantSet) {
		t.Errorf("PUT = %q %v, want %v", got[1].Auth, got[1].Body, wantSet)
	}
}

// recordingTransport records the paths it carries, then sends them on.
type recordingTransport struct {
	mu    sync.Mutex
	paths []string
}

func (rt *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.mu.Lock()
	rt.paths = append(rt.paths, req.Method+" "+req.URL.Path)
	rt.mu.Unlock()
	return http.DefaultTransport.RoundTrip(req)
}

func (rt *recordingTransport) Do(req *http.Request) (*http.Response, error) {
	return (&http.Client{Transport: rt}).Do(req)
}

func (rt *recordingTransport) seen() []string {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return append([]string(nil), rt.paths...)
}

// The egress headers go to the instance through the HTTP client the caller
// gave the API calls, given to the client or to the request, as an
// *http.Client or any other option.WithHTTPClient value.
func TestMacosNewSendsEgressHeadersThroughTheCallersHTTPClient(t *testing.T) {
	want := []string{"POST /v1/macos_instances", "PUT /instance/egress-headers"}

	transport := &recordingTransport{}
	client, _ := egressAPIWith(t, []option.RequestOption{option.WithHTTPClient(&http.Client{Transport: transport})})
	set := egressSet
	if _, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{Egress: &limrun.MacosEgress{Headers: &set}}}); err != nil {
		t.Fatal(err)
	}
	if got := transport.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("client's transport saw %v, want %v", got, want)
	}

	doer := &recordingTransport{}
	client, _ = egressAPI(t)
	if _, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{Egress: &limrun.MacosEgress{Headers: &set}}}, option.WithHTTPClient(doer)); err != nil {
		t.Fatal(err)
	}
	if got := doer.seen(); !reflect.DeepEqual(got, want) {
		t.Errorf("request's HTTP doer saw %v, want %v", got, want)
	}
}

func TestMacosNewWithoutEgressHeadersIsUnchanged(t *testing.T) {
	client, calls := egressAPI(t)
	if _, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{Wait: limrun.Bool(false)}); err != nil {
		t.Fatal(err)
	}
	got := calls()
	if len(got) != 1 || !strings.Contains(got[0].Query, "wait=false") || got[0].Body["metadata"] != nil {
		t.Errorf("calls = %+v", got)
	}
}

func TestMacosNewWithEgressButNoHeadersIsUnchanged(t *testing.T) {
	client, calls := egressAPI(t)
	if _, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{
		Wait: limrun.Bool(false),
		Spec: limrun.MacosInstanceNewParamsSpec{Egress: &limrun.MacosEgress{}},
	}); err != nil {
		t.Fatal(err)
	}
	got := calls()
	if len(got) != 1 || !strings.Contains(got[0].Query, "wait=false") || got[0].Body["spec"] != nil {
		t.Errorf("calls = %+v", got)
	}
}

func TestMacosNewRetriesEgressHeaders(t *testing.T) {
	client, calls := egressAPI(t, [2]any{502, "reading name/api-key timed out"}, [2]any{500, "boom"})
	set := egressSet
	if _, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{Egress: &limrun.MacosEgress{Headers: &set}}}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"POST /v1/macos_instances", "PUT /instance/egress-headers", "PUT /instance/egress-headers", "PUT /instance/egress-headers"}; !reflect.DeepEqual(summary(calls()), want) {
		t.Errorf("calls = %v, want %v", summary(calls()), want)
	}
}

func TestMacosNewDeletesAnInstanceThatRefusesEgressHeaders(t *testing.T) {
	for _, tc := range []struct {
		name    string
		answers [][2]any
		status  int
		puts    int
	}{
		{"refused", [][2]any{{400, "X-Run-Id is both a value and a secret"}}, 400, 1},
		{"unreadable secret", [][2]any{{503, "name/api-key cannot be read"}}, 503, 1},
		{"retries run out", [][2]any{{502, "a"}, {502, "b"}, {502, "c"}, {502, "timed out"}}, 502, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, calls := egressAPI(t, tc.answers...)
			set := egressSet
			instance, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{Egress: &limrun.MacosEgress{Headers: &set}}})
			if instance != nil {
				t.Errorf("instance = %+v, want none", instance)
			}
			var egressErr *limrun.MacosEgressHeadersError
			if !errors.As(err, &egressErr) || !egressErr.Deleted || egressErr.Instance.Metadata.ID != "macos_test" {
				t.Fatalf("err = %v, want a MacosEgressHeadersError for a deleted instance", err)
			}
			if !limrun.IsDirectInstanceHTTPError(err, tc.status) {
				t.Errorf("err = %v, want status %d", err, tc.status)
			}
			reason := tc.answers[len(tc.answers)-1][1].(string)
			if !strings.Contains(err.Error(), reason) || !strings.HasSuffix(err.Error(), "\nDeleted macOS instance macos_test.") {
				t.Errorf("err = %q, want the instance's reason and the deletion", err)
			}
			got := summary(calls())
			if got[len(got)-1] != "DELETE /v1/macos_instances/macos_test" || len(got) != tc.puts+2 {
				t.Errorf("calls = %v, want %d PUTs then the delete", got, tc.puts)
			}
		})
	}
}

func TestMacosNewWithReuseLabelsAndKeepsARefusedInstance(t *testing.T) {
	client, calls := egressAPI(t, [2]any{400, "refused"})
	set := egressSet
	_, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{
		ReuseIfExists: limrun.Bool(true),
		Metadata:      limrun.MacosInstanceNewParamsMetadata{Labels: map[string]string{"env": "ci"}},
		Spec:          limrun.MacosInstanceNewParamsSpec{Egress: &limrun.MacosEgress{Headers: &set}},
	})
	var egressErr *limrun.MacosEgressHeadersError
	if !errors.As(err, &egressErr) || egressErr.Deleted || !strings.HasSuffix(err.Error(), "\nmacOS instance macos_test is still running.") {
		t.Fatalf("err = %v, want a MacosEgressHeadersError for a running instance", err)
	}
	got := calls()
	if want := []string{"POST /v1/macos_instances", "PUT /instance/egress-headers"}; !reflect.DeepEqual(summary(got), want) {
		t.Errorf("calls = %v, want %v", summary(got), want)
	}
	if !strings.Contains(got[0].Query, "reuseIfExists=true") {
		t.Errorf("query = %q", got[0].Query)
	}
	labels, _ := got[0].Body["metadata"].(map[string]any)["labels"].(map[string]any)
	if labels["egress-headers"] != limrun.MacosEgressHeadersLabelValue(set) || labels["env"] != "ci" {
		t.Errorf("labels = %v", labels)
	}
}

// The TypeScript SDK computes the same digests.
func TestMacosEgressHeadersLabelValue(t *testing.T) {
	if got := limrun.MacosEgressHeadersLabelValue(limrun.MacosEgressHeaders{
		Domains:    []string{"API.example.com", "*.example.net"},
		Values:     map[string]string{"X-Run-Id": "1", "x-team": "a"},
		FromSecret: map[string]string{"Authorization": "name/api-key&x"},
	}); got != "441945f8b48e9924" {
		t.Errorf("digest = %s", got)
	}
	if got := limrun.MacosEgressHeadersLabelValue(limrun.MacosEgressHeaders{Domains: []string{"a.example"}}); got != "f82da00d9f4b25e2" {
		t.Errorf("digest = %s", got)
	}
	base := limrun.MacosEgressHeadersLabelValue(limrun.MacosEgressHeaders{Domains: []string{"a.example"}, Values: map[string]string{"X-A": "1"}})
	if other := limrun.MacosEgressHeadersLabelValue(limrun.MacosEgressHeaders{Domains: []string{"a.example"}, Values: map[string]string{"x-a": "2"}}); other != base {
		t.Errorf("a header value or the case of its name changed the digest")
	}
	if other := limrun.MacosEgressHeadersLabelValue(limrun.MacosEgressHeaders{Domains: []string{"a.example"}, Values: map[string]string{"X-B": "1"}}); other == base {
		t.Errorf("another header name kept the digest")
	}
}
