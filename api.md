# Go SDK API guide

The library implements the protocols and helpers in TypeScript SDK 0.69.1,
commit `319078ef75a7f8a4e1abf36b73570ff11064453d`. Go methods take a context for
cancellation and return errors. Streams use channels and explicit stop methods.
The TypeScript repository's CLI and React packages are separate products.

## REST services

Create a client with `limrun.NewClient()`. It reads `LIM_API_KEY` and
`LIMRUN_BASE_URL`; request options can override either value.

| Service | Methods |
| --- | --- |
| `AndroidInstances` | `New`, `Get`, `List`, `ListAutoPaging`, `Update`, `Delete`, `CreateClient`, `ListSessionArtifacts` |
| `IosInstances` | `New`, `Get`, `List`, `ListAutoPaging`, `Update`, `Delete`, `CreateClient`, `ListSessionArtifacts`, `FollowSnapshot` |
| `XcodeInstances` | `New`, `Get`, `List`, `ListAutoPaging`, `Update`, `Delete`, `CreateClient`, `CreateClientWithCredentials`, `ListBuildLogs`, `ListBazelBuildLogs`, `GetSnapshot`, `BindSnapshotKey`, `FollowSnapshot` |
| `GradleInstances` | `New`, `Get`, `List`, `ListAutoPaging`, `Update`, `Delete`, `CreateClient`, `ListBuildLogs`, `GetSnapshot`, `BindSnapshotKey`, `FollowSnapshot` |
| `MacosInstances` | `New`, `Get`, `List`, `ListAutoPaging`, `Update`, `Delete`, `CreateClient`, `CreateClientWithCredentials`, `GetSnapshot`, `FollowSnapshot` |
| `Proxies` | `New(ctx, organizationID, params)`, `List(ctx, organizationID)`, `Update(ctx, organizationID, id, params)`, `Delete(ctx, organizationID, id)` |
| `WindowsInstances` | `New`, `Get`, `List`, `ListAutoPaging`, `Update`, `Delete`, `CreateClient`, `CreateClientWithCredentials`, `GetSnapshot`, `FollowSnapshot` |
| `ChromeInstances` | `New`, `Get`, `List`, `ListAutoPaging`, `Update`, `Delete`, `CreateClient`, `CreateClientWithCredentials`, `ListRecordings`, `GetSnapshot`, `FollowSnapshot` |
| `Assets` | `List`, `Get`, `GetOrNew`, `GetOrUpload`, `Update`, `CreateUploadURL`, `Delete` |
| `AccessTokens` | `New`, `Revoke` |
| `XcodeSnapshots`, `IosSnapshots`, `GradleSnapshots` | `List`, `Get`, `Delete`, scoped by organization |
| `Analytics` | `Get`, `GetInstances` |
| `SupportTickets` | `Create(ctx, organizationID, params)`, `SetCC(ctx, organizationID, ticketID, ccEmails)` |

Instance updates accept an `IfMatch` ETag and support labels and delegated roles.
Empty maps and permission lists remain explicit updates. Instance list cursors
use `metadata.id`.

Xcode snapshot operations retain the legacy `GetCache`, `BindCacheKey`, and
`FollowCache` names. Standalone `FollowXcodeSnapshot` and `FollowXcodeCache`
helpers report progress, deduplicate events, and return typed timeout or
instance-gone errors.

Gradle instances take `Spec.Snapshot` at creation, with a key and restore keys
like Xcode's. `FollowSnapshot` and the standalone `FollowGradleSnapshot` follow
the restore after creation or the save at deletion the same way. To keep the
keys off the instance's spec, or to encrypt the snapshot, tell the running
instance instead: the Gradle client's `RestoreSnapshot` sends the keys and an
optional `EncryptionKey`, then reports the restore to `OnUpdate`, with
`DoneBytes` as the download moves. Limrun stores no copy of the encryption key.

iOS instances take `Spec.Snapshot` at creation the same way, and report the
restore in `Status.Snapshot`. To encrypt the snapshot, create the instance
without it and tell the running simulator instead: the iOS client's
`RestoreSnapshot` sends the key and an `EncryptionKey`, then reports each
restore state to `OnUpdate`. The role grants read, create, upload and update on
the asset name `shared/<key>`. Another key answers HTTP 409, and an image that
predates the request answers `ios.ErrSnapshotRequestUnavailable`.

A macOS disk snapshot keeps the files the guest changed between instances and
restores only onto the macOS build that saved it. It is an asset of kind
`MacOSSnapshot`: list snapshots with `Assets.List` and
`AssetListParamsKindFilterMacOSSnapshot`, and read the build from
`Metadata.CompatKey`. The instance's role grants snapshots like any asset: read
on the names it restores from, wildcarded for prefixes such as
`asset:name/my-mac*:read`, and create, upload and update on the name it saves
under. Once the instance is ready, the guest client's `RestoreSnapshot` restores
the first match of its restore keys, streams progress to `OnProgress`, and sets
the key the instance saves under when it terminates. An `EncryptionKey`
encrypts the save and decrypts the restore; Limrun stores no copy, so a lost key
makes the snapshot unreadable.

`FollowSnapshot` on the iOS, macOS, Windows and Chrome services reports the save
an instance runs when it is deleted. Start it first and call `Delete` once
`OnOpen` is called, to see every step. A save that succeeded ends as `saved` on
iOS and as `published` on the others. A result with `Gone` set, or a
`SnapshotSaveGoneError`, means the outcome is unknown.

A deleted instance is `terminating` while it shuts down, which includes the
save, and `Get` returns the outcome once it is `terminated`. Wait for
`terminated` or for `FollowSnapshot` before you create an instance from the same
key.

A Windows disk snapshot works the same way, as an asset of kind
`WindowsSnapshot` (`AssetListParamsKindFilterWindowsSnapshot`) that restores only
onto an image of the same Windows build and lineage, named by
`Metadata.CompatKey`. The Windows client's `RestoreSnapshot` answers
`windows.ErrSnapshotsUnavailable` on an image that keeps no snapshots, or an
instance that is gone.

A Chrome instance is one Chrome browser on Linux. Its client drives the
browser's screen and opens URLs; for everything else, connect a DevTools
protocol client to the WebSocket at `<Status.APIURL>/cdp` with `Status.Token`
as a Bearer `Authorization` header.

## Instance clients

Pass a ready instance to its service's `CreateClient` method. For an API URL and
token, construct a client directly with `ios.NewClient`, `android.NewClient`,
`build.NewXcodeClient`, `build.NewGradleClient`, `macos.NewClient`,
`windows.NewClient`, or `chrome.NewClient`.

| Package | Operations |
| --- | --- |
| `websocket/ios` | Screenshots, accessibility actions and batches, keyboard and touch input, Duo displays and folding, app installation and launch, `WatchApp`, persistent `MonitorApp`, crash and hang callbacks, app logs and syslog, simctl processes, files and keychain, camera and microphone input, recordings, StoreKit, session captures, simulator snapshot restores (`RestoreSnapshot`), tunnels, xcrun shim, and Maestro preparation |
| `websocket/android` | Screenshots, UIAutomator selectors and actions, app installation and launch, `WatchApp`, persistent `MonitorApp`, crash, ANR and hang callbacks, memory reports and heap dumps (`MemoryReport`, `HeapDump`), ADB shell and tunnels, logcat, files, app sync, camera and microphone input, Wi-Fi bandwidth, recordings, session captures, and destination tunnels |
| `build` | Xcode and Gradle execution, shell commands, process output and cancellation, resumable build logs, XCTest and store-upload events, file sync and download, simulator attachment, Xcode selection, and Bazel remote execution |
| `macos` | Shell commands as the guest user (`Run`), folder sync into the guest (`Sync`), file transfer and management (`PushFile`, `Pull`, `ListFiles`, `DeleteFile`), SSH access (`EnableSSH`), TCP port forwarding into the guest (`StartPortForward`), disk snapshot restores (`RestoreSnapshot`), screenshots, and mouse and keyboard input (`Tap`, `TypeText`, `PressKey`, `Scroll`, `Drag`) |
| `windows` | Screenshots, mouse and keyboard input (`Tap`, `TypeText`, `PressKey`, `Scroll`, `Drag`), apps (`ListApps`, `LaunchApp`, `TerminateApp`, and `InstallApp` from an `.msi` or `.exe` URL), PowerShell and cmd commands (`Exec`), and trusted CA certificates (`AddCACertificate`) |
| `chrome` | Opening a URL in the browser's first tab (`OpenURL`), screenshots, mouse and keyboard input (`Tap`, `TypeText`, `PressKey`, `Scroll`, `Drag`), screen recordings (`StartRecording`, `StopRecording`), blocked domains (`SetBlockedDomains`, `GetBlockedDomains`), and destination tunnels to this machine (`StartTunnel`) |

Close iOS and Android clients with `Close`. Control connections reconnect with
bounded backoff. Requests in flight fail when their connection drops; callers
decide whether to retry the operation. Connection-state callbacks expose this
transition.

`MonitorApp` remains registered across app launches on the same connection.
It does not replay its registration after a connection loss. A new server session
needs a new registration, as in TypeScript.

The [iOS monitoring example](examples/ios-monitor/main.go) demonstrates structured
exit details and syslog streaming. Existing examples cover
[basic iOS control](examples/websocket/main.go),
[asset uploads](examples/assets/main.go), and [ADB tunnels](examples/tunnel/main.go).

## Shared helpers

| Package | Operations |
| --- | --- |
| `session` | Artifact, log, and event models; persistence TTLs; resumable SSE streams with `Entries`, `Err`, `Stop`, and `Done` |
| `syncfolder` | Folder manifests, nested gitignore rules, additional files, symlinks, gzip and zstd, VCDIFF deltas, basis caches, missing-basis recovery, file watching, app archives, Android basis downloads, and Git project identity for folder names shared across worktrees |
| `tunnel` | TCP forwarding, reverse forwarding, destination selectors and protocol codecs, private connectors, HTTP proxies, TLS inspection events, and HAR assembly |
| `build` | Build-setting validation, RBE retries and readiness, Bazel workspace discovery, target inference, and workspace configuration files |

HTTP and WebSocket transports honor proxy environment variables. A custom HTTP
client can be supplied through REST request options or instance-client options.
Use `errors.As` with `*limrun.DirectInstanceHTTPError` to inspect direct-instance
HTTP failures. A 404 also supports the existing `*limrun.Error` type.

For complete Go signatures and types, run:

```sh
go doc github.com/limrun-inc/go-sdk
go doc github.com/limrun-inc/go-sdk/websocket/ios.Client
go doc github.com/limrun-inc/go-sdk/websocket/android.Client
go doc github.com/limrun-inc/go-sdk/build.XcodeClient
go doc github.com/limrun-inc/go-sdk/build.GradleClient
go doc github.com/limrun-inc/go-sdk/macos.Client
go doc github.com/limrun-inc/go-sdk/windows.Client
go doc github.com/limrun-inc/go-sdk/chrome.Client
go doc github.com/limrun-inc/go-sdk/tunnel
```

## Local validation

`./scripts/test` starts Prism with the checked-in SDK OpenAPI fixture and runs
the Go tests. `./scripts/test -race` also enables Go's race detector. The suite
uses local HTTP and WebSocket servers; it does not create Limrun instances.
Tests for the xcrun executable run when Node.js is installed, and the delta test
that decodes a patch with the daemons' codec runs when `xdelta3` is installed.
Encoding itself needs neither: the SDK embeds the xdelta3 WebAssembly module the
TypeScript SDK ships and runs it through wazero.
