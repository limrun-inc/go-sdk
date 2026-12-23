// Package android controls Limrun Android instances over their HTTP and WebSocket APIs.
package android

import (
	"time"

	"github.com/limrun-inc/go-sdk/session"
	"github.com/limrun-inc/go-sdk/websocket/ios"
)

type Selector struct {
	ResourceID     string  `json:"resourceId,omitempty"`
	Text           *string `json:"text,omitempty"`
	ContentDesc    *string `json:"contentDesc,omitempty"`
	ClassName      string  `json:"className,omitempty"`
	PackageName    string  `json:"packageName,omitempty"`
	Index          *int    `json:"index,omitempty"`
	Clickable      *bool   `json:"clickable,omitempty"`
	Enabled        *bool   `json:"enabled,omitempty"`
	Focused        *bool   `json:"focused,omitempty"`
	BoundsContains *Point  `json:"boundsContains,omitempty"`
}
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type ElementTarget struct {
	Selector *Selector `json:"selector,omitempty"`
	X        *float64  `json:"x,omitempty"`
	Y        *float64  `json:"y,omitempty"`
}

func At(x, y float64) ElementTarget { return ElementTarget{X: &x, Y: &y} }

type Bounds struct {
	Left    float64 `json:"left"`
	Top     float64 `json:"top"`
	Right   float64 `json:"right"`
	Bottom  float64 `json:"bottom"`
	CenterX float64 `json:"centerX"`
	CenterY float64 `json:"centerY"`
}
type ElementNode struct {
	Index        string  `json:"index,omitempty"`
	Text         string  `json:"text,omitempty"`
	ResourceID   string  `json:"resourceId,omitempty"`
	ClassName    string  `json:"className,omitempty"`
	PackageName  string  `json:"packageName,omitempty"`
	ContentDesc  string  `json:"contentDesc,omitempty"`
	Clickable    *bool   `json:"clickable,omitempty"`
	Enabled      *bool   `json:"enabled,omitempty"`
	Focusable    *bool   `json:"focusable,omitempty"`
	Focused      *bool   `json:"focused,omitempty"`
	Scrollable   *bool   `json:"scrollable,omitempty"`
	Selected     *bool   `json:"selected,omitempty"`
	Bounds       string  `json:"bounds,omitempty"`
	ParsedBounds *Bounds `json:"parsedBounds,omitempty"`
}
type ScreenshotData struct {
	DataURI string `json:"dataUri"`
}
type ElementTreeData struct {
	XML   string        `json:"xml"`
	Nodes []ElementNode `json:"nodes"`
}
type ElementTreeOptions struct{ WaitForIdleTimeout time.Duration }
type FindElementResult struct {
	Elements []ElementNode `json:"elements"`
	Count    int           `json:"count"`
}
type TapResult = Point
type SetTextResult struct {
	TextLength int `json:"textLength"`
}
type PressKeyResult struct {
	Key string `json:"key"`
}
type ScrollDirection string

const (
	ScrollUp    ScrollDirection = "up"
	ScrollDown  ScrollDirection = "down"
	ScrollLeft  ScrollDirection = "left"
	ScrollRight ScrollDirection = "right"
)

type ScrollResult struct {
	Direction ScrollDirection `json:"direction"`
	StartX    float64         `json:"startX"`
	StartY    float64         `json:"startY"`
	EndX      float64         `json:"endX"`
	EndY      float64         `json:"endY"`
}
type OpenURLResult struct {
	URL string `json:"url"`
}
type LaunchAppMode string

const (
	ForegroundIfRunning LaunchAppMode = "ForegroundIfRunning"
	RelaunchIfRunning   LaunchAppMode = "RelaunchIfRunning"
)

type AppExitReason string

const (
	ExitCrash      AppExitReason = "crash"
	ExitANR        AppExitReason = "anr"
	ExitNormal     AppExitReason = "exit"
	ExitTerminated AppExitReason = "terminated"
)

type AppCrashInfo = ios.AppCrashInfo
type AppANRInfo struct {
	ProcessName  string `json:"processName"`
	PID          int    `json:"pid"`
	ProcessStats string `json:"processStats"`
}
type AppExitInfo struct {
	PackageName string        `json:"packageName"`
	Reason      AppExitReason `json:"reason"`
	Crash       *AppCrashInfo `json:"crash,omitempty"`
	ANR         *AppANRInfo   `json:"anr,omitempty"`
}
type LaunchAppExitCallback func([]string, AppExitInfo)

// AppHangInfo is a sample of an app's main-thread hang, or the hang's end. The main thread is hung
// once it has not answered for 1 second. The instance samples a hang 1, 3, 6 and 10 seconds in,
// then reports once more when the main thread answers or the app exits.
type AppHangInfo struct {
	PackageName string `json:"packageName"`
	PID         int    `json:"pid"`
	// HangID numbers the process's hangs from 1. A hang's samples and its end share it.
	HangID int `json:"hangId"`
	// Ended is false for a sample while the main thread is still hung.
	Ended bool `json:"ended"`
	// DurationMs is the hang's age at this sample, or its whole length at the end.
	DurationMs float64 `json:"durationMs"`
	// MainThreadState is running, waiting, uninterruptible or stopped. It and the fields below come
	// with samples only, each nil when the instance could not read it.
	MainThreadState *string `json:"mainThreadState,omitempty"`
	// MainThreadCPUMs is the CPU time the main thread used during the hang. Close to DurationMs
	// means the app kept its main thread busy; near zero means it waited.
	MainThreadCPUMs    *float64 `json:"mainThreadCpuMs,omitempty"`
	MainThreadKernelMs *float64 `json:"mainThreadKernelMs,omitempty"`
	AppCPUMs           *float64 `json:"appCpuMs,omitempty"`
	PageIns            *float64 `json:"pageIns,omitempty"`
	FootprintBytes     *float64 `json:"footprintBytes,omitempty"`
	// StackTrace is the main thread's stack, followed by the stack of the thread that holds the
	// lock it waits for, if any. Only instances whose Android image can read app stacks send it.
	StackTrace *string `json:"stackTrace,omitempty"`
}
type AppHangCallback func(AppHangInfo)

// AppMonitorCallbacks is what MonitorApp reports. Set either callback or both.
type AppMonitorCallbacks struct {
	// OnExit is called at every exit of the app.
	OnExit LaunchAppExitCallback
	// OnHang is called for each sample of a main-thread hang and once at its end.
	OnHang AppHangCallback
}
type LaunchAppOptions struct {
	Mode   LaunchAppMode
	OnExit LaunchAppExitCallback
	// OnHang is called for the launched app's main-thread hangs until the app exits. Instances
	// that predate hang reports launch the app without them.
	OnHang AppHangCallback
}
type LaunchAppResult struct {
	PackageName string `json:"packageName"`
}
type InstalledApp = ios.InstalledApp
type PlayOnMicrophoneResult struct {
	Duration   float64 `json:"duration"`
	Once       bool    `json:"once"`
	Generation int64   `json:"generation"`
}
type WifiBandwidthOptions struct {
	DownKbps *int64 `json:"downKbps,omitempty"`
	UpKbps   *int64 `json:"upKbps,omitempty"`
}
type ADBShellOptions struct {
	Timeout time.Duration
	// TimeoutMS overrides Timeout and can explicitly request zero.
	TimeoutMS *int64
	// Encoding accepts utf8, utf16le, latin1, ascii, hex, base64 and base64url.
	Encoding string
}
type ADBShellResult struct {
	Stdout    string
	Stderr    string
	ExitCode  int
	Truncated bool
}
type PersistOption = session.PersistOption
type RecordingOptions struct {
	// Audio includes device speaker output by default. Set to false for silent video.
	Audio       *bool
	Quality     int
	Persist     *PersistOption
	RecordingID string
}
type RecordingDestination struct {
	PresignedURL string
	LocalPath    string
}

// SpeakerRecordingOptions starts an independent 48 kHz mono WAV capture.
type SpeakerRecordingOptions struct {
	RecordingID string
}
type SpeakerRecordingDestination struct {
	LocalPath string
}
