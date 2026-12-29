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

// WindowsInstanceService contains methods and other services that help with
// interacting with the limrun API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewWindowsInstanceService] method instead.
type WindowsInstanceService struct {
	Options []option.RequestOption
}

// NewWindowsInstanceService generates a new service that applies the given options
// to each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewWindowsInstanceService(opts ...option.RequestOption) (r WindowsInstanceService) {
	r = WindowsInstanceService{}
	r.Options = opts
	return
}

// Create a Windows instance
func (r *WindowsInstanceService) New(ctx context.Context, params WindowsInstanceNewParams, opts ...option.RequestOption) (res *WindowsInstance, err error) {
	if params.Spec.Proxy, err = residentialProxyRequest(params.Spec.ResidentialProxy, params.Spec.Proxy, param.Opt[string]{}, params.Spec.ProxyCountry); err != nil {
		return nil, err
	}
	opts = slices.Concat(r.Options, opts)
	path := "v1/windows_instances"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// List Windows instances
func (r *WindowsInstanceService) List(ctx context.Context, query WindowsInstanceListParams, opts ...option.RequestOption) (res *pagination.Items[WindowsInstance], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "v1/windows_instances"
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

// List Windows instances
func (r *WindowsInstanceService) ListAutoPaging(ctx context.Context, query WindowsInstanceListParams, opts ...option.RequestOption) *pagination.ItemsAutoPager[WindowsInstance] {
	return pagination.NewItemsAutoPager(r.List(ctx, query, opts...))
}

// Delete Windows instance with given name
func (r *WindowsInstanceService) Delete(ctx context.Context, id string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if id == "" {
		err = errors.New("missing required id parameter")
		return err
	}
	path := fmt.Sprintf("v1/windows_instances/%s", url.PathEscape(id))
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

// Get Windows instance with given ID
func (r *WindowsInstanceService) Get(ctx context.Context, id string, opts ...option.RequestOption) (res *WindowsInstance, err error) {
	opts = slices.Concat(r.Options, opts)
	if id == "" {
		err = errors.New("missing required id parameter")
		return nil, err
	}
	path := fmt.Sprintf("v1/windows_instances/%s", url.PathEscape(id))
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Update labels or delegated permissions of a live Windows instance. It
// requires the ETag from a live Get in params.IfMatch.
func (r *WindowsInstanceService) Update(ctx context.Context, id string, params WindowsInstanceUpdateParams, opts ...option.RequestOption) error {
	if id == "" {
		return errors.New("missing required id parameter")
	}
	opts = slices.Concat(r.Options, opts, []option.RequestOption{option.WithHeader("If-Match", params.IfMatch), option.WithHeader("Accept", "*/*")})
	return requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, "v1/windows_instances/"+url.PathEscape(id), params, nil, opts...)
}

type WindowsInstance struct {
	Metadata WindowsInstanceMetadata `json:"metadata" api:"required"`
	Spec     WindowsInstanceSpec     `json:"spec" api:"required"`
	Status   WindowsInstanceStatus   `json:"status" api:"required"`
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
func (r WindowsInstance) RawJSON() string { return r.JSON.raw }
func (r *WindowsInstance) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type WindowsInstanceMetadata struct {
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
func (r WindowsInstanceMetadata) RawJSON() string { return r.JSON.raw }
func (r *WindowsInstanceMetadata) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type WindowsInstanceSpec struct {
	// Current effective permissions. Present on live GETs; historical records may omit it.
	Role WindowsInstanceSpecRole `json:"role"`

	InactivityTimeout string `json:"inactivityTimeout" api:"required" format:"duration"`
	Region            string `json:"region" api:"required"`
	// Maximum runtime regardless of activity.
	HardTimeout string `json:"hardTimeout" format:"duration"`
	// The proxy the instance named at create, as recorded then.
	Proxy WindowsInstanceSpecProxy `json:"proxy"`
	// The instance sends its traffic through the residential proxy Limrun runs. It
	// then reports no Proxy: that proxy is not one of the organization's.
	ResidentialProxy bool `json:"residentialProxy"`
	// The country the residential proxy exits in for this instance: the one its
	// create named, or the one chosen for the site it runs on. Empty on any other
	// instance, before the instance is placed, and where no choice is offered.
	ProxyCountry string `json:"proxyCountry"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		Role respjson.Field

		InactivityTimeout respjson.Field
		Region            respjson.Field
		HardTimeout       respjson.Field
		Proxy             respjson.Field
		ResidentialProxy  respjson.Field
		ProxyCountry      respjson.Field
		ExtraFields       map[string]respjson.Field
		raw               string
	} `json:"-"`
}

// Returns the unmodified JSON received from the API
func (r WindowsInstanceSpec) RawJSON() string { return r.JSON.raw }
func (r *WindowsInstanceSpec) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type WindowsInstanceSpecRole struct {
	Permissions []string `json:"permissions"`
	JSON        struct {
		Permissions respjson.Field
		ExtraFields map[string]respjson.Field
		raw         string
	} `json:"-"`
}

func (r WindowsInstanceSpecRole) RawJSON() string { return r.JSON.raw }
func (r *WindowsInstanceSpecRole) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type WindowsInstanceStatus struct {
	// A signed token that grants only streaming on this instance: it opens the
	// screen-streaming WebSocket and nothing else, so a browser can hold it while
	// `token` stays on your backend. Create, get and list return it to callers with
	// full control of the instance; get and list only while the instance runs.
	StreamToken string `json:"streamToken"`

	// A control token for this instance. Grants runtime access and reads, but cannot
	// create, update, or delete instance records.
	Token string `json:"token"`
	// Any of "unknown", "creating", "assigned", "ready", "terminating", "terminated".
	State  string `json:"state" api:"required"`
	APIURL string `json:"apiUrl"`
	// The screen-streaming WebSocket.
	EndpointWebSocketURL string `json:"endpointWebSocketUrl"`
	ErrorMessage         string `json:"errorMessage"`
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
	// The disk snapshot save the instance runs when it terminates, under the key a
	// client gave the guest client's RestoreSnapshot. Absent until the instance is
	// deleted.
	Snapshot WindowsInstanceStatusSnapshot `json:"snapshot"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		StreamToken respjson.Field

		Token                respjson.Field
		State                respjson.Field
		APIURL               respjson.Field
		EndpointWebSocketURL respjson.Field
		ErrorMessage         respjson.Field
		TerminationReason    respjson.Field
		Snapshot             respjson.Field
		ExtraFields          map[string]respjson.Field
		raw                  string
	} `json:"-"`
}

// Returns the unmodified JSON received from the API
func (r WindowsInstanceStatus) RawJSON() string { return r.JSON.raw }
func (r *WindowsInstanceStatus) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

// WindowsInstanceStatusSnapshot is the disk snapshot save a Windows instance runs
// when it terminates.
type WindowsInstanceStatusSnapshot struct {
	// The save requested at termination. Absent until the instance is deleted.
	Save *WindowsInstanceStatusSnapshotSave `json:"save,omitempty"`
}

type WindowsInstanceStatusSnapshotSave struct {
	// Known values: "requested", "quiescing", "archiving", "uploading",
	// "published", "skipped", "failed", "timed_out". New values may be added over
	// time.
	Phase   string `json:"phase"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

type WindowsInstanceNewParams struct {

	// Return a running instance instead of creating a new one when the request names
	// it. With metadata.name, only the instance with exactly that name matches. With
	// metadata.labels, the instance's labels must equal them exactly. A request with
	// both needs both to match, and labels without a name search the folder the new
	// instance would land in. A request with neither always creates. Reusing it
	// requires control permission on that instance.
	ReuseIfExists param.Opt[bool] `query:"reuseIfExists,omitzero" json:"-"`
	// Return after the instance is ready to connect.
	Wait     param.Opt[bool]                  `query:"wait,omitzero" json:"-"`
	Metadata WindowsInstanceNewParamsMetadata `json:"metadata,omitzero"`
	Spec     WindowsInstanceNewParamsSpec     `json:"spec,omitzero"`
	paramObj
}

func (r WindowsInstanceNewParams) MarshalJSON() (data []byte, err error) {
	type shadow WindowsInstanceNewParams
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *WindowsInstanceNewParams) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

// URLQuery serializes [WindowsInstanceNewParams]'s query parameters as
// `url.Values`.
func (r WindowsInstanceNewParams) URLQuery() (v url.Values, err error) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatComma,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type WindowsInstanceNewParamsMetadata struct {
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

func (r WindowsInstanceNewParamsMetadata) MarshalJSON() (data []byte, err error) {
	type shadow WindowsInstanceNewParamsMetadata
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *WindowsInstanceNewParamsMetadata) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type WindowsInstanceNewParamsSpec struct {
	// Inline instance role. Omit for the organization's compatibility default.
	Role WindowsInstanceNewParamsSpecRole `json:"role,omitzero"`

	// Maximum runtime regardless of activity. Omit to use the organization default
	// for this platform. Set to "0" to disable the hard timeout.
	HardTimeout param.Opt[string] `json:"hardTimeout,omitzero" format:"duration"`
	// After how many minutes of inactivity should the instance be terminated. The
	// timer starts once the instance becomes ready. Example values 1m, 10m, 3h.
	// Omitting this value or passing a non-positive duration uses the organization's
	// Windows default.
	InactivityTimeout param.Opt[string] `json:"inactivityTimeout,omitzero" format:"duration"`
	// Names one of the organization's proxies, created in the console (Network) or
	// with `client.Proxies.New`. The instance sends the proxy's domains through it
	// for its whole life, or everything through a proxy that takes all traffic. A
	// connection the proxy should carry fails if it cannot, and never connects
	// directly. Domains added later apply to new instances only.
	Proxy param.Opt[string] `json:"proxy,omitzero"`
	// ResidentialProxy sends the instance's traffic through a residential proxy that
	// Limrun runs, so sites see a residential address instead of a datacenter one.
	// Every TCP connection it opens to a public IPv4 address goes through it for the
	// instance's whole life. DNS lookups still leave from Limrun, other UDP is
	// refused and there is no IPv6. If the proxy cannot carry a connection it fails,
	// and never falls back to a direct one. Limrun enables this per organization;
	// elsewhere the create is refused. It cannot be combined with Proxy. New sends
	// it as the proxy value an older API refuses.
	ResidentialProxy bool `json:"-"`
	// ProxyCountry is the country the residential proxy exits in, as an uppercase
	// ISO 3166-1 alpha-2 code such as "DE". Only with ResidentialProxy. Leave it
	// out for the country closest to the hardware the instance is placed on. A
	// country that is not offered there is refused, never replaced by another; the
	// instance reports the effective one in Spec.ProxyCountry.
	ProxyCountry param.Opt[string] `json:"-"`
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
	Clues []WindowsInstanceNewParamsSpecClue `json:"clues,omitzero"`
	// Restricts scheduling to regions in the given jurisdiction. Unlike region, this
	// is a hard constraint: the request never overflows to a region outside the
	// jurisdiction and fails when no region in the jurisdiction has capacity. A region
	// belongs to a jurisdiction when its name starts with the jurisdiction prefix. A
	// region preference pointing outside the jurisdiction is ignored.
	//
	// Any of "us", "eu", "as".
	Jurisdiction string `json:"jurisdiction,omitzero"`
	paramObj
}

func (r WindowsInstanceNewParamsSpec) MarshalJSON() (data []byte, err error) {
	type shadow WindowsInstanceNewParamsSpec
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *WindowsInstanceNewParamsSpec) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

func init() {
	apijson.RegisterFieldValidator[WindowsInstanceNewParamsSpec](
		"jurisdiction", "us", "eu", "as",
	)
}

type WindowsInstanceNewParamsSpecRole struct {
	// Asset permissions delegated by the creator. An empty array grants nothing.
	Permissions []string `json:"permissions,omitzero"`
	paramObj
}

func (r WindowsInstanceNewParamsSpecRole) MarshalJSON() ([]byte, error) {
	type shadow WindowsInstanceNewParamsSpecRole
	return param.MarshalObject(r, (*shadow)(&r))
}

// The property Kind is required.
type WindowsInstanceNewParamsSpecClue struct {
	// Required for ClientLocation. Both coordinates must be finite and within their
	// ranges. This location takes precedence over ClientIP.
	ClientLocation *WindowsInstanceNewParamsSpecClueClientLocation `json:"clientLocation,omitzero"`

	// Any of "ClientIP", "ClientLocation".
	Kind     string            `json:"kind,omitzero" api:"required"`
	ClientIP param.Opt[string] `json:"clientIp,omitzero"`
	paramObj
}

func (r WindowsInstanceNewParamsSpecClue) MarshalJSON() (data []byte, err error) {
	type shadow WindowsInstanceNewParamsSpecClue
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *WindowsInstanceNewParamsSpecClue) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

func init() {
	apijson.RegisterFieldValidator[WindowsInstanceNewParamsSpecClue](
		"kind", "ClientIP", "ClientLocation",
	)
}

type WindowsInstanceNewParamsSpecClueClientLocation struct {
	// Latitude in decimal degrees, from -90 to 90 inclusive. Zero is valid.
	Latitude float64 `json:"latitude" api:"required"`
	// Longitude in decimal degrees, from -180 to 180 inclusive. Zero is valid.
	Longitude float64 `json:"longitude" api:"required"`
	paramObj
}

func (r WindowsInstanceNewParamsSpecClueClientLocation) MarshalJSON() ([]byte, error) {
	type shadow WindowsInstanceNewParamsSpecClueClientLocation
	return param.MarshalObject(r, (*shadow)(&r))
}

type WindowsInstanceListParams struct {
	EndingBefore param.Opt[string] `query:"endingBefore,omitzero" json:"-"`
	// Labels filter to apply to instances to return. Expects a comma-separated list of
	// key=value pairs (e.g., env=prod,region=us-west).
	LabelSelector param.Opt[string] `query:"labelSelector,omitzero" json:"-"`
	// Maximum number of items to be returned. The default is 50 and the most 500; a
	// larger value returns 500.
	Limit         param.Opt[int64]  `query:"limit,omitzero" json:"-"`
	StartingAfter param.Opt[string] `query:"startingAfter,omitzero" json:"-"`
	// State filter to apply to Windows instances to return. Each comma-separated
	// state will be used as part of an OR clause, e.g. "assigned,ready" will return
	// all instances that are either assigned or ready.
	//
	// Valid states: creating, assigned, ready, terminating, terminated, unknown
	State param.Opt[string] `query:"state,omitzero" json:"-"`
	paramObj
}

// URLQuery serializes [WindowsInstanceListParams]'s query parameters as
// `url.Values`.
func (r WindowsInstanceListParams) URLQuery() (v url.Values, err error) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatComma,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type WindowsInstanceUpdateParams struct {
	// Required quoted ETag from a live GET. Missing/empty values are rejected;
	// a concurrent change returns HTTP 412. Unconditional updates are not supported.
	IfMatch string `json:"-"`
	// Replaces all customer labels. Use {} to clear them. Omission preserves labels.
	Metadata WindowsInstanceUpdateParamsMetadata `json:"metadata,omitzero"`
	Spec     WindowsInstanceUpdateParamsSpec     `json:"spec,omitzero"`
	paramObj
}

func (r WindowsInstanceUpdateParams) MarshalJSON() ([]byte, error) {
	type shadow WindowsInstanceUpdateParams
	return param.MarshalObject(r, (*shadow)(&r))
}

type WindowsInstanceUpdateParamsMetadata struct {
	Labels map[string]string `json:"labels,omitzero"`
	paramObj
}

func (r WindowsInstanceUpdateParamsMetadata) MarshalJSON() ([]byte, error) {
	type shadow WindowsInstanceUpdateParamsMetadata
	return param.MarshalObject(r, (*shadow)(&r))
}

type WindowsInstanceUpdateParamsSpec struct {
	Role WindowsInstanceUpdateParamsSpecRole `json:"role,omitzero"`
	paramObj
}

func (r WindowsInstanceUpdateParamsSpec) MarshalJSON() ([]byte, error) {
	type shadow WindowsInstanceUpdateParamsSpec
	return param.MarshalObject(r, (*shadow)(&r))
}

type WindowsInstanceUpdateParamsSpecRole struct {
	// Replaces the complete list. Use [] to remove delegated permissions.
	Permissions []string `json:"permissions,omitzero"`
	paramObj
}

func (r WindowsInstanceUpdateParamsSpecRole) MarshalJSON() ([]byte, error) {
	type shadow WindowsInstanceUpdateParamsSpecRole
	return param.MarshalObject(r, (*shadow)(&r))
}

// ListRecordings lists the instance's persisted screen recordings, also after
// it ends, until each expires.
func (r *WindowsInstanceService) ListRecordings(ctx context.Context, id string, opts ...option.RequestOption) (res []session.Artifact, err error) {
	opts = append(opts, option.WithQuery("kind", string(session.Recording)))
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, "v1/windows_instances/"+url.PathEscape(id)+"/session_artifacts", nil, &res, slices.Concat(r.Options, opts)...)
	return
}

// The proxy a Windows instance named at create, as recorded then.
type WindowsInstanceSpecProxy struct {
	// The proxy's ID. A proxy made again under the same name is another proxy.
	ID string `json:"id" api:"required"`
	// The proxy's name when the instance was created.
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
func (r WindowsInstanceSpecProxy) RawJSON() string { return r.JSON.raw }
func (r *WindowsInstanceSpecProxy) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}
