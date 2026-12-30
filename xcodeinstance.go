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
)

// XcodeInstanceService contains methods and other services that help with
// interacting with the limrun API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewXcodeInstanceService] method instead.
type XcodeInstanceService struct {
	Options []option.RequestOption
}

// NewXcodeInstanceService generates a new service that applies the given options
// to each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewXcodeInstanceService(opts ...option.RequestOption) (r XcodeInstanceService) {
	r = XcodeInstanceService{}
	r.Options = opts
	return
}

// Create an Xcode instance
func (r *XcodeInstanceService) New(ctx context.Context, params XcodeInstanceNewParams, opts ...option.RequestOption) (res *XcodeInstance, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "v1/xcode_instances"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// List Xcode instances
func (r *XcodeInstanceService) List(ctx context.Context, query XcodeInstanceListParams, opts ...option.RequestOption) (res *pagination.Items[XcodeInstance], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "v1/xcode_instances"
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

// List Xcode instances
func (r *XcodeInstanceService) ListAutoPaging(ctx context.Context, query XcodeInstanceListParams, opts ...option.RequestOption) *pagination.ItemsAutoPager[XcodeInstance] {
	return pagination.NewItemsAutoPager(r.List(ctx, query, opts...))
}

// Delete Xcode instance with given name
func (r *XcodeInstanceService) Delete(ctx context.Context, id string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if id == "" {
		err = errors.New("missing required id parameter")
		return err
	}
	path := fmt.Sprintf("v1/xcode_instances/%s", url.PathEscape(id))
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

// Get Xcode instance with given ID
func (r *XcodeInstanceService) Get(ctx context.Context, id string, opts ...option.RequestOption) (res *XcodeInstance, err error) {
	opts = slices.Concat(r.Options, opts)
	if id == "" {
		err = errors.New("missing required id parameter")
		return nil, err
	}
	path := fmt.Sprintf("v1/xcode_instances/%s", url.PathEscape(id))
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

type XcodeInstance struct {
	Metadata XcodeInstanceMetadata `json:"metadata" api:"required"`
	Spec     XcodeInstanceSpec     `json:"spec" api:"required"`
	Status   XcodeInstanceStatus   `json:"status" api:"required"`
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
func (r XcodeInstance) RawJSON() string { return r.JSON.raw }
func (r *XcodeInstance) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type XcodeInstanceMetadata struct {
	ID             string            `json:"id" api:"required"`
	CreatedAt      time.Time         `json:"createdAt" api:"required" format:"date-time"`
	OrganizationID string            `json:"organizationId" api:"required"`
	DisplayName    string            `json:"displayName"`
	Labels         map[string]string `json:"labels"`
	// Immutable name that works like a folder path. Absent for an instance created
	// before names existed.
	Name         string    `json:"name"`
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
func (r XcodeInstanceMetadata) RawJSON() string { return r.JSON.raw }
func (r *XcodeInstanceMetadata) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type XcodeInstanceSpec struct {
	// Current effective permissions. Present on live GETs; historical records may omit it.
	Role XcodeInstanceSpecRole `json:"role"`

	InactivityTimeout string `json:"inactivityTimeout" api:"required" format:"duration"`
	Region            string `json:"region" api:"required"`
	HardTimeout       string `json:"hardTimeout" format:"duration"`
	// The private tunnel the instance named at create.
	Tunnel string `json:"tunnel"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		Role respjson.Field

		InactivityTimeout respjson.Field
		Region            respjson.Field
		HardTimeout       respjson.Field
		Tunnel            respjson.Field
		ExtraFields       map[string]respjson.Field
		raw               string
	} `json:"-"`
}

// Returns the unmodified JSON received from the API
func (r XcodeInstanceSpec) RawJSON() string { return r.JSON.raw }
func (r *XcodeInstanceSpec) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type XcodeInstanceStatus struct {
	Token string `json:"token"`
	// Any of "unknown", "creating", "assigned", "ready", "terminating", "terminated".
	State        string `json:"state" api:"required"`
	APIURL       string `json:"apiUrl"`
	ErrorMessage string `json:"errorMessage"`
	// Machine-readable reason for instance termination. Present when state is
	// "terminating" or "terminated". New values may be added over time, so treat any
	// unrecognized value as "Unknown". Known values:
	//
	//   - "UserRequested": terminated by a delete request to the API.
	//   - "InactivityTimeout": the timeout given in spec.inactivityTimeout elapsed.
	//   - "HardTimeout": the timeout given in spec.hardTimeout elapsed.
	//   - "CapacityTimeout": no instance was free when it was created, and none freed
	//     up before its wait for capacity ended.
	//   - "Unknown": terminated for a cause the platform did not attribute, including
	//     instances that failed to get ready during creation. See errorMessage for
	//     details when available.
	TerminationReason string `json:"terminationReason"`
	// JSON contains metadata for fields, check presence with [respjson.Field.Valid].
	JSON struct {
		Token             respjson.Field
		State             respjson.Field
		APIURL            respjson.Field
		ErrorMessage      respjson.Field
		TerminationReason respjson.Field
		ExtraFields       map[string]respjson.Field
		raw               string
	} `json:"-"`
}

// Returns the unmodified JSON received from the API
func (r XcodeInstanceStatus) RawJSON() string { return r.JSON.raw }
func (r *XcodeInstanceStatus) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type XcodeInstanceNewParams struct {

	// If there is another instance with given labels and region, return that one
	// instead of creating a new instance.
	ReuseIfExists param.Opt[bool] `query:"reuseIfExists,omitzero" json:"-"`
	// Return after the instance is ready to connect.
	Wait     param.Opt[bool]                `query:"wait,omitzero" json:"-"`
	Metadata XcodeInstanceNewParamsMetadata `json:"metadata,omitzero"`
	Spec     XcodeInstanceNewParamsSpec     `json:"spec,omitzero"`
	paramObj
}

func (r XcodeInstanceNewParams) MarshalJSON() (data []byte, err error) {
	type shadow XcodeInstanceNewParams
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *XcodeInstanceNewParams) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

// URLQuery serializes [XcodeInstanceNewParams]'s query parameters as `url.Values`.
func (r XcodeInstanceNewParams) URLQuery() (v url.Values, err error) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatComma,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type XcodeInstanceNewParamsMetadata struct {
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

func (r XcodeInstanceNewParamsMetadata) MarshalJSON() (data []byte, err error) {
	type shadow XcodeInstanceNewParamsMetadata
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *XcodeInstanceNewParamsMetadata) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type XcodeInstanceNewParamsSpec struct {
	Snapshot *XcodeSnapshotConfig `json:"-"`
	Cache    *XcodeCacheConfig    `json:"cache,omitzero"`
	// Inline instance role. Omit for the organization's compatibility default.
	Role XcodeInstanceNewParamsSpecRole `json:"role,omitzero"`

	// After how many minutes should the instance be terminated. Example values 1m,
	// 10m, 3h. Default is "0" which means no hard timeout.
	HardTimeout param.Opt[string] `json:"hardTimeout,omitzero" format:"duration"`
	// After how many minutes of inactivity should the instance be terminated. The
	// timer starts once the instance becomes ready. Example values 1m, 10m, 3h.
	// Default is 5m. Providing "0" uses the organization's default inactivity timeout.
	InactivityTimeout param.Opt[string] `json:"inactivityTimeout,omitzero" format:"duration"`
	// Names a private tunnel, created in the console (Network) or the API, that
	// serves this instance. Creation fails while no connector (`lim tunnel run`)
	// holds it, and the instance becomes ready only after the tunnel attaches.
	// Builds and commands reach the tunnel's hosts through an HTTP proxy that
	// HTTP_PROXY and HTTPS_PROXY name, which git over HTTP(S), Swift packages,
	// CocoaPods and curl use. Downloads through URLSession, such as Swift package
	// binary targets and registries, git over SSH and other raw TCP do not.
	Tunnel param.Opt[string] `json:"tunnel,omitzero"`
	// Where the instance will be created. If not given, the region is decided based on
	// scheduling clues (client IP) and availability.
	//
	// A region is a preference, not a hard pin: the request always overflows to every
	// other available region, ordered by proximity, when the preferred ones are full.
	//
	// Accepted values:
	//
	//   - A specific region name (e.g. "us-west1"). It is tried first, then the
	//     remaining regions in order of proximity to it. Scheduling clues (client IP)
	//     are ignored when a region is given.
	//   - A region group name (e.g. "us", "eu"). Its member regions are tried first in
	//     their listed order, then the remaining regions by proximity to the first
	//     member.
	//   - A pipe-separated, ordered list of regions (e.g. "us-east1|us-west1"). Those
	//     are tried first in the given order, then the remaining regions by proximity to
	//     the first.
	Region param.Opt[string]                `json:"region,omitzero"`
	Clues  []XcodeInstanceNewParamsSpecClue `json:"clues,omitzero"`
	// Restricts scheduling to regions in the given jurisdiction. Unlike region, this
	// is a hard constraint: the request never overflows to a region outside the
	// jurisdiction and fails when no region in the jurisdiction has capacity. A region
	// belongs to a jurisdiction when its name starts with the jurisdiction prefix,
	// e.g. "eu-north1" is in "eu". A region preference pointing outside the
	// jurisdiction is ignored.
	//
	// Any of "us", "eu", "as".
	Jurisdiction string `json:"jurisdiction,omitzero"`
	paramObj
}

func (r XcodeInstanceNewParamsSpec) MarshalJSON() (data []byte, err error) {
	if r.Snapshot != nil {
		if r.Cache != nil {
			return nil, errors.New("use either spec.snapshot or the legacy spec.cache, not both")
		}
		r.Cache = r.Snapshot
	}
	type shadow XcodeInstanceNewParamsSpec
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *XcodeInstanceNewParamsSpec) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

func init() {
	apijson.RegisterFieldValidator[XcodeInstanceNewParamsSpec](
		"jurisdiction", "us", "eu", "as",
	)
}

// The property Kind is required.
type XcodeInstanceNewParamsSpecClue struct {
	// Required for ClientLocation. Both coordinates must be finite and within their
	// ranges. This location takes precedence over ClientIP.
	ClientLocation *XcodeInstanceNewParamsSpecClueClientLocation `json:"clientLocation,omitzero"`

	// Any of "ClientIP".
	Kind     string            `json:"kind,omitzero" api:"required"`
	ClientIP param.Opt[string] `json:"clientIp,omitzero"`
	paramObj
}

func (r XcodeInstanceNewParamsSpecClue) MarshalJSON() (data []byte, err error) {
	type shadow XcodeInstanceNewParamsSpecClue
	return param.MarshalObject(r, (*shadow)(&r))
}
func (r *XcodeInstanceNewParamsSpecClue) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

func init() {
	apijson.RegisterFieldValidator[XcodeInstanceNewParamsSpecClue](
		"kind", "ClientIP", "ClientLocation", "OSVersion",
	)
}

type XcodeInstanceListParams struct {
	EndingBefore param.Opt[string] `query:"endingBefore,omitzero" json:"-"`
	// Labels filter to apply to instances to return. Expects a comma-separated list of
	// key=value pairs (e.g., env=prod,region=us-west).
	LabelSelector param.Opt[string] `query:"labelSelector,omitzero" json:"-"`
	// Maximum number of items to be returned. The default is 50.
	Limit         param.Opt[int64]  `query:"limit,omitzero" json:"-"`
	StartingAfter param.Opt[string] `query:"startingAfter,omitzero" json:"-"`
	// State filter to apply to Xcode instances to return. Each comma-separated state
	// will be used as part of an OR clause, e.g. "assigned,ready" will return all
	// instances that are either assigned or ready.
	//
	// Valid states: creating, assigned, ready, terminating, terminated, unknown
	State param.Opt[string] `query:"state,omitzero" json:"-"`
	paramObj
}

// URLQuery serializes [XcodeInstanceListParams]'s query parameters as
// `url.Values`.
func (r XcodeInstanceListParams) URLQuery() (v url.Values, err error) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatComma,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type XcodeInstanceSpecRole struct {
	Permissions []string `json:"permissions"`
	JSON        struct {
		Permissions respjson.Field
		ExtraFields map[string]respjson.Field
		raw         string
	} `json:"-"`
}

func (r XcodeInstanceSpecRole) RawJSON() string { return r.JSON.raw }
func (r *XcodeInstanceSpecRole) UnmarshalJSON(data []byte) error {
	return apijson.UnmarshalRoot(data, r)
}

type XcodeInstanceUpdateParams struct {
	// Required quoted ETag from a live GET. Missing/empty values are rejected;
	// a concurrent change returns HTTP 412. Unconditional updates are not supported.
	IfMatch string `json:"-"`
	// Replaces all customer labels. Use {} to clear them. Omission preserves labels.
	Metadata XcodeInstanceUpdateParamsMetadata `json:"metadata,omitzero"`
	Spec     XcodeInstanceUpdateParamsSpec     `json:"spec,omitzero"`
	paramObj
}

func (r XcodeInstanceUpdateParams) MarshalJSON() ([]byte, error) {
	type shadow XcodeInstanceUpdateParams
	return param.MarshalObject(r, (*shadow)(&r))
}

type XcodeInstanceUpdateParamsMetadata struct {
	Labels map[string]string `json:"labels,omitzero"`
	paramObj
}

func (r XcodeInstanceUpdateParamsMetadata) MarshalJSON() ([]byte, error) {
	type shadow XcodeInstanceUpdateParamsMetadata
	return param.MarshalObject(r, (*shadow)(&r))
}

type XcodeInstanceUpdateParamsSpec struct {
	Role XcodeInstanceUpdateParamsSpecRole `json:"role,omitzero"`
	paramObj
}

func (r XcodeInstanceUpdateParamsSpec) MarshalJSON() ([]byte, error) {
	type shadow XcodeInstanceUpdateParamsSpec
	return param.MarshalObject(r, (*shadow)(&r))
}

type XcodeInstanceUpdateParamsSpecRole struct {
	// Replaces the complete list. Use [] to remove delegated permissions.
	Permissions []string `json:"permissions,omitzero"`
	paramObj
}

func (r XcodeInstanceUpdateParamsSpecRole) MarshalJSON() ([]byte, error) {
	type shadow XcodeInstanceUpdateParamsSpecRole
	return param.MarshalObject(r, (*shadow)(&r))
}

type XcodeInstanceNewParamsSpecRole struct {
	// Asset permissions delegated by the creator. An empty array grants nothing.
	Permissions []string `json:"permissions,omitzero"`
	paramObj
}

func (r XcodeInstanceNewParamsSpecRole) MarshalJSON() ([]byte, error) {
	type shadow XcodeInstanceNewParamsSpecRole
	return param.MarshalObject(r, (*shadow)(&r))
}

type XcodeInstanceNewParamsSpecClueClientLocation struct {
	// Latitude in decimal degrees, from -90 to 90 inclusive. Zero is valid.
	Latitude float64 `json:"latitude" api:"required"`
	// Longitude in decimal degrees, from -180 to 180 inclusive. Zero is valid.
	Longitude float64 `json:"longitude" api:"required"`
	paramObj
}

func (r XcodeInstanceNewParamsSpecClueClientLocation) MarshalJSON() ([]byte, error) {
	type shadow XcodeInstanceNewParamsSpecClueClientLocation
	return param.MarshalObject(r, (*shadow)(&r))
}

func (r *XcodeInstanceService) Update(ctx context.Context, id string, params XcodeInstanceUpdateParams, opts ...option.RequestOption) error {
	opts = slices.Concat(r.Options, opts, []option.RequestOption{option.WithHeader("If-Match", params.IfMatch), option.WithHeader("Accept", "*/*")})
	return requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, "v1/xcode_instances/"+url.PathEscape(id), params, nil, opts...)
}
