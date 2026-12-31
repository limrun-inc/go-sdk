![Limrun Go SDK](https://raw.githubusercontent.com/limrun-inc/go-sdk/main/.github/cover.png)

# Limrun Go API Library

<!-- x-release-please-start-version -->

<a href="https://pkg.go.dev/github.com/limrun-inc/go-sdk"><img src="https://pkg.go.dev/badge/github.com/limrun-inc/go-sdk.svg" alt="Go Reference"></a>

<!-- x-release-please-end -->

The Limrun Go library provides access to the [Limrun API](https://docs.limrun.com),
iOS simulators, Android emulators, macOS virtual machines, and Xcode and Gradle
build sandboxes.
It includes app monitoring, log streams, file sync, and network tunnels.

The instance clients and helpers follow the TypeScript SDK's protocols.

See the [examples index](examples/README.md) for the Go equivalents of all TypeScript SDK examples, including simulator monitoring, builds, recording, and fullstack integration.

## Installation

<!-- x-release-please-start-version -->

```go
import (
	"github.com/limrun-inc/go-sdk" // imported as limrun
)
```

<!-- x-release-please-end -->

Or to pin the version:

<!-- x-release-please-start-version -->

```sh
go get -u 'github.com/limrun-inc/go-sdk@v0.38.2'
```

<!-- x-release-please-end -->

## Workload identity federation

Authenticate with a JWT from your identity provider after an organization admin
creates a [federation binding](https://docs.limrun.com/docs/platform/workload-identity-federation).
Point the client at a file your runtime keeps current, such as a Kubernetes projected token:

```go
client := limrun.NewClient(option.WithWorkloadIdentity(option.WorkloadIdentityOptions{
    TokenFile: "/var/run/identity/token",
    BindingID: "binding_REPLACE_WITH_BINDING_ID",
}))
```

Or pass the JWT itself in `Token`. A token is exchanged as is on every renewal, so it stops
working once that JWT expires. Set `TokenSource` instead when the client outlives the JWT;
the SDK calls it for every exchange:

```go
client := limrun.NewClient(option.WithWorkloadIdentity(option.WorkloadIdentityOptions{
    TokenSource: func(ctx context.Context) (string, error) { return getIDTokenFromYourProvider(ctx) },
    BindingID:   "binding_REPLACE_WITH_BINDING_ID",
}))
```

When several sources are set, `TokenSource` wins over `Token`, and `Token` over `TokenFile`.

Some platforms never show the JWT to the workload. Their egress proxy adds it to outbound
requests instead. Configure the proxy to send the JWT to `sts.limrun.com` in the
`X-Limrun-Subject-Token` header, and set `TokenInjected` so the client sends none:

```go
client := limrun.NewClient(option.WithWorkloadIdentity(option.WorkloadIdentityOptions{
    TokenInjected: true,
    BindingID:     "binding_REPLACE_WITH_BINDING_ID",
}))
```

`TokenInjected` cannot be combined with another source. If the proxy terminates TLS with its
own certificate authority, add it to the system trust store.

Alternatively, set `LIMRUN_WORKLOAD_IDENTITY_BINDING_ID` and one of
`LIMRUN_WORKLOAD_IDENTITY_TOKEN` (the JWT), `LIMRUN_WORKLOAD_IDENTITY_TOKEN_FILE`, or
`LIMRUN_WORKLOAD_IDENTITY_TOKEN_INJECTED=true`, and use the default client constructor. An API key takes precedence over workload identity when
configured. The SDK caches a short-lived Limrun access token and reads the identity again on
renewal. The access token never outlives the JWT it was exchanged for. `LIMRUN_STS_BASE_URL`
overrides the default token service at `https://sts.limrun.com`.

The instance's `status.token` grants `control` on that instance. It permits runtime
operations and reading the instance record, but cannot create, update, or delete
instance records. Use your configured API key or federated client for those calls,
with the corresponding `create`, `update`, or `delete` permission. Existing `all`
grants include both runtime control and lifecycle management. See the
[permissions reference](https://docs.limrun.com/docs/reference/permissions).

## Requirements

This library requires Go 1.26+.

For production builds, use a currently supported Go release with the latest security patches.

`StartXcrunShim` and `PrepareMaestroRun` also require Node.js on `PATH` to run
the shared xcrun shim. `PrepareMaestroRun` requires the Maestro CLI, and
`StartADBTunnel` requires `adb`. Other SDK operations do not require these tools.

## Usage

See [api.md](api.md) for the services, instance clients, and helper packages.

```go
package main

import (
	"context"
	"fmt"

	"github.com/limrun-inc/go-sdk"
	"github.com/limrun-inc/go-sdk/option"
)

func main() {
	client := limrun.NewClient(
		option.WithAPIKey("My API Key"), // defaults to os.LookupEnv("LIM_API_KEY")
	)
	androidInstance, err := client.AndroidInstances.New(context.TODO(), limrun.AndroidInstanceNewParams{})
	if err != nil {
		panic(err.Error())
	}
	fmt.Printf("%+v\n", androidInstance.Metadata)
}

```

### Monitor an iOS app and stream syslog

Create an instance client from a ready instance, then register `MonitorApp`.
Its exit callback receives recent logs and structured crash details. The monitor
keeps watching across app launches until you call `Stop` or close the client.
`WatchApp` observes one exit. `StreamSyslog` uses a separate WebSocket and returns
batches of log lines through `Lines()`.

The [iOS monitoring example](examples/ios-monitor/main.go) combines these APIs and
stops on Ctrl+C:

```sh
export LIM_API_KEY='your-api-key'
go run ./examples/ios-monitor -instance ios_example -bundle com.example.app
```

For direct connections, use `ios.NewClient(apiURL, token)` or
`android.NewClient(apiURL, token)` from `websocket/ios` or `websocket/android`.
An instance token expires after some hours. An open connection outlives it, but a
reconnect or a new request needs a valid one. When a client or tunnel runs longer than
that, add `ios.WithTokenSource`, `android.WithTokenSource` or `build.WithTokenSource`
with a function that returns the current token. It runs for every connection and
request, so return a token you already hold while it is valid.
The function must stop when its context ends, which happens after 30 seconds. An error or
an empty token counts as a failed attempt.

Xcode and Gradle instance services also provide `CreateClient`, with build
operations defined in the `build` package. `MacosInstances.CreateClient` returns
a client from the `macos` package that runs shell commands, syncs folders and
moves files in and out of the guest, enables SSH, forwards ports into the guest,
and drives its screen. `WindowsInstances.CreateClient` returns a client from the
`windows` package that runs PowerShell or cmd commands, syncs folders and moves
files in and out of the guest, enables SSH, forwards ports into the guest,
drives the screen, reads and acts on its elements through UI Automation with the
macOS client's element methods, and installs, launches and stops apps. Its
element trees and `windows.Selector` use UI Automation's own property names,
such as `AutomationId`, `Name` and `ControlType`. Windows guest paths
are absolute, such as `C:\work\app`, or relative to the logged-on user's profile
folder, such as `~\app`.

Android screen recordings include speaker audio by default. Pass
`&android.RecordingOptions{Audio: limrun.BoolPtr(false)}` for silent video.
`StartSpeakerRecording(ctx, &android.SpeakerRecordingOptions{RecordingID: "run-1"})`
records speaker output alone, even without a live viewer. Stop and download the
48 kHz mono WAV with
`StopSpeakerRecording(ctx, "run-1", &android.SpeakerRecordingDestination{LocalPath: "speaker.wav"})`.
An empty stop ID selects the latest active speaker recording. These calls require
an Android runtime with speaker recording support.

### Keep a simulator's apps and data between instances

A simulator snapshot keeps the installed user apps, their data, the keychain and
supported privacy permissions. `Spec.Snapshot` restores one at creation and
saves it at termination. To encrypt the snapshot, create the instance without
`Spec.Snapshot` and give the key to the running simulator instead. The role then
grants the snapshot like any asset, under the name `shared/<key>`: read to
restore it, and create, upload and update to save it. Restore before changing
anything on the simulator:

```go
sim, err := client.IosInstances.New(ctx, limrun.IosInstanceNewParams{
	Wait: limrun.Bool(true),
	Spec: limrun.IosInstanceNewParamsSpec{
		Role: limrun.IosInstanceNewParamsSpecRole{Permissions: []string{
			"asset:name/shared/my-app:read",
			"asset:name/shared/my-app:create",
			"asset:name/shared/my-app:upload",
			"asset:name/shared/my-app:update",
		}},
	},
})
if err != nil {
	panic(err)
}
device, err := client.IosInstances.CreateClient(*sim)
if err != nil {
	panic(err)
}
defer device.Close()
snapshot, err := device.RestoreSnapshot(ctx, ios.RestoreSnapshotOptions{
	Key:           "my-app",
	EncryptionKey: os.Getenv("SNAPSHOT_ENCRYPTION_KEY"),
})
```

`snapshot.Restore.Phase` ends as `restored`, `skipped` when nothing is saved
under the key yet, or `failed`. A restore that fails with reason `key_missing`
or `key_mismatch` may be retried with another key; until one opens the
snapshot, the instance does not save. Asking with another snapshot key answers
HTTP 409, and an image that predates snapshot requests answers
`ios.ErrSnapshotRequestUnavailable`.

`EncryptionKey` is a base64 AES-256 key, such as the output of
`openssl rand -base64 32`, given on every restore of that snapshot. Limrun
stores no copy, so a lost key makes the snapshot unreadable.

### Encrypt an Xcode sandbox's disk snapshot

An Xcode sandbox restores and saves the snapshot keys in `Spec.Snapshot`. To
encrypt that snapshot, give the key to the sandbox right after creating it,
before any sync, build or Xcode selection:

```go
sandbox, err := client.XcodeInstances.New(ctx, limrun.XcodeInstanceNewParams{
	Wait: limrun.Bool(true),
	Spec: limrun.XcodeInstanceNewParamsSpec{
		Snapshot: &limrun.XcodeSnapshotConfig{Key: limrun.String("my-app")},
	},
})
if err != nil {
	panic(err)
}
xcode, err := client.XcodeInstances.CreateClient(*sandbox)
if err != nil {
	panic(err)
}
snapshot, err := xcode.RestoreSnapshot(ctx, build.XcodeSnapshotRestoreOptions{
	EncryptionKey: os.Getenv("SNAPSHOT_ENCRYPTION_KEY"),
})
```

The sandbox restores again with the key and encrypts the snapshot it saves.
`snapshot.Restore.Phase` ends as `restored`, `disabled` when nothing matched the
snapshot keys at creation, or `failed`; `client.XcodeInstances.GetCache` says
why nothing matched. A restore that fails with reason `key_missing`
or `key_mismatch` may be retried with another key until the sandbox is used;
until one opens the snapshot, the sandbox does not save. A restarted sandbox
forgets the key and saves nothing until it gets the key again. An image that
predates encrypted Xcode snapshots answers
`build.ErrXcodeSnapshotRequestUnavailable`; delete that sandbox, or it saves the
snapshot unencrypted. `EncryptionKey` works as for simulators.

### Keep a macOS guest's changes between instances

A disk snapshot keeps the files a macOS guest changed. It is an asset of kind
`MacOSSnapshot`, so the instance's role grants it like any asset: read on the
names it restores from, and create, upload and update on the name it saves
under. Restore once the instance is ready; the instance saves under `Key` when
it terminates:

```go
mac, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{
	Wait: limrun.Bool(true),
	Spec: limrun.MacosInstanceNewParamsSpec{
		Role: limrun.MacosInstanceNewParamsSpecRole{Permissions: []string{
			"asset:name/my-mac*:read",
			"asset:name/my-mac:create",
			"asset:name/my-mac:upload",
			"asset:name/my-mac:update",
		}},
	},
})
if err != nil {
	panic(err)
}
guest, err := client.MacosInstances.CreateClient(*mac)
if err != nil {
	panic(err)
}
progress, err := guest.RestoreSnapshot(ctx, macos.RestoreSnapshotOptions{
	Key: "my-mac",
	OnProgress: func(p macos.SnapshotProgress) {
		fmt.Println(p.Phase, p.DoneBytes, p.TotalBytes)
	},
})
```

`progress.Phase` ends as `restored`, `skipped` or `failed`. Delete the instance
with `client.MacosInstances.Delete` when you are done.

To encrypt the snapshot, set `EncryptionKey` to a base64 AES-256 key, such as
the output of `openssl rand -base64 32`, on every restore of that snapshot.
Limrun stores no copy, so a lost key makes the snapshot unreadable.

To keep build output or secrets out of the snapshot, set `ExcludePaths` with
the key, such as `[]string{"~/**/node_modules", "~/MyApp/.env"}`. Each path,
absolute or relative to the guest user's home, leaves out what it names and
everything under it.

### Keep a Windows guest's changes between instances

A Windows instance keeps a disk snapshot the same way: an asset of kind
`WindowsSnapshot` holding what the guest changed, such as installed apps and
tools, services, scheduled tasks, certificates, and the user's files and
settings. The role grants it as for macOS, and a snapshot restores only onto an
image of the same Windows build and lineage:

```go
win, err := client.WindowsInstances.New(ctx, limrun.WindowsInstanceNewParams{
	Wait: limrun.Bool(true),
	Spec: limrun.WindowsInstanceNewParamsSpec{
		Role: limrun.WindowsInstanceNewParamsSpecRole{Permissions: []string{
			"asset:name/my-pc*:read",
			"asset:name/my-pc:create",
			"asset:name/my-pc:upload",
			"asset:name/my-pc:update",
		}},
	},
})
if err != nil {
	panic(err)
}
guest, err := client.WindowsInstances.CreateClient(*win)
if err != nil {
	panic(err)
}
progress, err := guest.RestoreSnapshot(ctx, windows.RestoreSnapshotOptions{
	Key:          "my-pc",
	ExcludePaths: []string{`~\**\node_modules`, `C:\work\build`},
})
```

`EncryptionKey` works as on macOS. An image that keeps no snapshots, or an instance
that is gone, answers `windows.ErrSnapshotsUnavailable`.

### Add headers to a macOS guest's requests

A macOS instance can add headers to its own requests to the domains you name,
next to `Limrun-Instance-Id`, with no tunnel. Give them in `Spec.Egress.Headers`:
the API takes no such field, so `New` leaves it out of the request, waits for
the instance to be ready even when `Wait` is false, sends the set to the
instance, and returns only once it is applied. Header values stay in the
instance's memory; a secret is read with the instance's role:

```go
mac, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{
	Spec: limrun.MacosInstanceNewParamsSpec{
		Role: limrun.MacosInstanceNewParamsSpecRole{Permissions: []string{"secret:name/api-key:read"}},
		Egress: &limrun.MacosEgress{Headers: &limrun.MacosEgressHeaders{
			Domains:    []string{"api.example.com", "*.example.net"},
			Values:     map[string]string{"X-Run-Id": "run-4812"},
			FromSecret: map[string]string{"Authorization": "name/api-key"},
		}},
	},
})
```

A 502, another 5xx or a network error is retried. If the instance refuses the
set, cannot read a secret, or the retries run out, `New` deletes the instance,
unless `ReuseIfExists` is set, and returns a `*limrun.MacosEgressHeadersError`.
The instance is labeled `egress-headers=<digest>` of the domains, header names
and secrets, so `ReuseIfExists` returns only an instance with the same egress
settings.

To change the set on a running instance, send the whole set again. Each call
replaces it:

```go
guest, err := client.MacosInstances.CreateClient(*mac)
if err != nil {
	panic(err)
}
_, err = guest.SetEgressHeaders(ctx, macos.EgressHeaders{
	Domains:    []string{"api.example.com"},
	Values:     map[string]string{"X-Run-Id": "run-4813"},
	FromSecret: map[string]string{"Authorization": "name/api-key"},
})
```

### Run a Chrome browser on Linux

A Chrome instance is one Chrome browser on Linux. Create one and wait
until it is ready, read it again by ID, and delete it when you are done:

```go
chrome, err := client.ChromeInstances.New(ctx, limrun.ChromeInstanceNewParams{
	Wait: limrun.Bool(true),
	Spec: limrun.ChromeInstanceNewParamsSpec{InactivityTimeout: limrun.String("10m")},
})
if err != nil {
	panic(err)
}
chrome, err = client.ChromeInstances.Get(ctx, chrome.Metadata.ID)
if err != nil {
	panic(err)
}
fmt.Println(chrome.Status.State, chrome.Status.APIURL)
err = client.ChromeInstances.Delete(ctx, chrome.Metadata.ID)
```

`ChromeInstances.CreateClient` returns a client from the `chrome` package that
opens a URL in the browser's first tab, takes screenshots, clicks, types,
presses keys, scrolls and drags on the browser's screen, and records it:

```go
browser, err := client.ChromeInstances.CreateClient(*chrome)
if err != nil {
	panic(err)
}
defer browser.Close()
if err := browser.OpenURL(ctx, "https://example.com", nil); err != nil {
	panic(err)
}
jpeg, err := browser.Screenshot(ctx)
```

Keep the browser away from sites with `BlockedDomains` in the create `Spec`, or
change the list while the instance runs. Each entry is an exact name or a `*.`
wildcard for its subdomains:

```go
_, err = browser.SetBlockedDomains(ctx, []string{"facebook.com", "*.facebook.com"})
```

The client also captures the browser's console and network. Pages can notice a
capture, so the browser runs without one until a client starts it. A network
capture reads each request from the browser, so HTTPS needs no certificate, and
streams HAR entries as a tunnel's inspection stream does:

```go
if _, err := browser.StartNetworkCapture(ctx, &chrome.NetworkCaptureOptions{
	Persist:   &chrome.PersistOption{},
	BodyLimit: 1 << 20,
}); err != nil {
	panic(err)
}
stream, err := browser.StreamNetworkCapture(ctx, tunnel.InspectionStreamOptions{
	OnEvent: func(e tunnel.InspectionEvent) {
		if e.Type == "complete" {
			fmt.Println(e.Complete["request"].(map[string]any)["url"])
		}
	},
})
if err != nil {
	panic(err)
}
// ... drive the browser ...
stream.Close()
err = browser.StopNetworkCapture(ctx) // Uploads the HAR; list it with ChromeInstances.ListNetworkLogs.
```

`StartAppLogCapture`, `StreamAppLogCapture` and `StopAppLogCapture` do the same
for the console, and `ChromeInstances.ListAppLogs` lists persisted captures.

Scripts drive the browser itself through the DevTools protocol: connect a
WebSocket to `<Status.APIURL>/cdp`, using `wss` in place of `https`, and send
`Status.Token` as a Bearer `Authorization` header.

### Send an instance's traffic through your own proxy

Save a forward proxy of yours once, such as a residential proxy provider's endpoint, and name
it when you create an instance. The proxy's username and password are named as secrets;
neither enters an instance.

```go
proxy, err := client.Proxies.New(ctx, organizationID, limrun.ProxyNewParams{
	Name:           "residential",
	URL:            "https://gate.example.com:7000",
	UsernameSecret: "name/provider/username",
	PasswordSecret: "name/provider/password",
	Domains:        []string{"example.com", "*.example.org"},
})
if err != nil {
	panic(err)
}

instance, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{
	Wait: limrun.Bool(true),
	Spec: limrun.MacosInstanceNewParamsSpec{Proxy: limrun.String(proxy.Name)},
})
if err != nil {
	panic(err)
}
fmt.Println(instance.Spec.Proxy.Domains)
```

The instance sends those domains through the proxy and everything else as usual. Android,
iOS and Windows instances take such a proxy the same way. On iOS the simulator's system HTTP and HTTPS
proxy carries it, so only traffic that follows the system proxy goes through it.
`{instance}` in a stored `Username` becomes
a stable key per instance, for a provider that gives each session its own address.

With `Domains: []string{limrun.ProxyAllTraffic}`, a macOS instance sends all its traffic
through the proxy, as do Android and Windows instances, and an iOS simulator all proxy-aware HTTP(S).
What that covers on a Mac:

- Every TCP connection the Mac opens to a public address goes through the proxy.
- UDP other than DNS is dropped, so browsers fall back from QUIC to TCP.
- DNS lookups still leave from Limrun, not through the proxy.
- The Mac has no IPv6.
- If the proxy fails, connections fail. Nothing leaves directly.


### Send an instance's traffic through a residential proxy that Limrun runs

Without a provider of your own, a Mac, iOS simulator, Android device, Windows guest or Chrome instance can use
Limrun's, for organizations it is enabled for. A Mac sends all its traffic through it:

```go
mac, err := client.MacosInstances.New(ctx, limrun.MacosInstanceNewParams{
	Spec: limrun.MacosInstanceNewParamsSpec{ResidentialProxy: true},
})
```

Every TCP connection the Mac opens to a public IPv4 address goes through a residential proxy.
UDP other than DNS is dropped, DNS lookups still leave from Limrun, and the Mac has no IPv6. If
the proxy cannot carry a connection, it fails: nothing falls back to a direct connection. It
cannot be combined with `Proxy` or `Tunnel`, and the instance reports `Spec.ResidentialProxy`.

`ProxyCountry` names the country it exits in for a managed proxy:

```go
Spec: limrun.MacosInstanceNewParamsSpec{ResidentialProxy: true, ProxyCountry: limrun.String("DE")},
```

Without it the country closest to the hardware the instance is placed on is chosen. A country
that is not offered there is refused, never replaced, and the instance reports the effective one
in `Spec.ProxyCountry`. It does not apply to a proxy of your own.

An iOS simulator takes the same field:

```go
simulator, err := client.IosInstances.New(ctx, limrun.IosInstanceNewParams{
	Spec: limrun.IosInstanceNewParamsSpec{ResidentialProxy: true},
})
```

The simulator's system HTTP and HTTPS proxy then points at the residential proxy before the
instance turns ready. Safari and apps that follow the system proxy leave through it, and a
request fails instead of connecting directly when the proxy cannot carry it. Traffic that
ignores the system proxy, such as raw sockets, UDP and an app that sets its own proxy
configuration, is not carried.

Android and Windows instances take it too, as `ResidentialProxy: true` in their create specs. Every
TCP connection the device or guest opens to a public IPv4 address goes through the proxy; UDP
other than DNS does not get out and there is no IPv6. A Windows instance also takes a proxy of
your own in `Proxy`.

### Request fields

The limrun library uses the [`omitzero`](https://tip.golang.org/doc/go1.24#encodingjsonpkgencodingjson)
semantics from the Go 1.24+ `encoding/json` release for request fields.

Required primitive fields (`int64`, `string`, etc.) feature the tag <code>\`json:"...,required"\`</code>. These
fields are always serialized, even their zero values.

Optional primitive types are wrapped in a `param.Opt[T]`. These fields can be set with the provided constructors, `limrun.String(string)`, `limrun.Int(int64)`, etc.

Any `param.Opt[T]`, map, slice, struct or string enum uses the
tag <code>\`json:"...,omitzero"\`</code>. Its zero value is considered omitted.

The `param.IsOmitted(any)` function can confirm the presence of any `omitzero` field.

```go
p := limrun.ExampleParams{
	ID:   "id_xxx",             // required property
	Name: limrun.String("..."), // optional property

	Point: limrun.Point{
		X: 0,             // required field will serialize as 0
		Y: limrun.Int(1), // optional field will serialize as 1
		// ... omitted non-required fields will not be serialized
	},

	Origin: limrun.Origin{}, // the zero value of [Origin] is considered omitted
}
```

To send `null` instead of a `param.Opt[T]`, use `param.Null[T]()`.
To send `null` instead of a struct `T`, use `param.NullStruct[T]()`.

```go
p.Name = param.Null[string]()       // 'null' instead of string
p.Point = param.NullStruct[Point]() // 'null' instead of struct

param.IsNull(p.Name)  // true
param.IsNull(p.Point) // true
```

Request structs contain a `.SetExtraFields(map[string]any)` method which can send non-conforming
fields in the request body. Extra fields overwrite any struct fields with a matching
key. For security reasons, only use `SetExtraFields` with trusted data.

To send a custom value instead of a struct, use `param.Override[T](value)`.

```go
// In cases where the API specifies a given type,
// but you want to send something else, use [SetExtraFields]:
p.SetExtraFields(map[string]any{
	"x": 0.01, // send "x" as a float instead of int
})

// Send a number instead of an object
custom := param.Override[limrun.FooParams](12)
```

### Request unions

Unions are represented as a struct with fields prefixed by "Of" for each of its variants,
only one field can be non-zero. The non-zero field will be serialized.

Sub-properties of the union can be accessed via methods on the union struct.
These methods return a mutable pointer to the underlying data, if present.

```go
// Only one field can be non-zero, use param.IsOmitted() to check if a field is set
type AnimalUnionParam struct {
	OfCat *Cat `json:",omitzero,inline`
	OfDog *Dog `json:",omitzero,inline`
}

animal := AnimalUnionParam{
	OfCat: &Cat{
		Name: "Whiskers",
		Owner: PersonParam{
			Address: AddressParam{Street: "3333 Coyote Hill Rd", Zip: 0},
		},
	},
}

// Mutating a field
if address := animal.GetOwner().GetAddress(); address != nil {
	address.ZipCode = 94304
}
```

### Response objects

All fields in response structs are ordinary value types (not pointers or wrappers).
Response structs also include a special `JSON` field containing metadata about
each property.

```go
type Animal struct {
	Name   string `json:"name,nullable"`
	Owners int    `json:"owners"`
	Age    int    `json:"age"`
	JSON   struct {
		Name        respjson.Field
		Owner       respjson.Field
		Age         respjson.Field
		ExtraFields map[string]respjson.Field
	} `json:"-"`
}
```

To handle optional data, use the `.Valid()` method on the JSON field.
`.Valid()` returns true if a field is not `null`, not present, or couldn't be marshaled.

If `.Valid()` is false, the corresponding field will simply be its zero value.

```go
raw := `{"owners": 1, "name": null}`

var res Animal
json.Unmarshal([]byte(raw), &res)

// Accessing regular fields

res.Owners // 1
res.Name   // ""
res.Age    // 0

// Optional field checks

res.JSON.Owners.Valid() // true
res.JSON.Name.Valid()   // false
res.JSON.Age.Valid()    // false

// Raw JSON values

res.JSON.Owners.Raw()                  // "1"
res.JSON.Name.Raw() == "null"          // true
res.JSON.Name.Raw() == respjson.Null   // true
res.JSON.Age.Raw() == ""               // true
res.JSON.Age.Raw() == respjson.Omitted // true
```

These `.JSON` structs also include an `ExtraFields` map containing
any properties in the json response that were not specified
in the struct. This can be useful for API features not yet
present in the SDK.

```go
body := res.JSON.ExtraFields["my_unexpected_field"].Raw()
```

### Response Unions

In responses, unions are represented by a flattened struct containing all possible fields from each of the
object variants.
To convert it to a variant use the `.AsFooVariant()` method or the `.AsAny()` method if present.

If a response value union contains primitive values, primitive fields will be alongside
the properties but prefixed with `Of` and feature the tag `json:"...,inline"`.

```go
type AnimalUnion struct {
	// From variants [Dog], [Cat]
	Owner Person `json:"owner"`
	// From variant [Dog]
	DogBreed string `json:"dog_breed"`
	// From variant [Cat]
	CatBreed string `json:"cat_breed"`
	// ...

	JSON struct {
		Owner respjson.Field
		// ...
	} `json:"-"`
}

// If animal variant
if animal.Owner.Address.ZipCode == "" {
	panic("missing zip code")
}

// Switch on the variant
switch variant := animal.AsAny().(type) {
case Dog:
case Cat:
default:
	panic("unexpected type")
}
```

### RequestOptions

This library uses the functional options pattern. Functions defined in the
`option` package return a `RequestOption`, which is a closure that mutates a
`RequestConfig`. These options can be supplied to the client or at individual
requests. For example:

```go
client := limrun.NewClient(
	// Adds a header to every request made by the client
	option.WithHeader("X-Some-Header", "custom_header_info"),
)

client.AndroidInstances.New(context.TODO(), ...,
	// Override the header
	option.WithHeader("X-Some-Header", "some_other_custom_header_info"),
	// Add an undocumented field to the request body, using sjson syntax
	option.WithJSONSet("some.json.path", map[string]string{"my": "object"}),
)
```

The request option `option.WithDebugLog(nil)` may be helpful while debugging.

See the [full list of request options](https://pkg.go.dev/github.com/limrun-inc/go-sdk/option).

### Pagination

This library provides some conveniences for working with paginated list endpoints.

You can use `.ListAutoPaging()` methods to iterate through items across all pages:

```go
iter := client.AndroidInstances.ListAutoPaging(context.TODO(), limrun.AndroidInstanceListParams{})
// Automatically fetches more pages as needed.
for iter.Next() {
	androidInstance := iter.Current()
	fmt.Printf("%+v\n", androidInstance)
}
if err := iter.Err(); err != nil {
	panic(err.Error())
}
```

Or you can use simple `.List()` methods to fetch a single page and receive a standard response object
with additional helper methods like `.GetNextPage()`, e.g.:

```go
page, err := client.AndroidInstances.List(context.TODO(), limrun.AndroidInstanceListParams{})
for page != nil {
	for _, androidInstance := range page.Items {
		fmt.Printf("%+v\n", androidInstance)
	}
	page, err = page.GetNextPage()
}
if err != nil {
	panic(err.Error())
}
```

### Errors

When the API returns a non-success status code, we return an error with type
`*limrun.Error`. This contains the `StatusCode`, `*http.Request`, and
`*http.Response` values of the request, as well as the JSON of the error body
(much like other response objects in the SDK).

To handle errors, we recommend that you use the `errors.As` pattern:

```go
_, err := client.AndroidInstances.New(context.TODO(), limrun.AndroidInstanceNewParams{})
if err != nil {
	var apierr *limrun.Error
	if errors.As(err, &apierr) {
		println(string(apierr.DumpRequest(true)))  // Prints the serialized HTTP request
		println(string(apierr.DumpResponse(true))) // Prints the serialized HTTP response
	}
	panic(err.Error()) // GET "/v1/android_instances": 400 Bad Request { ... }
}
```

When other errors occur, they are returned unwrapped; for example,
if HTTP transport fails, you might receive `*url.Error` wrapping `*net.OpError`.

### Timeouts

Requests do not time out by default; use context to configure a timeout for a request lifecycle.

Note that if a request is [retried](#retries), the context timeout does not start over.
To set a per-retry timeout, use `option.WithRequestTimeout()`.

```go
// This sets the timeout for the request, including all the retries.
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
defer cancel()
client.AndroidInstances.New(
	ctx,
	limrun.AndroidInstanceNewParams{},
	// This sets the per-retry timeout
	option.WithRequestTimeout(20*time.Second),
)
```

### File uploads

Request parameters that correspond to file uploads in multipart requests are typed as
`io.Reader`. The contents of the `io.Reader` will by default be sent as a multipart form
part with the file name of "anonymous_file" and content-type of "application/octet-stream".

The file name and content-type can be customized by implementing `Name() string` or `ContentType()
string` on the run-time type of `io.Reader`. Note that `os.File` implements `Name() string`, so a
file returned by `os.Open` will be sent with the file name on disk.

We also provide a helper `limrun.File(reader io.Reader, filename string, contentType string)`
which can be used to wrap any `io.Reader` with the appropriate file name and content type.

### Retries

Certain errors will be automatically retried 2 times by default, with a short exponential backoff.
We retry by default all connection errors, 408 Request Timeout, 409 Conflict, 429 Rate Limit,
and >=500 Internal errors.

You can use the `WithMaxRetries` option to configure or disable this:

```go
// Configure the default for all requests:
client := limrun.NewClient(
	option.WithMaxRetries(0), // default is 2
)

// Override per-request:
client.AndroidInstances.New(
	context.TODO(),
	limrun.AndroidInstanceNewParams{},
	option.WithMaxRetries(5),
)
```

### Accessing raw response data (e.g. response headers)

You can access the raw HTTP response data by using the `option.WithResponseInto()` request option. This is useful when
you need to examine response headers, status codes, or other details.

```go
// Create a variable to store the HTTP response
var response *http.Response
androidInstance, err := client.AndroidInstances.New(
	context.TODO(),
	limrun.AndroidInstanceNewParams{},
	option.WithResponseInto(&response),
)
if err != nil {
	// handle error
}
fmt.Printf("%+v\n", androidInstance)

fmt.Printf("Status Code: %d\n", response.StatusCode)
fmt.Printf("Headers: %+#v\n", response.Header)
```

### Making custom/undocumented requests

This library is typed for convenient access to the documented API. If you need to access undocumented
endpoints, params, or response properties, the library can still be used.

#### Undocumented endpoints

To make requests to undocumented endpoints, you can use `client.Get`, `client.Post`, and other HTTP verbs.
`RequestOptions` on the client, such as retries, will be respected when making these requests.

```go
var (
    // params can be an io.Reader, a []byte, an encoding/json serializable object,
    // or a "…Params" struct defined in this library.
    params map[string]any

    // result can be an []byte, *http.Response, a encoding/json deserializable object,
    // or a model defined in this library.
    result *http.Response
)
err := client.Post(context.Background(), "/unspecified", params, &result)
if err != nil {
    …
}
```

#### Undocumented request params

To make requests using undocumented parameters, you may use either the `option.WithQuerySet()`
or the `option.WithJSONSet()` methods.

```go
params := FooNewParams{
    ID:   "id_xxxx",
    Data: FooNewParamsData{
        FirstName: limrun.String("John"),
    },
}
client.Foo.New(context.Background(), params, option.WithJSONSet("data.last_name", "Doe"))
```

#### Undocumented response properties

To access undocumented response properties, you may either access the raw JSON of the response as a string
with `result.JSON.RawJSON()`, or get the raw JSON of a particular field on the result with
`result.JSON.Foo.Raw()`.

Any fields that are not present on the response struct will be saved and can be accessed by `result.JSON.ExtraFields()` which returns the extra fields as a `map[string]Field`.

### Middleware

We provide `option.WithMiddleware` which applies the given
middleware to requests.

```go
func Logger(req *http.Request, next option.MiddlewareNext) (res *http.Response, err error) {
	// Before the request
	start := time.Now()
	LogReq(req)

	// Forward the request to the next handler
	res, err = next(req)

	// Handle stuff after the request
	end := time.Now()
	LogRes(res, err, start - end)

    return res, err
}

client := limrun.NewClient(
	option.WithMiddleware(Logger),
)
```

When multiple middlewares are provided as variadic arguments, the middlewares
are applied left to right. If `option.WithMiddleware` is given
multiple times, for example first in the client then the method, the
middleware in the client will run first and the middleware given in the method
will run next.

You may also replace the default `http.Client` with
`option.WithHTTPClient(client)`. Only one http client is
accepted (this overwrites any previous client) and receives requests after any
middleware has been applied.

## Semantic versioning

This package generally follows [SemVer](https://semver.org/spec/v2.0.0.html) conventions, though certain backwards-incompatible changes may be released as minor versions:

1. Changes to library internals which are technically public but not intended or documented for external use. _(Please open a GitHub issue to let us know if you are relying on such internals.)_
2. Changes that we do not expect to impact the vast majority of users in practice.

We take backwards-compatibility seriously and work hard to ensure you can rely on a smooth upgrade experience.

We are keen for your feedback; please open an [issue](https://www.github.com/limrun-inc/go-sdk/issues) with questions, bugs, or suggestions.

## Contributing

See [the contributing documentation](./CONTRIBUTING.md).
