package android

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"time"

	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/session"
	"github.com/limrun-inc/go-sdk/tunnel"
)

func (c *Client) PushFile(ctx context.Context, path string, destination ...string) (string, error) {
	u := c.http.URL + "/files"
	if len(destination) > 0 {
		u += "?path=" + url.QueryEscape(destination[0])
	}
	return c.http.Upload(ctx, u, path)
}
func (c *Client) PullFile(ctx context.Context, remotePath, localPath string) error {
	return c.http.Download(ctx, c.http.URL+"/files?path="+url.QueryEscape(remotePath), localPath)
}
func (c *Client) SetCameraVideo(ctx context.Context, path string, loop ...bool) error {
	remote, err := c.PushFile(ctx, path)
	if err != nil {
		return err
	}
	repeat := true
	if len(loop) > 0 {
		repeat = loop[0]
	}
	return c.call(ctx, "cameraControl", map[string]any{"action": "setSource", "source": "video", "arg": remote, "loop": repeat}, nil, 0)
}
func (c *Client) ClearCameraVideo(ctx context.Context) error {
	return c.call(ctx, "cameraControl", map[string]any{"action": "reset"}, nil, 0)
}

// AppInstallationOptions configures InstallApp and InstallAppByName.
type AppInstallationOptions struct {
	// MD5 of the APK at the URL. The instance skips the download when it already installed an APK
	// with this checksum and the package is still there. Named assets use their stored checksum.
	MD5 string
	// LaunchMode launches the app after installing it. Leave empty to not launch it.
	LaunchMode LaunchAppMode
	// Timeout defaults to 120 seconds.
	Timeout time.Duration
}

// AppInstallationResult describes an installed app.
type AppInstallationResult struct {
	PackageName string
}

// InstallApp downloads an APK from a URL, installs it and returns its package name.
func (c *Client) InstallApp(ctx context.Context, url string, opts *AppInstallationOptions) (*AppInstallationResult, error) {
	if url == "" {
		return nil, errors.New("url must not be empty")
	}
	params := map[string]any{"urls": []string{url}}
	if opts != nil && opts.MD5 != "" {
		params["md5List"] = []string{opts.MD5}
	}
	return c.installApp(ctx, params, opts)
}

// InstallAppByName installs an APK using the instance's delegated asset read permission.
// It sends the exact asset name to the instance without calling Asset Storage.
func (c *Client) InstallAppByName(ctx context.Context, assetName string, opts *AppInstallationOptions) (*AppInstallationResult, error) {
	if assetName == "" {
		return nil, errors.New("assetName must not be empty")
	}
	if opts != nil && opts.MD5 != "" {
		return nil, errors.New("MD5 applies to URLs only; a named asset uses its stored checksum")
	}
	return c.installApp(ctx, map[string]any{"assetName": assetName}, opts)
}

func (c *Client) installApp(ctx context.Context, params map[string]any, opts *AppInstallationOptions) (*AppInstallationResult, error) {
	timeout := 120 * time.Second
	if opts != nil {
		if opts.LaunchMode != "" {
			params["launchMode"] = opts.LaunchMode
		}
		if opts.Timeout > 0 {
			timeout = opts.Timeout
		}
	}
	var r struct {
		Result      string `json:"result"`
		Message     string `json:"message"`
		PackageName string `json:"packageName"`
	}
	if err := c.call(ctx, "appInstallation", params, &r, timeout); err != nil {
		return nil, err
	}
	if r.Result != "success" {
		if r.Message == "" {
			return nil, errors.New("app installation failed")
		}
		return nil, errors.New(r.Message)
	}
	if r.PackageName == "" {
		return nil, errors.New("the instance installed the app but did not report its package name")
	}
	return &AppInstallationResult{PackageName: r.PackageName}, nil
}
func (c *Client) StartADBTunnel() (*tunnel.ADB, error) {
	if c.adbURL == "" {
		return nil, errors.New("adbUrl is required to start an ADB tunnel")
	}
	t, err := tunnel.NewADB(c.adbURL, c.http.Token, tunnel.WithADBPath(c.adbPath), tunnel.WithADBConnectionOptions(tunnel.TCPOptions{TokenSource: c.http.TokenSource, WebSocketDialer: c.connectionOptions.Dialer, MaxReconnectAttempts: &c.connectionOptions.MaxReconnectAttempts, ReconnectDelay: c.connectionOptions.ReconnectDelay, MaxReconnectDelay: c.connectionOptions.MaxReconnectDelay}))
	if err != nil {
		return nil, err
	}
	if err = t.Start(); err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

type TrustedCACertificate = direct.TrustedCACertificate

func (c *Client) AddCACertificate(ctx context.Context, pem string) (*TrustedCACertificate, error) {
	if c.adbURL == "" {
		return nil, errors.New("adbUrl is required to add a CA certificate")
	}
	u, err := url.Parse(c.adbURL)
	if err != nil {
		return nil, err
	}
	if u.Scheme == "ws" {
		u.Scheme = "http"
	}
	if u.Scheme == "wss" {
		u.Scheme = "https"
	}
	u.RawQuery = ""
	u.Fragment = ""
	h := c.http
	h.URL = u.String()
	return h.AddCACertificate(ctx, pem)
}
func recordingFields(opts *RecordingOptions) (map[string]any, error) {
	if opts == nil {
		return map[string]any{}, nil
	}
	m, err := opts.Persist.Fields()
	if err != nil {
		return nil, err
	}
	if opts.Quality != 0 {
		if opts.Quality < 5 || opts.Quality > 10 {
			return nil, errors.New("quality must be one of: 5, 6, 7, 8, 9, 10")
		}
		m["quality"] = opts.Quality
	}
	if opts.Audio != nil {
		m["audio"] = *opts.Audio
	}
	return m, nil
}

var recordingIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func validateRecordingID(id string) error {
	if !recordingIDPattern.MatchString(id) {
		return errors.New("recordingId must be 1–64 lowercase letters, digits, underscores or hyphens, start with a letter or digit")
	}
	return nil
}
func (c *Client) StartRecording(ctx context.Context, opts *RecordingOptions) error {
	params, err := recordingFields(opts)
	if err != nil {
		return err
	}
	return c.call(ctx, "startRecording", params, nil, 0)
}
func (c *Client) StartRecordingSession(ctx context.Context, opts *RecordingOptions) (string, error) {
	params, err := recordingFields(opts)
	if err != nil {
		return "", err
	}
	if opts != nil && opts.RecordingID != "" {
		if err = validateRecordingID(opts.RecordingID); err != nil {
			return "", err
		}
		params["recordingId"] = opts.RecordingID
	}
	var r struct {
		RecordingID string `json:"recordingId"`
	}
	if err = c.call(ctx, "startRecordingSession", params, &r, 0); err != nil {
		return "", err
	}
	return r.RecordingID, validateRecordingID(r.RecordingID)
}
func (c *Client) StopRecording(ctx context.Context, saveTo *RecordingDestination) (string, error) {
	return c.stopRecording(ctx, "stopRecording", "", saveTo)
}
func (c *Client) StopRecordingSession(ctx context.Context, id string, saveTo *RecordingDestination) (string, error) {
	return c.stopRecording(ctx, "stopRecordingSession", id, saveTo)
}
func (c *Client) stopRecording(ctx context.Context, kind, id string, saveTo *RecordingDestination) (string, error) {
	params := map[string]any{}
	if id != "" {
		if err := validateRecordingID(id); err != nil {
			return "", err
		}
		params["recordingId"] = id
	}
	if saveTo != nil && saveTo.PresignedURL != "" {
		params["upload"] = map[string]any{"presignedUrl": saveTo.PresignedURL}
	}
	var r struct {
		RecordingID string `json:"recordingId"`
	}
	timeout := 30 * time.Second
	if kind == "stopRecordingSession" {
		timeout = 180 * time.Second
	}
	if err := c.call(ctx, kind, params, &r, timeout); err != nil {
		return "", err
	}
	filename := "video_recording.mp4"
	if kind == "stopRecordingSession" {
		stopped := r.RecordingID
		if stopped == "" {
			stopped = id
		}
		if !(id == "" && stopped == "legacy:recording") {
			if err := validateRecordingID(stopped); err != nil {
				return "", err
			}
			filename = "recording_" + stopped + ".mp4"
		}
	}
	u := c.http.URL + "/files?path=" + url.QueryEscape("/data/local/tmp/recordings/"+filename)
	if saveTo != nil && saveTo.LocalPath != "" {
		if err := c.http.Download(ctx, u, saveTo.LocalPath); err != nil {
			return "", err
		}
	}
	return u, nil
}
func (c *Client) StartAppLogCapture(ctx context.Context, bundleID string, persist *PersistOption) error {
	if bundleID == "" {
		return errors.New("bundleId must be a non-empty string")
	}
	params, err := persist.Fields()
	if err != nil {
		return err
	}
	params["bundleId"] = bundleID
	return c.call(ctx, "startAppLogCapture", params, nil, 0)
}
func (c *Client) StopAppLogCapture(ctx context.Context) error {
	return c.call(ctx, "stopAppLogCapture", nil, nil, 0)
}
func (c *Client) StartEventCapture(ctx context.Context, persist *PersistOption) error {
	params, err := persist.Fields()
	if err != nil {
		return err
	}
	return c.call(ctx, "startEventCapture", params, nil, 0)
}
func (c *Client) StopEventCapture(ctx context.Context) error {
	return c.call(ctx, "stopEventCapture", nil, nil, 0)
}

// StartPerformanceCapture saves the running apps' samples until StopPerformanceCapture or the
// instance terminates. A performance capture always persists: it is uploaded to Limrun's bucket and
// kept for ttlSeconds (server default 72h); list it with ListPerformanceCaptures. One runs at a time.
// On an image with a battery estimate it also saves the BatterySamples, counted from the capture's
// start, as a separate file; list it with ListBatteryCaptures.
func (c *Client) StartPerformanceCapture(ctx context.Context, ttlSeconds *int64) error {
	params := map[string]any{}
	if ttlSeconds != nil {
		if *ttlSeconds <= 0 {
			return errors.New("ttlSeconds must be a positive integer")
		}
		params["ttlSeconds"] = *ttlSeconds
	}
	return c.call(ctx, "startPerformanceCapture", params, nil, 0)
}

// StopPerformanceCapture stops the active performance capture, and its battery capture, and uploads
// them. It answers once the upload is done, which grows with the capture's length.
func (c *Client) StopPerformanceCapture(ctx context.Context) error {
	return c.call(ctx, "stopPerformanceCapture", nil, nil, performanceCaptureStopTimeout)
}

// performanceCaptureStopTimeout covers uploading a long capture, as on macOS.
const performanceCaptureStopTimeout = 300 * time.Second

func (c *Client) StreamAppLogCapture(ctx context.Context) *session.Stream[session.LogLine] {
	return session.StartStream[session.LogLine](ctx, c.http.HTTPClient, c.http.URL+"/session/applogs/events", c.http.Token)
}
func (c *Client) StreamEventCapture(ctx context.Context) *session.Stream[session.Event] {
	return session.StartStream[session.Event](ctx, c.http.HTTPClient, c.http.URL+"/session/events/events", c.http.Token)
}

// StreamPerformance tails the running apps' samples, about once a second; no
// capture is needed. On connect the instance replays its recent samples, so a
// late subscriber still sees history. A runtime from before app performance
// answers 404.
func (c *Client) StreamPerformance(ctx context.Context) *session.Stream[session.PerformanceSample] {
	return session.StartStream[session.PerformanceSample](ctx, c.http.HTTPClient, c.http.URL+"/session/performance/events", c.http.Token)
}

// StreamBatteryEstimate tails the instance's estimated battery use, one sample a second from the
// instance's start; no capture is needed. On connect the instance replays its recent samples, so a
// late subscriber still sees history. An image without a battery estimate answers 404 with the
// reason.
func (c *Client) StreamBatteryEstimate(ctx context.Context) *session.Stream[session.BatterySample] {
	return session.StartStream[session.BatterySample](ctx, c.http.HTTPClient, c.http.URL+"/session/battery/events", c.http.Token)
}

// StartSpeakerRecording captures device speaker output even without a live viewer.
func (c *Client) StartSpeakerRecording(ctx context.Context, opts *SpeakerRecordingOptions) (string, error) {
	params := map[string]any{}
	if opts != nil && opts.RecordingID != "" {
		if err := validateRecordingID(opts.RecordingID); err != nil {
			return "", err
		}
		params["recordingId"] = opts.RecordingID
	}
	var result struct {
		RecordingID string `json:"recordingId"`
	}
	if err := c.call(ctx, "startSpeakerRecording", params, &result, 0); err != nil {
		return "", err
	}
	return result.RecordingID, validateRecordingID(result.RecordingID)
}

// StopSpeakerRecording stops the given recording, or the latest one when id is empty.
// It returns an authenticated WAV URL and optionally downloads it to LocalPath.
func (c *Client) StopSpeakerRecording(ctx context.Context, id string, saveTo *SpeakerRecordingDestination) (string, error) {
	params := map[string]any{}
	if id != "" {
		if err := validateRecordingID(id); err != nil {
			return "", err
		}
		params["recordingId"] = id
	}
	var result struct {
		RecordingID string `json:"recordingId"`
	}
	if err := c.call(ctx, "stopSpeakerRecording", params, &result, 0); err != nil {
		return "", err
	}
	stopped := result.RecordingID
	if stopped == "" {
		stopped = id
	}
	if err := validateRecordingID(stopped); err != nil {
		return "", err
	}
	downloadURL := c.http.URL + "/files?path=" + url.QueryEscape("/data/local/tmp/recordings/speaker_"+stopped+".wav")
	if saveTo != nil && saveTo.LocalPath != "" {
		if err := c.http.Download(ctx, downloadURL, saveTo.LocalPath); err != nil {
			return "", err
		}
	}
	return downloadURL, nil
}
