package limrun_test

import (
	"encoding/json"
	"strings"
	"testing"

	limrun "github.com/limrun-inc/go-sdk"
)

func TestMacosInstanceNewParamsEgressHeaders(t *testing.T) {
	params := limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{
		EgressHeaders: limrun.MacosInstanceNewParamsSpecEgressHeaders{
			Domains:           []string{"api.example.com", "*.example.net"},
			HeadersFromSecret: map[string]string{"Authorization": "name/api-key"},
		},
	}}
	data, err := params.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `"egressHeaders":{"domains":["api.example.com","*.example.net"],"headersFromSecret":{"Authorization":"name/api-key"}}`
	if !strings.Contains(string(data), want) {
		t.Errorf("got %s, want it to contain %s", data, want)
	}
}

func TestMacosInstanceNewParamsEgressDomainsAlone(t *testing.T) {
	data, err := limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{
		EgressHeaders: limrun.MacosInstanceNewParamsSpecEgressHeaders{Domains: []string{"api.example.com"}},
	}}.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `"egressHeaders":{"domains":["api.example.com"]}`; !strings.Contains(string(data), want) {
		t.Errorf("got %s, want it to contain %s", data, want)
	}
}

func TestMacosInstanceNewParamsOmitsUnsetEgressHeaders(t *testing.T) {
	data, err := limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{Jurisdiction: "us"}}.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "egressHeaders") {
		t.Errorf("unset egressHeaders reached the request: %s", data)
	}
}

// Tunnel headers, as values and as secret references, reach the API on every
// platform that takes them, and stay out of a request that sets none.
func TestTunnelHeadersReachEachPlatform(t *testing.T) {
	values := map[string]string{"X-Run-Id": "run-4812"}
	secrets := map[string]string{"Authorization": "name/proxy-key"}
	params := map[string][2]json.Marshaler{
		"ios": {
			limrun.IosInstanceNewParams{Spec: limrun.IosInstanceNewParamsSpec{TunnelHeaders: values, TunnelHeadersFromSecret: secrets}},
			limrun.IosInstanceNewParams{},
		},
		"android": {
			limrun.AndroidInstanceNewParams{Spec: limrun.AndroidInstanceNewParamsSpec{TunnelHeaders: values, TunnelHeadersFromSecret: secrets}},
			limrun.AndroidInstanceNewParams{},
		},
		"macos": {
			limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{TunnelHeaders: values, TunnelHeadersFromSecret: secrets}},
			limrun.MacosInstanceNewParams{},
		},
	}
	for name, pair := range params {
		data, err := pair[0].MarshalJSON()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, want := range []string{
			`"tunnelHeaders":{"X-Run-Id":"run-4812"}`,
			`"tunnelHeadersFromSecret":{"Authorization":"name/proxy-key"}`,
		} {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s: got %s, want it to contain %s", name, data, want)
			}
		}
		empty, err := pair[1].MarshalJSON()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(string(empty), "tunnelHeaders") {
			t.Errorf("%s: unset tunnel headers reached the request: %s", name, empty)
		}
	}
}
