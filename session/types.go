// Package session contains persisted capture metadata shared by iOS, Android and macOS.
package session

import "errors"

type PersistOption struct{ TTLSeconds *int64 }

func (p *PersistOption) Fields() (map[string]any, error) {
	m := map[string]any{}
	if p == nil {
		return m, nil
	}
	m["persist"] = true
	if p.TTLSeconds != nil {
		if *p.TTLSeconds <= 0 {
			return nil, errors.New("ttlSeconds must be a positive integer")
		}
		m["ttlSeconds"] = *p.TTLSeconds
	}
	return m, nil
}

type ArtifactKind string

const (
	Recording  ArtifactKind = "recording"
	AppLog     ArtifactKind = "appLog"
	EventLog   ArtifactKind = "eventLog"
	NetworkLog ArtifactKind = "networkLog"
	// Performance holds an instance's app performance samples, one PerformanceSample per line.
	Performance ArtifactKind = "performance"
	// Battery holds an Android instance's battery estimate, one BatterySample per line, counted
	// from the capture's start. It is saved beside each performance capture on an image with one.
	Battery ArtifactKind = "battery"
)

type Artifact struct {
	ID          string       `json:"id"`
	Kind        ArtifactKind `json:"kind"`
	BundleID    string       `json:"bundleId,omitempty"`
	TunnelID    string       `json:"tunnelId,omitempty"`
	Selectors   []string     `json:"selectors,omitempty"`
	StartedAt   string       `json:"startedAt,omitempty"`
	StoppedAt   string       `json:"stoppedAt,omitempty"`
	ExpiresAt   string       `json:"expiresAt,omitempty"`
	SizeBytes   *int64       `json:"sizeBytes,omitempty"`
	DownloadURL string       `json:"downloadUrl"`
}
type LogLine struct {
	TS   float64 `json:"ts"`
	Line string  `json:"line"`
	// Level is a Chrome console line's level: log, info, warning, error or debug.
	Level string `json:"level,omitempty"`
	// Source is what wrote a Chrome console line: console for a page's console
	// calls, exception for an uncaught error, or the browser's own source, such
	// as network or security.
	Source string `json:"source,omitempty"`
	// URL is the script or page a Chrome console line came from.
	URL string `json:"url,omitempty"`
}
type Event struct {
	TS         float64  `json:"ts"`
	Type       string   `json:"type"`
	X          *float64 `json:"x,omitempty"`
	Y          *float64 `json:"y,omitempty"`
	ToX        *float64 `json:"toX,omitempty"`
	ToY        *float64 `json:"toY,omitempty"`
	DurationMs *float64 `json:"durationMs,omitempty"`
	Count      *int64   `json:"count,omitempty"`
	Summary    string   `json:"summary,omitempty"`
}

// PerformanceThread is one thread's share of an app's CPU in a PerformanceSample.
type PerformanceThread struct {
	// Name is the thread's name, "main" for the main thread, or empty.
	Name string `json:"name"`
	// CPUPercent is the share of one core; 100 is one fully busy core.
	CPUPercent float64 `json:"cpuPercent"`
}

// PerformanceSample is one running app's resource use at one moment. Rates cover the second
// since the previous sample of the same process, so a process's first sample has none.
// On Android only an app's main process is sampled, the footprint is its anonymous and shared
// memory in RAM plus swap, and the peak is the highest sampled footprint. An Android instance
// whose runtime cannot read the disk counters leaves the disk rates out.
type PerformanceSample struct {
	// TS is epoch milliseconds, the same clock as LogLine.
	TS       float64 `json:"ts"`
	BundleID string  `json:"bundleId"`
	// PID changes when the app relaunches.
	PID int64 `json:"pid"`
	// StartedAt is the process start in epoch milliseconds.
	StartedAt float64 `json:"startedAt"`
	// TestRunner is set for XCTest runners.
	TestRunner bool `json:"testRunner,omitempty"`
	// CPUPercent counts one fully busy core as 100.
	CPUPercent              *float64            `json:"cpuPercent,omitempty"`
	FootprintBytes          int64               `json:"footprintBytes"`
	PeakFootprintBytes      int64               `json:"peakFootprintBytes"`
	ThreadCount             int64               `json:"threadCount"`
	DiskReadBytesPerSecond  *float64            `json:"diskReadBytesPerSecond,omitempty"`
	DiskWriteBytesPerSecond *float64            `json:"diskWriteBytesPerSecond,omitempty"`
	TopThreads              []PerformanceThread `json:"topThreads,omitempty"`
	// FramesRendered is the frames the app drew since the last sample that carried this. Only
	// Android samples have the three frame figures, and only while the app is on screen. They
	// count what Android's own renderer draws, which is Views and Compose; Flutter and games draw
	// their own frames, which are not in it. An app that hangs answers late, so its next sample
	// covers the hang.
	FramesRendered *int64 `json:"framesRendered,omitempty"`
	// JankyFrames is how many of those frames missed their deadline.
	JankyFrames *int64 `json:"jankyFrames,omitempty"`
	// SlowestFrameMs is how long the slowest of those frames took. Nil when the app drew none.
	SlowestFrameMs *int64 `json:"slowestFrameMs,omitempty"`
}

// BatterySample is an Android instance's estimated battery use over the second before TS. An
// emulator draws no battery, so nothing is measured: the instance prices the time each part was in
// use with the power figures of a reference phone, the way a phone fills its own battery screen.
// Android's battery accounting prices the screen, camera, audio and video; the instance estimates
// the CPU by running each thread's work as the phone's scheduler would, Wi-Fi from the bytes moved,
// and GPS from its time in use.
type BatterySample struct {
	// TS is epoch milliseconds, the same clock as LogLine.
	TS int64 `json:"ts"`
	// StartedAt is when the estimate started, in epoch milliseconds; the used figures count from
	// it. In a saved battery capture it is the capture's start, so the figures count from zero.
	StartedAt int64 `json:"startedAt"`
	// Device names the reference phone, such as "Pixel 7".
	Device                string  `json:"device"`
	CapacityMilliampHours float64 `json:"capacityMilliampHours"`
	// DrawMilliamps is the average current over the second, the sum of Parts.
	DrawMilliamps     float64 `json:"drawMilliamps"`
	UsedMilliampHours float64 `json:"usedMilliampHours"`
	// UsedPercent is UsedMilliampHours as a share of the capacity.
	UsedPercent float64 `json:"usedPercent"`
	// Parts is each part's draw in milliamps, such as "screen", "cpu", "wifi" and "idle", what the
	// phone draws just by being on. Parts that drew nothing are left out, and "cpu" is absent on a
	// host whose CPU speed has not been measured.
	Parts map[string]float64 `json:"parts"`
	// CPUOverloadPercent is the share of the second's CPU work the reference phone could not have
	// done in that time, so the phone would have fallen behind. Absent when the phone keeps up.
	CPUOverloadPercent *float64 `json:"cpuOverloadPercent,omitempty"`
	// OnCharger reports a charger set through dumpsys battery, so the second used no battery.
	OnCharger bool `json:"onCharger,omitempty"`
	// Apps lists every app that has used battery since StartedAt, the most used first.
	Apps []BatteryApp `json:"apps"`
}

// BatteryApp is one app's share of a BatterySample. An app is one UID, so packages that share a
// UID share one entry. The device's baseline and the system's own work belong to no app, so the
// apps never add up to the device.
type BatteryApp struct {
	UID      int      `json:"uid"`
	Packages []string `json:"packages"`
	// Foreground reports whether the app was on screen at the sample.
	Foreground bool `json:"foreground"`
	// DrawMilliamps is the app's average current over the second, the sum of Parts.
	DrawMilliamps     float64 `json:"drawMilliamps"`
	UsedMilliampHours float64 `json:"usedMilliampHours"`
	UsedPercent       float64 `json:"usedPercent"`
	// BackgroundMilliampHours is the part of UsedMilliampHours used while the app was not on screen.
	BackgroundMilliampHours float64 `json:"backgroundMilliampHours"`
	// Parts uses the BatterySample part names, without "idle".
	Parts map[string]float64 `json:"parts"`
}

type StreamLostError struct{ Cause error }

func (e *StreamLostError) Error() string {
	return "session stream kept failing for 300s without delivering events: " + e.Cause.Error()
}
func (e *StreamLostError) Unwrap() error { return e.Cause }
