package limrun

import (
	"errors"
	"regexp"

	"github.com/limrun-inc/go-sdk/packages/param"
)

// residentialProxy is what a create names in spec.proxy to ask for the
// residential proxy Limrun runs.
const residentialProxy = "limrun/residential"

var proxyCountry = regexp.MustCompile(`^[A-Z]{2}$`)

// residentialProxyRequest returns the spec.proxy a create sends: the caller's
// own proxy, or the value that asks for the residential proxy, with its exit
// country when one is named.
//
// Both ride in the proxy value. An API that predates the residential proxy, or
// its countries, would ignore a new field and start an instance that connects
// directly or exits somewhere else. It refuses these values, which are no valid
// proxy names. A country without the residential proxy would do nothing, so it
// is refused here.
func residentialProxyRequest(residential bool, proxy, tunnel, country param.Opt[string]) (param.Opt[string], error) {
	if !residential {
		if country.Valid() {
			return proxy, errors.New("Spec.ProxyCountry applies to Spec.ResidentialProxy only")
		}
		return proxy, nil
	}
	if proxy.Valid() || tunnel.Valid() {
		return proxy, errors.New("Spec.ResidentialProxy cannot be combined with Spec.Proxy or Spec.Tunnel")
	}
	if !country.Valid() {
		return param.NewOpt(residentialProxy), nil
	}
	if !proxyCountry.MatchString(country.Value) {
		return proxy, errors.New("Spec.ProxyCountry is an uppercase two-letter country code, such as DE")
	}
	return param.NewOpt(residentialProxy + "/" + country.Value), nil
}
