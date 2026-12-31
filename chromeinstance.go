package limrun

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/limrun-inc/go-sdk/internal/apijson"
	"github.com/limrun-inc/go-sdk/internal/apiquery"
	"github.com/limrun-inc/go-sdk/internal/requestconfig"
	"github.com/limrun-inc/go-sdk/option"
	"github.com/limrun-inc/go-sdk/packages/pagination"
	"github.com/limrun-inc/go-sdk/packages/param"
	"github.com/limrun-inc/go-sdk/packages/respjson"
	"github.com/limrun-inc/go-sdk/session"
)

// ChromeInstanceService contains methods and other services that help with
// interacting with the limrun API.
//
// A Chrome instance is one Chrome browser on Linux. CreateClient returns a
// client that drives its screen, records it and opens URLs; scripts drive the
// browser itself through the DevTools protocol at `<Status.APIURL>/cdp`.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewChromeInstanceService] method instead.
type ChromeInstanceService struct {
	Options []option.RequestOption
}

// NewChromeInstanceService generates a new service that applies the given options
// to each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewChromeInstanceService(opts ...option.RequestOption) (r ChromeInstanceService) {
	r = ChromeInstanceService{}
	r.Options = opts
	return
}

// Create a Chrome instance
func (r *ChromeInstanceService) New(ctx context.Context, params ChromeInstanceNewParams, opts ...option.RequestOption) (res *ChromeInstance, err error) {
	if params.Spec, err = withStealth(params.Spec); err != nil {
		return nil, err
	}
	if params.Spec.Proxy, err = residentialProxyRequest(params.Spec.ResidentialProxy, params.Spec.Proxy, params.Spec.Tunnel, params.Spec.ProxyCountry); err != nil {
		return nil, err
	}
	opts = slices.Concat(r.Options, opts)
	path := "v1/chrome_instances"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// List Chrome instances
func (r *ChromeInstanceService) List(ctx context.Context, query ChromeInstanceListParams, opts ...option.RequestOption) (res *pagination.Items[ChromeInstance], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "v1/chrome_instances"
	cfg, err := requestconfig.NewRequestConfig(ctx, http.MethodGet, path, query, &res, opts...)
	if err != nil {
		return nil, err
	}
	err = cfg.Execute()
	if err != nil {
		return nil, err
	}
	res.SetPageConfig(cfg, raw)
	return res, nil
}

// List Chrome instances
func (r *ChromeInstanceService) ListAutoPaging(ctx context.Context, query ChromeInstanceListParams, opts ...option.RequestOption) *pagination.ItemsAutoPager[ChromeInstance] {
	return pagination.NewItemsAutoPager(r.List(ctx, query, opts...))
}

// Delete Chrome instance with given ID
func (r *ChromeInstanceService) Delete(ctx context.Context, id string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if id == "" {
		err = errors.New("missing required id parameter")
		return err
	}
	path := fmt.Sprintf("v1/chrome_instances/%s", url.PathEscape(id))
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

// Get Chrome instance with given ID
func (r *ChromeInstanceService) Get(ctx context.Context, id string, opts ...option.RequestOption) (res *ChromeInstance, err error) {
	opts = slices.Concat(r.Options, opts)
	if id == "" {
		err = errors.New("missing required id parameter")
		return nil, err
	}
	path := fmt.Sprintf("v1/chrome_instances/%s", url.PathEscape(id))
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Update labels or delegated permissions of a live Chrome instance. It
// requires the ETag from a live Get in params.IfMatch.
func (r *ChromeInstanceService) Update(ctx context.Context, id string, params ChromeInstanceUpdateParams, opts ...option.RequestOption) error {
	if id == "" {
		return errors.New("missing required id parameter")
	}
	opts = slices.Concat(r.Options, opts, []option.RequestOption{option.WithHeader("If-Match", params.IfMatch), option.WithHeader("Accept", "*/*")})
	return requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, "v1/chrome_instances/"+url.PathEscape(id), params, nil, opts...)
}

type ChromeInstance struct {
	Metadata ChromeInstanceMetadata `json:"metadata" api:"required"`
	Spec     ChromeInstanceSpec     `json:"spec" api:"required"`
	Status   ChromeInstanceStatus   `json:"status" api:"required"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		Metadata    respjson.Field
		Spec        respjson.Field
		Status      respjson.Field
		ExtraFields map[string]respjson.Field
		raw         string
	} `json:"-"`
}

// Returns the unmodified JSON received from the API
func (r ChromeInstance) RawJSON() string { return r.JSON.raw }
func (r *ChromeInstance) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceMetadata struct {
	ID             string            `json:"id" api:"required"`
	CreatedAt      time.Time         `json:"createdAt" api:"required" format:"date-time"`
	OrganizationID string            `json:"organizationId" api:"required"`
	DisplayName    string            `json:"displayName"`
	Labels         map[string]string `json:"labels"`
	// Immutable name that works like a folder path. Absent for an instance created
	// before names existed.
	Name string `json:"name"`
	// Time of the controller's termination event. Physical cleanup may follow.
	TerminatedAt time.Time `json:"terminatedAt" format:"date-time"`
	// When the deletion started, while the instance is terminating. For a deletion
	// requested while the region was unavailable it is also the billing cutoff, and it
	// stays after the instance is terminated.
	TerminatingAt time.Time `json:"terminatingAt" format:"date-time"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		ID             respjson.Field
		CreatedAt      respjson.Field
		OrganizationID respjson.Field
		DisplayName    respjson.Field
		Labels         respjson.Field
		Name           respjson.Field
		TerminatedAt   respjson.Field
		TerminatingAt  respjson.Field
		ExtraFields    map[string]respjson.Field
		raw            string
	} `json:"-"`
}

// Returns the unmodified JSON received from the API
func (r ChromeInstanceMetadata) RawJSON() string { return r.JSON.raw }
func (r *ChromeInstanceMetadata) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceSpec struct {
	InactivityTimeout string `json:"inactivityTimeout" api:"required" format:"duration"`
	Region            string `json:"region" api:"required"`
	// Maximum runtime regardless of activity.
	HardTimeout string `json:"hardTimeout" format:"duration"`
	// Current effective permissions. Present on live GETs; historical records may omit it.
	Role ChromeInstanceSpecRole `json:"role"`
	// The private tunnel the instance named at create.
	Tunnel string `json:"tunnel"`
	// The proxy the instance named at create, as recorded then. The browser sends
	// these domains through this proxy for the instance's whole life.
	Proxy ChromeInstanceSpecProxy `json:"proxy"`
	// The instance sends its traffic through the residential proxy Limrun runs. It
	// then reports no Proxy: that proxy is not one of the organization's.
	ResidentialProxy bool `json:"residentialProxy"`
	// The country the residential proxy exits in for this instance: the one its
	// create named, or the one chosen for the site it runs on. Empty on any other
	// instance, before the instance is placed, and where no choice is offered.
	ProxyCountry string `json:"proxyCountry"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		InactivityTimeout respjson.Field
		Region            respjson.Field
		HardTimeout       respjson.Field
		Role              respjson.Field
		Tunnel            respjson.Field
		Proxy             respjson.Field
		ResidentialProxy  respjson.Field
		ProxyCountry      respjson.Field
		ExtraFields       map[string]respjson.Field
		raw               string
	} `json:"-"`
}

// Returns the unmodified JSON received from the API
func (r ChromeInstanceSpec) RawJSON() string { return r.JSON.raw }
func (r *ChromeInstanceSpec) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceSpecProxy struct {
	// The proxy's ID. A proxy made again under the same name is another proxy.
	ID string `json:"id" api:"required"`
	// The name the instance was created with.
	Name string `json:"name" api:"required"`
	// The proxy's domains when the instance was created. A proxy that takes all
	// traffic has the single entry `*`.
	Domains []string `json:"domains" api:"required"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		ID          respjson.Field
		Name        respjson.Field
		Domains     respjson.Field
		ExtraFields map[string]respjson.Field
		raw         string
	} `json:"-"`
}

// Returns the unmodified JSON received from the API
func (r ChromeInstanceSpecProxy) RawJSON() string { return r.JSON.raw }
func (r *ChromeInstanceSpecProxy) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceSpecRole struct {
	Permissions []string `json:"permissions"`
	JSON        struct {
		Permissions respjson.Field
		ExtraFields map[string]respjson.Field
		raw         string
	} `json:"-"`
}

func (r ChromeInstanceSpecRole) RawJSON() string { return r.JSON.raw }
func (r *ChromeInstanceSpecRole) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceStatus struct {
	// Any of "unknown", "creating", "assigned", "ready", "terminating", "terminated".
	State string `json:"state" api:"required"`
	// Base URL of the instance's API. The browser's DevTools protocol is a WebSocket
	// at `<apiUrl>/cdp`, which takes `token` as a Bearer Authorization header.
	APIURL string `json:"apiUrl"`
	// The screen-streaming WebSocket.
	EndpointWebSocketURL string `json:"endpointWebSocketUrl"`
	ErrorMessage         string `json:"errorMessage"`
	// A signed token that grants only streaming on this instance: it opens the
	// screen-streaming WebSocket and nothing else, so a browser can hold it while
	// `token` stays on your backend. Create, get and list return it to callers with
	// full control of the instance; get and list only while the instance runs.
	StreamToken string `json:"streamToken"`
	// Machine-readable reason for instance termination. Present when state is
	// "terminating" or "terminated". New values may be added over time, so treat any
	// unrecognized value as "Unknown". Known values:
	//
	//   - "UserRequested": terminated by a delete request to the API.
	//   - "InactivityTimeout": the timeout given in spec.inactivityTimeout elapsed.
	//   - "HardTimeout": the timeout given in spec.hardTimeout elapsed.
	//   - "CapacityTimeout": no instance was free when it was created, and none freed
	//     up before its wait for capacity ended.
	//   - "ProxyFailed": the proxy failed to start. See ErrorMessage.
	//   - "Unknown": terminated for a cause the platform did not attribute, including
	//     instances that failed to get ready during creation. See errorMessage for
	//     details when available.
	TerminationReason string `json:"terminationReason"`
	// A control token for this instance. Grants runtime access and reads, but cannot
	// create, update, or delete instance records.
	Token string `json:"token"`
	// The profile save the instance runs when it terminates, under spec.snapshot.key.
	// Absent until the instance is deleted.
	Snapshot ChromeInstanceStatusSnapshot `json:"snapshot"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		State                respjson.Field
		APIURL               respjson.Field
		EndpointWebSocketURL respjson.Field
		ErrorMessage         respjson.Field
		StreamToken          respjson.Field
		TerminationReason    respjson.Field
		Token                respjson.Field
		Snapshot             respjson.Field
		ExtraFields          map[string]respjson.Field
		raw                  string
	} `json:"-"`
}

// ChromeInstanceStatusSnapshot is the profile save a Chrome instance runs when it
// terminates.
type ChromeInstanceStatusSnapshot struct {
	// The save requested at termination. Absent until the instance is deleted.
	Save *ChromeInstanceStatusSnapshotSave `json:"save,omitempty"`
}

type ChromeInstanceStatusSnapshotSave struct {
	// Known values: "requested", "quiescing", "archiving", "uploading",
	// "published", "skipped", "failed", "timed_out". New values may be added over
	// time.
	Phase   string `json:"phase"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// Returns the unmodified JSON received from the API
func (r ChromeInstanceStatus) RawJSON() string { return r.JSON.raw }
func (r *ChromeInstanceStatus) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceNewParams struct {
	// Return a running instance instead of creating a new one when the request names
	// it. With metadata.name, only the instance with exactly that name matches. With
	// metadata.labels, the instance's labels must equal them exactly. A request with
	// both needs both to match, and labels without a name search the folder the new
	// instance would land in. A request with neither always creates. Reusing it
	// requires control permission on that instance.
	ReuseIfExists param.Opt[bool] `query:"reuseIfExists,omitzero" json:"-"`
	// Return after the instance is ready to connect.
	Wait     param.Opt[bool]                 `query:"wait,omitzero" json:"-"`
	Metadata ChromeInstanceNewParamsMetadata `json:"metadata,omitzero"`
	Spec     ChromeInstanceNewParamsSpec     `json:"spec,omitzero"`
	paramObj
}

func (r ChromeInstanceNewParams) MarshalJSON() (data []byte, err error) {
	type shadow ChromeInstanceNewParams
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *ChromeInstanceNewParams) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

// URLQuery serializes [ChromeInstanceNewParams]'s query parameters as
// `url.Values`.
func (r ChromeInstanceNewParams) URLQuery() (v url.Values, err error) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatComma,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type ChromeInstanceNewParamsMetadata struct {
	DisplayName param.Opt[string] `json:"displayName,omitzero"`
	// Immutable name that works like a folder path, for example u/u123/preview. A
	// permission can target the name or a folder it lies in. Without one, the
	// instance is named after its ID inside the caller's default folder: the
	// person's home folder for a session or a personal API key, shared for an
	// organization API key.
	Name   param.Opt[string] `json:"name,omitzero"`
	Labels map[string]string `json:"labels,omitzero"`
	paramObj
}

func (r ChromeInstanceNewParamsMetadata) MarshalJSON() (data []byte, err error) {
	type shadow ChromeInstanceNewParamsMetadata
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *ChromeInstanceNewParamsMetadata) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceNewParamsSpec struct {
	// Maximum runtime regardless of activity. Omit to use the organization default
	// for this platform. Set to "0" to disable the hard timeout.
	HardTimeout param.Opt[string] `json:"hardTimeout,omitzero" format:"duration"`
	// After how many minutes of inactivity should the instance be terminated. The
	// timer starts once the instance becomes ready. Example values 1m, 10m, 3h.
	// Omitting this value or passing a non-positive duration uses the organization's
	// Chrome default.
	InactivityTimeout param.Opt[string] `json:"inactivityTimeout,omitzero" format:"duration"`
	// Keeps pages from noticing the scripts that drive the browser through the
	// DevTools protocol, such as Playwright's and Puppeteer's. Those scripts then get
	// no console messages or uncaught errors from their pages, and Playwright's
	// page.setContent does not work. exposeFunction, and what Playwright builds on it,
	// such as routeWebSocket, fails with an error. A page can still notice a console
	// log capture while one runs. Stealth turns this on.
	HideAutomation param.Opt[bool] `json:"hideAutomation,omitzero"`
	// Automatically interact with supported CAPTCHA challenges. Challenge images are
	// sent to DeepInfra when recognition is needed. Customer input takes priority.
	// Disabled by default.
	SolveCaptchas param.Opt[bool] `json:"solveCaptchas,omitzero"`
	// The BCP 47 language tag the browser uses for its interface and asks pages for,
	// such as de-DE. Omit to keep en-US.
	Locale param.Opt[string] `json:"locale,omitzero"`
	// Stealth makes websites less likely to block the browser. It sets
	// ResidentialProxy, HideAutomation, and the Timezone and Locale of the country the
	// proxy exits in: ProxyCountry, or the United States without one. A Timezone,
	// Locale or HideAutomation of your own is kept. It cannot be combined with Proxy
	// or Tunnel. HideAutomation says what a script gives up for it.
	Stealth bool `json:"-"`
	// The IANA time zone the browser and its pages run in, such as Europe/Berlin.
	// Omit to keep UTC.
	Timezone param.Opt[string] `json:"timezone,omitzero"`
	// Where the instance will be created: a region name, a region group name, or a
	// pipe-separated, ordered list of regions, each tried first in that order. If not
	// given, the region is decided based on scheduling clues (client IP) and
	// availability. A region is a preference, not a hard pin: the request always
	// overflows to every other available region, ordered by proximity, when the
	// preferred ones are full.
	//
	// Deprecated: a region is only a preference, not a hard pin; use Jurisdiction to
	// constrain where the instance runs.
	Region param.Opt[string] `json:"region,omitzero"`
	// ClientLocation takes precedence over ClientIP regardless of clue order.
	// ClientLocation requires clientLocation with both latitude and longitude. Without
	// an explicit location or non-empty ClientIP, routing uses the request's
	// geolocated coordinates, then the connecting client IP.
	Clues []ChromeInstanceNewParamsSpecClue `json:"clues,omitzero"`
	// Extensions the browser loads before the instance turns ready, at most 10. Each
	// is a zip of an unpacked Manifest V3 extension, the folder that holds
	// manifest.json. Upload it as an asset, or give a URL to download it from.
	InitialAssets []ChromeInstanceNewParamsSpecInitialAsset `json:"initialAssets,omitzero"`
	// Restricts scheduling to regions in the given jurisdiction. Unlike region, this
	// is a hard constraint: the request never overflows to a region outside the
	// jurisdiction and fails when no region in the jurisdiction has capacity. A region
	// belongs to a jurisdiction when its name starts with the jurisdiction prefix. A
	// region preference pointing outside the jurisdiction is ignored.
	//
	// Any of "us", "eu", "as".
	Jurisdiction string `json:"jurisdiction,omitzero"`
	// Inline instance role. Omit for the organization's compatibility default.
	Role ChromeInstanceNewParamsSpecRole `json:"role,omitzero"`
	// Names the browser cannot reach, for pages and everything they load. Each entry
	// is an exact name, or a `*.` wildcard that covers every subdomain but not the
	// name itself: blocking a whole site takes both `example.com` and
	// `*.example.com`. The list is in force before the instance becomes ready; change
	// it later with the instance client's SetBlockedDomains. A DevTools script cannot
	// give a browser context a proxy of its own while names are blocked.
	BlockedDomains []string `json:"blockedDomains,omitzero"`
	// Names a private tunnel, created in the console (Network) or the API, that
	// serves this instance. Creation fails while no connector (`lim tunnel run`)
	// holds it, and the instance becomes ready only after the tunnel attaches. The
	// browser then reaches the tunnel's destinations through it.
	Tunnel param.Opt[string] `json:"tunnel,omitzero"`
	// Names one of the organization's proxies, created in the console (Network) or
	// with `client.Proxies.New`. The browser sends the proxy's domains through it
	// for the instance's whole life; domains added later apply to new instances
	// only. A proxy that takes all traffic carries every connection the browser
	// opens. An instance takes a tunnel or a proxy, not both.
	Proxy param.Opt[string] `json:"proxy,omitzero"`
	// ResidentialProxy sends the browser's traffic through a residential proxy that
	// Limrun runs, so sites see a residential address instead of a datacenter one.
	// Every connection the browser opens goes through it for the instance's whole
	// life. If the proxy cannot carry a connection it fails, and never falls back
	// to a direct one. Limrun enables this per organization; elsewhere the create
	// is refused. It cannot be combined with Proxy or Tunnel. New sends it as the
	// proxy value an older API refuses.
	ResidentialProxy bool `json:"-"`
	// ProxyCountry is the country the residential proxy exits in, as an uppercase
	// ISO 3166-1 alpha-2 code such as "DE". Only with ResidentialProxy or Stealth.
	// With ResidentialProxy alone, leave it out for the country closest to the
	// hardware the instance is placed on. A country that is not offered there is
	// refused, never replaced by another; the instance reports the effective one in
	// Spec.ProxyCountry.
	ProxyCountry param.Opt[string] `json:"-"`
	// HTTP headers the instance adds, next to `Limrun-Instance-Id`, to every
	// inspected request it sends through a tunnel, so a service behind one shared
	// tunnel can tell instances apart. The network capture shows them, so do not put
	// secrets here: use TunnelHeadersFromSecret for those.
	TunnelHeaders map[string]string `json:"tunnelHeaders,omitzero"`
	// Headers every inspected tunnel request carries, read from the organization's
	// secrets instead of given as values: header names mapped to secret TIDs or
	// `name/<exact-name>`. The instance reads each secret with its own role's
	// permissions when it starts and keeps the value in memory; Limrun APIs never
	// receive it. Together with TunnelHeaders, at most 16.
	TunnelHeadersFromSecret map[string]string `json:"tunnelHeadersFromSecret,omitzero"`
	// The size of the browser's screen in pixels. Both sides are even numbers from 320
	// to 3840. Omit to keep 1280x800.
	Screen ChromeInstanceNewParamsSpecScreen `json:"screen,omitzero"`
	// The browser profile to restore before the instance turns ready, and to save
	// when it terminates: cookies, site storage, saved logins and preferences. A
	// profile is an asset of kind ChromeSnapshot, so Role must let the instance read
	// the names it restores and create, upload and update the key it saves.
	Snapshot ChromeInstanceNewParamsSpecSnapshot `json:"snapshot,omitzero"`
	paramObj
}

func (r ChromeInstanceNewParamsSpec) MarshalJSON() (data []byte, err error) {
	type shadow ChromeInstanceNewParamsSpec
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *ChromeInstanceNewParamsSpec) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

func init() {
	apijson.RegisterFieldValidator[ChromeInstanceNewParamsSpec](
		"jurisdiction", "us", "eu", "as",
	)
}

// The properties Kind, Source are required.
type ChromeInstanceNewParamsSpecInitialAsset struct {
	// Any of "Extension".
	Kind string `json:"kind,omitzero" api:"required"`
	// Any of "URL", "AssetName", "AssetID".
	Source    string            `json:"source,omitzero" api:"required"`
	AssetID   param.Opt[string] `json:"assetId,omitzero"`
	AssetName param.Opt[string] `json:"assetName,omitzero"`
	URL       param.Opt[string] `json:"url,omitzero"`
	paramObj
}

func (r ChromeInstanceNewParamsSpecInitialAsset) MarshalJSON() (data []byte, err error) {
	type shadow ChromeInstanceNewParamsSpecInitialAsset
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *ChromeInstanceNewParamsSpecInitialAsset) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

func init() {
	apijson.RegisterFieldValidator[ChromeInstanceNewParamsSpecInitialAsset](
		"kind", "Extension",
	)
	apijson.RegisterFieldValidator[ChromeInstanceNewParamsSpecInitialAsset](
		"source", "URL", "AssetName", "AssetID",
	)
}

// The size of the browser's screen in pixels.
//
// The properties Height, Width are required.
type ChromeInstanceNewParamsSpecScreen struct {
	Height int64 `json:"height" api:"required"`
	Width  int64 `json:"width" api:"required"`
	paramObj
}

func (r ChromeInstanceNewParamsSpecScreen) MarshalJSON() (data []byte, err error) {
	type shadow ChromeInstanceNewParamsSpecScreen
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *ChromeInstanceNewParamsSpecScreen) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceNewParamsSpecSnapshot struct {
	// Asset name the profile is saved under when the instance terminates, and
	// restored from when RestoreKeys is empty.
	Key param.Opt[string] `json:"key,omitzero"`
	// Names to restore from, tried in order: the exact name first, then the newest
	// name starting with it. A profile saved by a later Chromium is skipped for the
	// next name.
	RestoreKeys []string `json:"restoreKeys,omitzero"`
	paramObj
}

func (r ChromeInstanceNewParamsSpecSnapshot) MarshalJSON() (data []byte, err error) {
	type shadow ChromeInstanceNewParamsSpecSnapshot
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *ChromeInstanceNewParamsSpecSnapshot) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type ChromeInstanceNewParamsSpecRole struct {
	// Asset permissions delegated by the creator. An empty array grants nothing.
	Permissions []string `json:"permissions,omitzero"`
	paramObj
}

func (r ChromeInstanceNewParamsSpecRole) MarshalJSON() ([]byte, error) {
	type shadow ChromeInstanceNewParamsSpecRole
	return param.MarshalObject(r, (*shadow)(&r))
}

// The property Kind is required.
type ChromeInstanceNewParamsSpecClue struct {
	// Any of "ClientIP", "ClientLocation".
	Kind     string            `json:"kind,omitzero" api:"required"`
	ClientIP param.Opt[string] `json:"clientIp,omitzero"`
	// Required for ClientLocation. Both coordinates must be finite and within their
	// ranges. This location takes precedence over ClientIP.
	ClientLocation *ChromeInstanceNewParamsSpecClueClientLocation `json:"clientLocation,omitzero"`
	paramObj
}

func (r ChromeInstanceNewParamsSpecClue) MarshalJSON() (data []byte, err error) {
	type shadow ChromeInstanceNewParamsSpecClue
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *ChromeInstanceNewParamsSpecClue) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

func init() {
	apijson.RegisterFieldValidator[ChromeInstanceNewParamsSpecClue](
		"kind", "ClientIP", "ClientLocation",
	)
}

type ChromeInstanceNewParamsSpecClueClientLocation struct {
	// Latitude in decimal degrees, from -90 to 90 inclusive. Zero is valid.
	Latitude float64 `json:"latitude" api:"required"`
	// Longitude in decimal degrees, from -180 to 180 inclusive. Zero is valid.
	Longitude float64 `json:"longitude" api:"required"`
	paramObj
}

func (r ChromeInstanceNewParamsSpecClueClientLocation) MarshalJSON() ([]byte, error) {
	type shadow ChromeInstanceNewParamsSpecClueClientLocation
	return param.MarshalObject(r, (*shadow)(&r))
}

type ChromeInstanceListParams struct {
	EndingBefore param.Opt[string] `query:"endingBefore,omitzero" json:"-"`
	// Labels filter to apply to instances to return. Expects a comma-separated list of
	// key=value pairs (e.g., env=prod,region=us-west).
	LabelSelector param.Opt[string] `query:"labelSelector,omitzero" json:"-"`
	// Maximum number of items to be returned. The default is 50 and the most 500; a
	// larger value returns 500.
	Limit         param.Opt[int64]  `query:"limit,omitzero" json:"-"`
	StartingAfter param.Opt[string] `query:"startingAfter,omitzero" json:"-"`
	// State filter to apply to Chrome instances to return. Each comma-separated
	// state will be used as part of an OR clause, e.g. "assigned,ready" will return
	// all instances that are either assigned or ready.
	//
	// Valid states: creating, assigned, ready, terminating, terminated, unknown
	State param.Opt[string] `query:"state,omitzero" json:"-"`
	paramObj
}

// URLQuery serializes [ChromeInstanceListParams]'s query parameters as
// `url.Values`.
func (r ChromeInstanceListParams) URLQuery() (v url.Values, err error) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatComma,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type ChromeInstanceUpdateParams struct {
	// Required quoted ETag from a live GET. Missing/empty values are rejected;
	// a concurrent change returns HTTP 412. Unconditional updates are not supported.
	IfMatch string `json:"-"`
	// Replaces all customer labels. Use {} to clear them. Omission preserves labels.
	Metadata ChromeInstanceUpdateParamsMetadata `json:"metadata,omitzero"`
	Spec     ChromeInstanceUpdateParamsSpec     `json:"spec,omitzero"`
	paramObj
}

func (r ChromeInstanceUpdateParams) MarshalJSON() ([]byte, error) {
	type shadow ChromeInstanceUpdateParams
	return param.MarshalObject(r, (*shadow)(&r))
}

type ChromeInstanceUpdateParamsMetadata struct {
	Labels map[string]string `json:"labels,omitzero"`
	paramObj
}

func (r ChromeInstanceUpdateParamsMetadata) MarshalJSON() ([]byte, error) {
	type shadow ChromeInstanceUpdateParamsMetadata
	return param.MarshalObject(r, (*shadow)(&r))
}

type ChromeInstanceUpdateParamsSpec struct {
	Role ChromeInstanceUpdateParamsSpecRole `json:"role,omitzero"`
	paramObj
}

func (r ChromeInstanceUpdateParamsSpec) MarshalJSON() ([]byte, error) {
	type shadow ChromeInstanceUpdateParamsSpec
	return param.MarshalObject(r, (*shadow)(&r))
}

type ChromeInstanceUpdateParamsSpecRole struct {
	// Replaces the complete list. Use [] to remove delegated permissions.
	Permissions []string `json:"permissions,omitzero"`
	paramObj
}

func (r ChromeInstanceUpdateParamsSpecRole) MarshalJSON() ([]byte, error) {
	type shadow ChromeInstanceUpdateParamsSpecRole
	return param.MarshalObject(r, (*shadow)(&r))
}

// ListRecordings lists the instance's persisted screen recordings, also after
// it ends, until each expires.
func (r *ChromeInstanceService) ListRecordings(ctx context.Context, id string, opts ...option.RequestOption) ([]session.Artifact, error) {
	return r.listSessionArtifacts(ctx, id, session.Recording, opts...)
}

// ListAppLogs lists the instance's persisted console captures, each a JSONL
// file of LogLines, until each expires.
func (r *ChromeInstanceService) ListAppLogs(ctx context.Context, id string, opts ...option.RequestOption) ([]session.Artifact, error) {
	return r.listSessionArtifacts(ctx, id, session.AppLog, opts...)
}

// ListNetworkLogs lists the instance's persisted network captures, each a
// HAR, until each expires.
func (r *ChromeInstanceService) ListNetworkLogs(ctx context.Context, id string, opts ...option.RequestOption) ([]session.Artifact, error) {
	return r.listSessionArtifacts(ctx, id, session.NetworkLog, opts...)
}

func (r *ChromeInstanceService) listSessionArtifacts(ctx context.Context, id string, kind session.ArtifactKind, opts ...option.RequestOption) (res []session.Artifact, err error) {
	opts = append(opts, option.WithQuery("kind", string(kind)))
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, "v1/chrome_instances/"+url.PathEscape(id)+"/session_artifacts", nil, &res, slices.Concat(r.Options, opts)...)
	return
}
