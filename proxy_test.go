package limrun_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	limrun "github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/option"
)

type proxyCall struct{ method, path, body, accept string }

// proxyServer records each request and answers it the way the API does.
func proxyServer(t *testing.T, calls *[]proxyCall) limrun.Client {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, proxyCall{r.Method, r.URL.EscapedPath(), strings.TrimSpace(string(body)), r.Header.Get("Accept")})
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		proxy := `{"id":"proxy_1","name":"residential","url":"https://gate.example.com:7000",` +
			`"usernameSecret":"secret_user","passwordSecret":"secret_pass","domains":["*"],` +
			`"instances":[{"id":"macos_eu_01h","platform":"macos","state":"ready"}],"createdAt":"2026-12-01T10:00:00Z"}`
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `{"proxies":[`+proxy+`]}`)
			return
		}
		_, _ = io.WriteString(w, proxy)
	}))
	t.Cleanup(server.Close)
	return limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
}

func TestProxyIsCreatedFromSecretReferences(t *testing.T) {
	var calls []proxyCall
	client := proxyServer(t, &calls)
	created, err := client.Proxies.New(context.Background(), "org_1", limrun.ProxyNewParams{
		Name:           "residential",
		URL:            "https://gate.example.com:7000",
		UsernameSecret: "name/provider/username",
		PasswordSecret: "name/provider/password",
		Domains:        []string{limrun.ProxyAllTraffic},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"name":"residential","url":"https://gate.example.com:7000","usernameSecret":"name/provider/username","passwordSecret":"name/provider/password","domains":["*"]}`
	if len(calls) != 1 || calls[0].method != http.MethodPost || calls[0].path != "/v1/organizations/org_1/proxies" || calls[0].body != want {
		t.Fatalf("request = %+v\nwant body %s", calls, want)
	}
	// The response names the secrets by ID and never carries their values.
	if !created.AllTraffic() || created.UsernameSecret != "secret_user" || created.PasswordSecret != "secret_pass" || created.Username != "" {
		t.Errorf("created = %+v", created)
	}
	if len(created.Instances) != 1 || created.Instances[0].Platform != "macos" {
		t.Errorf("instances = %+v", created.Instances)
	}
}

// A stored username and a list of domains: neither secret field is sent empty,
// which the API would read as a reference to a secret with no name.
func TestProxyWithAStoredUsernameSendsNoEmptySecret(t *testing.T) {
	var calls []proxyCall
	client := proxyServer(t, &calls)
	if _, err := client.Proxies.New(context.Background(), "org_1", limrun.ProxyNewParams{
		Name: "residential", URL: "https://gate.example.com:7000", Username: "acct-session-{instance}",
		PasswordSecret: "secret_pass", Domains: []string{"example.com", "*.example.org"},
	}); err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(calls[0].body), &sent); err != nil {
		t.Fatal(err)
	}
	if _, has := sent["usernameSecret"]; has || sent["username"] != "acct-session-{instance}" {
		t.Errorf("body = %s", calls[0].body)
	}
}

func TestProxyUpdateSendsOnlyWhatChanges(t *testing.T) {
	var calls []proxyCall
	client := proxyServer(t, &calls)
	if _, err := client.Proxies.Update(context.Background(), "org_1", "proxy_1", limrun.ProxyUpdateParams{
		Domains: []string{"example.net"},
	}); err != nil {
		t.Fatal(err)
	}
	if calls[0].method != http.MethodPatch || calls[0].path != "/v1/organizations/org_1/proxies/proxy_1" || calls[0].body != `{"domains":["example.net"]}` {
		t.Fatalf("request = %+v", calls[0])
	}
}

func TestProxyListAndDelete(t *testing.T) {
	var calls []proxyCall
	client := proxyServer(t, &calls)
	listed, err := client.Proxies.List(context.Background(), "org_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Proxies) != 1 || listed.Proxies[0].Name != "residential" || !listed.Proxies[0].AllTraffic() {
		t.Fatalf("listed = %+v", listed)
	}
	// The API answers a delete with no body, so the request must not insist on JSON.
	if err := client.Proxies.Delete(context.Background(), "org_1", "proxy_1"); err != nil {
		t.Fatal(err)
	}
	if calls[1].method != http.MethodDelete || calls[1].path != "/v1/organizations/org_1/proxies/proxy_1" || calls[1].accept != "*/*" {
		t.Fatalf("delete = %+v", calls[1])
	}
}

func TestProxyCallsNeedAnOrganizationAndAnID(t *testing.T) {
	var calls []proxyCall
	client := proxyServer(t, &calls)
	ctx := context.Background()
	if _, err := client.Proxies.List(ctx, ""); err == nil {
		t.Error("List without an organization was sent")
	}
	if _, err := client.Proxies.Update(ctx, "org_1", "", limrun.ProxyUpdateParams{}); err == nil {
		t.Error("Update without an id was sent")
	}
	if err := client.Proxies.Delete(ctx, "org_1", ""); err == nil {
		t.Error("Delete without an id was sent")
	}
	if len(calls) != 0 {
		t.Errorf("%d requests were sent", len(calls))
	}
}

// An instance names its proxy at create and reports what it recorded.
func TestInstancesNameAProxyAndReportWhatTheyRecorded(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, r.URL.Path+" "+strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"x_1","createdAt":"2026-12-01T10:00:00Z","organizationId":"org_1"},`+
			`"spec":{"inactivityTimeout":"3m","region":"eu","proxy":{"id":"proxy_1","name":"residential","domains":["example.com"]}},`+
			`"status":{"state":"ready","token":"t"}}`)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
	ctx := context.Background()

	mac, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{Proxy: limrun.String("residential")}})
	if err != nil {
		t.Fatal(err)
	}
	ios, err := client.IosInstances.New(ctx, limrun.IosInstanceNewParams{Spec: limrun.IosInstanceNewParamsSpec{Proxy: limrun.String("residential")}})
	if err != nil {
		t.Fatal(err)
	}
	android, err := client.AndroidInstances.New(ctx, limrun.AndroidInstanceNewParams{Spec: limrun.AndroidInstanceNewParamsSpec{Proxy: limrun.String("residential")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range bodies {
		if !strings.Contains(body, `"proxy":"residential"`) || strings.Contains(body, `"tunnel"`) {
			t.Errorf("create sent %s", body)
		}
	}
	for product, recorded := range map[string][]string{
		"macos":   {mac.Spec.Proxy.ID, mac.Spec.Proxy.Name, strings.Join(mac.Spec.Proxy.Domains, ",")},
		"ios":     {ios.Spec.Proxy.ID, ios.Spec.Proxy.Name, strings.Join(ios.Spec.Proxy.Domains, ",")},
		"android": {android.Spec.Proxy.ID, android.Spec.Proxy.Name, strings.Join(android.Spec.Proxy.Domains, ",")},
	} {
		if strings.Join(recorded, "|") != "proxy_1|residential|example.com" {
			t.Errorf("%s recorded %v", product, recorded)
		}
	}
}

// A Mac asks for the residential proxy Limrun runs with one field. The request
// carries it as a proxy value, which an API that predates it refuses; a field
// it does not know would be ignored and the Mac would connect directly.
func TestAMacAsksForTheResidentialProxyAsAProxyValue(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"macos_1","createdAt":"2026-12-01T10:00:00Z","organizationId":"org_1"},`+
			`"spec":{"inactivityTimeout":"3m","region":"eu","residentialProxy":true},"status":{"state":"ready","token":"t"}}`)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
	ctx := context.Background()

	mac, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{ResidentialProxy: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 1 || bodies[0] != `{"spec":{"proxy":"limrun/residential"}}` {
		t.Errorf("create sent %v", bodies)
	}
	if !mac.Spec.ResidentialProxy || mac.Spec.Proxy.Name != "" {
		t.Errorf("the Mac reports %s", mac.Spec.RawJSON())
	}

	for name, spec := range map[string]limrun.MacosInstanceNewParamsSpec{
		"a proxy of your own": {ResidentialProxy: true, Proxy: limrun.String("mine")},
		"a tunnel":            {ResidentialProxy: true, Tunnel: limrun.String("office")},
	} {
		if _, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{Spec: spec}); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Errorf("with %s: %v, want a refusal before any request", name, err)
		}
	}
	if len(bodies) != 1 {
		t.Errorf("a refused create reached the API: %v", bodies)
	}
}

// An iOS simulator asks for the residential proxy the way a Mac does: as a
// proxy value an older API refuses, never as a field it would ignore.
func TestAnIOSSimulatorAsksForTheResidentialProxyAsAProxyValue(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"ios_1","createdAt":"2026-12-01T10:00:00Z","organizationId":"org_1"},`+
			`"spec":{"inactivityTimeout":"3m","region":"eu","residentialProxy":true},"status":{"state":"ready","token":"t"}}`)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
	ctx := context.Background()

	simulator, err := client.IosInstances.New(ctx, limrun.IosInstanceNewParams{Spec: limrun.IosInstanceNewParamsSpec{ResidentialProxy: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 1 || bodies[0] != `{"spec":{"proxy":"limrun/residential"}}` {
		t.Errorf("create sent %v", bodies)
	}
	if !simulator.Spec.ResidentialProxy || simulator.Spec.Proxy.Name != "" {
		t.Errorf("the simulator reports %s", simulator.Spec.RawJSON())
	}

	for name, spec := range map[string]limrun.IosInstanceNewParamsSpec{
		"a proxy of your own": {ResidentialProxy: true, Proxy: limrun.String("mine")},
		"a tunnel":            {ResidentialProxy: true, Tunnel: limrun.String("office")},
	} {
		if _, err := client.IosInstances.New(ctx, limrun.IosInstanceNewParams{Spec: spec}); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Errorf("with %s: %v, want a refusal before any request", name, err)
		}
	}
	if len(bodies) != 1 {
		t.Errorf("a refused create reached the API: %v", bodies)
	}
}

// The exit country rides in the same proxy value on macOS and iOS, and is
// refused before any request where it would do nothing.
func TestTheResidentialProxysCountryRidesInTheProxyValue(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"i_1","createdAt":"2026-12-01T10:00:00Z","organizationId":"org_1"},`+
			`"spec":{"inactivityTimeout":"3m","region":"eu","residentialProxy":true,"proxyCountry":"DE"},"status":{"state":"ready","token":"t"}}`)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
	ctx := context.Background()

	mac, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{ResidentialProxy: true, ProxyCountry: limrun.String("DE")}})
	if err != nil {
		t.Fatal(err)
	}
	simulator, err := client.IosInstances.New(ctx, limrun.IosInstanceNewParams{Spec: limrun.IosInstanceNewParamsSpec{ResidentialProxy: true, ProxyCountry: limrun.String("DE")}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"spec":{"proxy":"limrun/residential/DE"}}`
	if len(bodies) != 2 || bodies[0] != want || bodies[1] != want {
		t.Errorf("creates sent %v, want %s twice", bodies, want)
	}
	if mac.Spec.ProxyCountry != "DE" || simulator.Spec.ProxyCountry != "DE" {
		t.Errorf("reported countries %q and %q, want DE", mac.Spec.ProxyCountry, simulator.Spec.ProxyCountry)
	}
	for name, create := range map[string]func() error{
		"a proxy of your own on macOS": func() error {
			_, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{Spec: limrun.MacosInstanceNewParamsSpec{Proxy: limrun.String("mine"), ProxyCountry: limrun.String("DE")}})
			return err
		},
		"no proxy on iOS": func() error {
			_, err := client.IosInstances.New(ctx, limrun.IosInstanceNewParams{Spec: limrun.IosInstanceNewParamsSpec{ProxyCountry: limrun.String("DE")}})
			return err
		},
		"a lowercase code": func() error {
			_, err := client.IosInstances.New(ctx, limrun.IosInstanceNewParams{Spec: limrun.IosInstanceNewParamsSpec{ResidentialProxy: true, ProxyCountry: limrun.String("de")}})
			return err
		},
	} {
		if err := create(); err == nil {
			t.Errorf("%s: the create was sent", name)
		}
	}
	if len(bodies) != 2 {
		t.Errorf("a refused create reached the API: %v", bodies)
	}
}

// An Android create asks for the residential proxy and its country the same way
// as macOS and iOS.
func TestAndroidAsksForTheResidentialProxyLikeTheOtherPlatforms(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"i_1","createdAt":"2026-12-01T10:00:00Z","organizationId":"org_1"},`+
			`"spec":{"inactivityTimeout":"3m","region":"eu","residentialProxy":true,"proxyCountry":"DE"},"status":{"state":"ready","token":"t"}}`)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
	ctx := context.Background()

	android, err := client.AndroidInstances.New(ctx, limrun.AndroidInstanceNewParams{Spec: limrun.AndroidInstanceNewParamsSpec{ResidentialProxy: true, ProxyCountry: limrun.String("DE")}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{`{"spec":{"proxy":"limrun/residential/DE"}}`}; strings.Join(bodies, "|") != strings.Join(want, "|") {
		t.Errorf("creates sent %v, want %v", bodies, want)
	}
	if !android.Spec.ResidentialProxy || android.Spec.ProxyCountry != "DE" {
		t.Errorf("reported %s", android.Spec.RawJSON())
	}
	if _, err := client.AndroidInstances.New(ctx, limrun.AndroidInstanceNewParams{Spec: limrun.AndroidInstanceNewParamsSpec{Proxy: limrun.String("mine"), ProxyCountry: limrun.String("DE")}}); err == nil || len(bodies) != 1 {
		t.Errorf("a country on a proxy of your own was sent: %v, %v", err, bodies)
	}
}

// A Chrome create asks for the residential proxy and its country the same way
// as the other platforms, and a browser's own proxy rides in the same field.
func TestChromeAsksForTheResidentialProxyLikeTheOtherPlatforms(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"chrome_1","createdAt":"2026-12-01T10:00:00Z","organizationId":"org_1"},`+
			`"spec":{"inactivityTimeout":"3m","region":"eu","proxy":{"id":"proxy_1","name":"office","domains":["*"]}},"status":{"state":"ready","token":"t"}}`)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
	ctx := context.Background()

	if _, err := client.ChromeInstances.New(ctx, limrun.ChromeInstanceNewParams{Spec: limrun.ChromeInstanceNewParamsSpec{ResidentialProxy: true, ProxyCountry: limrun.String("DE")}}); err != nil {
		t.Fatal(err)
	}
	browser, err := client.ChromeInstances.New(ctx, limrun.ChromeInstanceNewParams{Spec: limrun.ChromeInstanceNewParamsSpec{Proxy: limrun.String("office")}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{`{"spec":{"proxy":"limrun/residential/DE"}}`, `{"spec":{"proxy":"office"}}`}; strings.Join(bodies, "|") != strings.Join(want, "|") {
		t.Errorf("creates sent %v, want %v", bodies, want)
	}
	if browser.Spec.Proxy.ID != "proxy_1" || browser.Spec.Proxy.Domains[0] != "*" {
		t.Errorf("reported %s", browser.Spec.RawJSON())
	}
	if _, err := client.ChromeInstances.New(ctx, limrun.ChromeInstanceNewParams{Spec: limrun.ChromeInstanceNewParamsSpec{ResidentialProxy: true, Proxy: limrun.String("office")}}); err == nil || len(bodies) != 2 {
		t.Errorf("the residential proxy with a proxy of your own was sent: %v, %v", err, bodies)
	}
}

func TestStealthSetsAMatchingAddressTimeZoneAndLocaleAndHidesAutomation(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"chrome_1"},"spec":{},"status":{"state":"ready","token":"t"}}`)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))

	for name, tc := range map[string]struct {
		spec limrun.ChromeInstanceNewParamsSpec
		want string
	}{
		"in the United States by default": {
			limrun.ChromeInstanceNewParamsSpec{Stealth: true},
			`{"spec":{"hideAutomation":true,"locale":"en-US","timezone":"America/New_York","proxy":"limrun/residential/US"}}`,
		},
		"in the country asked for": {
			limrun.ChromeInstanceNewParamsSpec{Stealth: true, ProxyCountry: limrun.String("DE")},
			`{"spec":{"hideAutomation":true,"locale":"de-DE","timezone":"Europe/Berlin","proxy":"limrun/residential/DE"}}`,
		},
		"with settings of your own": {
			limrun.ChromeInstanceNewParamsSpec{Stealth: true, ProxyCountry: limrun.String("FR"), Timezone: limrun.String("Europe/Paris"), Locale: limrun.String("fr-FR"), HideAutomation: limrun.Bool(false)},
			`{"spec":{"hideAutomation":false,"locale":"fr-FR","timezone":"Europe/Paris","proxy":"limrun/residential/FR"}}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			bodies = nil
			if _, err := client.ChromeInstances.New(context.Background(), limrun.ChromeInstanceNewParams{Spec: tc.spec}); err != nil {
				t.Fatal(err)
			}
			if len(bodies) != 1 || bodies[0] != tc.want {
				t.Errorf("sent %v, want %s", bodies, tc.want)
			}
		})
	}
	for name, spec := range map[string]limrun.ChromeInstanceNewParamsSpec{
		"a proxy of your own":               {Stealth: true, Proxy: limrun.String("office")},
		"a tunnel":                          {Stealth: true, Tunnel: limrun.String("office")},
		"a country with no known time zone": {Stealth: true, ProxyCountry: limrun.String("FR")},
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			bodies = nil
			if _, err := client.ChromeInstances.New(context.Background(), limrun.ChromeInstanceNewParams{Spec: spec}); err == nil || len(bodies) != 0 {
				t.Errorf("sent %v with error %v", bodies, err)
			}
		})
	}
}

func TestWindowsAsksForManagedAndSavedProxies(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"metadata":{"id":"i_1","createdAt":"2026-12-01T10:00:00Z","organizationId":"org_1"},`+
			`"spec":{"inactivityTimeout":"3m","region":"eu","residentialProxy":true,"proxyCountry":"DE"},"status":{"state":"ready","token":"t"}}`)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
	ctx := context.Background()

	windows, err := client.WindowsInstances.New(ctx, limrun.WindowsInstanceNewParams{Spec: limrun.WindowsInstanceNewParamsSpec{ResidentialProxy: true, ProxyCountry: limrun.String("DE")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.WindowsInstances.New(ctx, limrun.WindowsInstanceNewParams{Spec: limrun.WindowsInstanceNewParamsSpec{Proxy: limrun.String("mine")}}); err != nil {
		t.Fatal(err)
	}
	want := []string{`{"spec":{"proxy":"limrun/residential/DE"}}`, `{"spec":{"proxy":"mine"}}`}
	if strings.Join(bodies, "|") != strings.Join(want, "|") {
		t.Errorf("creates sent %v, want %v", bodies, want)
	}
	if !windows.Spec.ResidentialProxy || windows.Spec.ProxyCountry != "DE" {
		t.Errorf("reported %s", windows.Spec.RawJSON())
	}
	if _, err := client.WindowsInstances.New(ctx, limrun.WindowsInstanceNewParams{Spec: limrun.WindowsInstanceNewParamsSpec{Proxy: limrun.String("mine"), ProxyCountry: limrun.String("DE")}}); err == nil || len(bodies) != 2 {
		t.Errorf("a country on a proxy of your own was sent: %v, %v", err, bodies)
	}
}

// A Windows instance read back reports the proxy it was created with: a proxy
// of your own with its ID and domains, or the residential proxy and its country.
func TestAWindowsInstanceReportsItsProxy(t *testing.T) {
	spec := `"proxy":{"id":"proxy_1","name":"mine","domains":["example.com","*.example.org"]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		one := `{"metadata":{"id":"windows_1","createdAt":"2026-12-01T10:00:00Z","organizationId":"org_1"},` +
			`"spec":{"inactivityTimeout":"3m","region":"eu",` + spec + `},"status":{"state":"ready","token":"t"}}`
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/windows_instances") {
			one = "[" + one + "]"
		}
		_, _ = io.WriteString(w, one)
	}))
	t.Cleanup(server.Close)
	client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(server.URL))
	ctx := context.Background()

	got, err := client.WindowsInstances.Get(ctx, "windows_1")
	if err != nil {
		t.Fatal(err)
	}
	if p := got.Spec.Proxy; p.ID != "proxy_1" || p.Name != "mine" || strings.Join(p.Domains, ",") != "example.com,*.example.org" || got.Spec.ResidentialProxy {
		t.Errorf("get reported %s", got.Spec.RawJSON())
	}
	listed, err := client.WindowsInstances.List(ctx, limrun.WindowsInstanceListParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) != 1 || listed.Items[0].Spec.Proxy.Name != "mine" {
		t.Errorf("list reported %+v", listed.Items)
	}

	spec = `"residentialProxy":true,"proxyCountry":"DE"`
	got, err = client.WindowsInstances.Get(ctx, "windows_1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Spec.ResidentialProxy || got.Spec.ProxyCountry != "DE" || got.Spec.JSON.Proxy.Valid() {
		t.Errorf("get reported %s", got.Spec.RawJSON())
	}
}

func TestProxyFailureMessage(t *testing.T) {
	for _, reason := range []string{"ProxyFailed", "Other"} {
		t.Run(reason, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnprocessableEntity)
				_ = json.NewEncoder(w).Encode(map[string]string{"reason": reason, "message": "The proxy rejected authentication."})
			}))
			defer srv.Close()
			client := limrun.NewClient(option.WithAPIKey("org-key"), option.WithBaseURL(srv.URL))
			_, err := client.MacosInstances.New(context.Background(), limrun.MacosInstanceNewParams{Wait: limrun.Bool(true), Spec: limrun.MacosInstanceNewParamsSpec{Proxy: limrun.String("home")}})
			if err == nil || calls.Load() != 1 {
				t.Fatalf("create error %v, %d attempts", err, calls.Load())
			}
			got, ok := limrun.ProxyFailureMessage(fmt.Errorf("create: %w", err))
			if reason == "ProxyFailed" {
				if !ok || got != "The proxy rejected authentication." {
					t.Fatalf("got %q, %v from %v", got, ok, err)
				}
			} else if ok || got != "" {
				t.Errorf("unrelated error reported as a proxy failure: %q", got)
			}
		})
	}
}
