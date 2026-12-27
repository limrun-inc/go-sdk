package limrun

import (
	"errors"
	"fmt"

	"github.com/limrun-inc/go-sdk/packages/param"
)

// stealthHomes is what a computer at home in each country the residential proxy
// offers reports to websites.
var stealthHomes = map[string]struct{ timezone, locale string }{
	"US": {"America/New_York", "en-US"},
	"DE": {"Europe/Berlin", "de-DE"},
	"NL": {"Europe/Amsterdam", "nl-NL"},
	"FI": {"Europe/Helsinki", "fi-FI"},
	"SG": {"Asia/Singapore", "en-SG"},
}

// withStealth returns spec with the settings Stealth stands for. The exit country
// is always named, because the time zone and locale have to match it, and the one a
// region would pick is not known here.
func withStealth(spec ChromeInstanceNewParamsSpec) (ChromeInstanceNewParamsSpec, error) {
	if !spec.Stealth {
		return spec, nil
	}
	if spec.Proxy.Valid() || spec.Tunnel.Valid() {
		return spec, errors.New("Spec.Stealth uses the residential proxy, so it cannot be combined with Spec.Proxy or Spec.Tunnel")
	}
	spec.ResidentialProxy = true
	country := spec.ProxyCountry.Or("US")
	spec.ProxyCountry = param.NewOpt(country)
	home := stealthHomes[country]
	timezone, locale := spec.Timezone.Or(home.timezone), spec.Locale.Or(home.locale)
	if timezone == "" || locale == "" {
		return spec, fmt.Errorf("Spec.Stealth knows no time zone and locale for %s: set Spec.Timezone and Spec.Locale, or use one of US, DE, NL, FI, SG as Spec.ProxyCountry", country)
	}
	spec.Timezone, spec.Locale = param.NewOpt(timezone), param.NewOpt(locale)
	spec.HideAutomation = param.NewOpt(spec.HideAutomation.Or(true))
	return spec, nil
}
