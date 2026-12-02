package limrun_test

import (
	"strings"
	"testing"

	limrun "github.com/limrun-inc/go-sdk"
)

func TestMacosInstanceNewParamsEgressHeaders(t *testing.T) {
	params := limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{
		EgressHeaders: limrun.MacosInstanceNewParamsSpecEgressHeaders{
			Domains: []string{"api.example.com", "*.example.net"},
			Headers: map[string]string{"X-Run-Id": "run-4812"},
		},
	}}
	data, err := params.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `"egressHeaders":{"domains":["api.example.com","*.example.net"],"headers":{"X-Run-Id":"run-4812"}}`
	if !strings.Contains(string(data), want) {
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
