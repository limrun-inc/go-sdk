package android

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/internal/proxy"
	"github.com/limrun-inc/go-sdk/internal/pull"
)

// ErrAppProfilingUnavailable reports that the instance answered 404 to a memory
// report or heap dump: its runtime predates them, or the instance no longer
// exists.
var ErrAppProfilingUnavailable = errors.New("this instance cannot profile apps this way: its runtime predates it, or the instance no longer exists")

// MemoryReportOptions selects the app MemoryReport inspects.
type MemoryReportOptions struct {
	// BundleID is the app's package name. It defaults to the app on screen.
	BundleID string
}

// HeapDumpOptions selects the app HeapDump dumps.
type HeapDumpOptions struct {
	// BundleID is the app's package name. It defaults to the app on screen.
	BundleID string
}

// HeapUsage is the size of one of an app's heaps, and how much of it is allocated.
type HeapUsage struct {
	SizeBytes      int64 `json:"sizeBytes"`
	AllocatedBytes int64 `json:"allocatedBytes"`
}

// AppObjects counts the UI objects a process holds, whether or not anything still shows them.
type AppObjects struct {
	Activities int `json:"activities"`
	Views      int `json:"views"`
	ViewRoots  int `json:"viewRoots"`
	Contexts   int `json:"contexts"`
	WebViews   int `json:"webViews"`
}

// MemoryReport is the memory of a running app at one moment.
type MemoryReport struct {
	// BundleID is the app's package name.
	BundleID string `json:"bundleId"`
	// PID is the process that was inspected: the app's main one.
	PID int `json:"pid"`
	// FootprintBytes is the app's memory footprint when the report started, as
	// session.PerformanceSample counts it.
	FootprintBytes int64 `json:"footprintBytes"`
	// PeakFootprintBytes is the highest footprint the instance sampled of this process.
	PeakFootprintBytes int64 `json:"peakFootprintBytes"`
	// JavaHeap is nil, like NativeHeap and Objects, when Android's report could not be read.
	JavaHeap   *HeapUsage  `json:"javaHeap"`
	NativeHeap *HeapUsage  `json:"nativeHeap"`
	Objects    *AppObjects `json:"objects"`
	// OpenActivities is the app's activities that Android has open. It is nil when a hung app kept
	// Android from counting them.
	OpenActivities *int `json:"openActivities"`
	// Report is the process's part of dumpsys meminfo, as Android printed it.
	Report string `json:"report"`
}

// MemoryReport reports the memory of a running app: its footprint, its Java and
// native heaps, how many activities and views it holds, and Android's own
// report. The app keeps running. Only apps the caller installed can be
// inspected.
//
// More Objects.Activities than OpenActivities, still so after a garbage
// collection, means the app leaks activities; HeapDump shows what holds them.
//
// It returns ErrAppProfilingUnavailable when the instance's runtime predates
// this, and the instance's refusal otherwise: the app is not running, or
// another report or heap dump is in progress.
func (c *Client) MemoryReport(ctx context.Context, opts *MemoryReportOptions) (*MemoryReport, error) {
	bundleID := ""
	if opts != nil {
		bundleID = opts.BundleID
	}
	var report MemoryReport
	err := c.profileApp(ctx, "memoryReport", "memory", bundleID, 40, func(res *http.Response) error {
		defer res.Body.Close()
		return json.NewDecoder(res.Body).Decode(&report)
	})
	if err != nil {
		return nil, err
	}
	return &report, nil
}

// HeapDump saves the Java heap of a running app to localPath as an hprof file,
// which Android Studio's profiler and LeakCanary's shark-cli open. Android
// collects garbage first, so what the file holds is what something still refers
// to. The app stops for about a second, longer with a large heap. Android allows
// this for debuggable apps only.
//
// The file holds everything the app had in memory, such as tokens and user data,
// so only the current user may read it.
//
// It returns ErrAppProfilingUnavailable when the instance's runtime predates
// this, and the instance's refusal otherwise: the app is not running or not
// debuggable, or another report or heap dump is in progress.
func (c *Client) HeapDump(ctx context.Context, localPath string, opts *HeapDumpOptions) error {
	bundleID := ""
	if opts != nil {
		bundleID = opts.BundleID
	}
	// Two minutes for Android to write the file, and as long again to download it.
	return c.profileApp(ctx, "heapDump", "heap", bundleID, 240, func(res *http.Response) error {
		defer res.Body.Close()
		return pull.WriteFile(res.Body, localPath, 0o600)
	})
}

// ReportMemory is Client.MemoryReport with only the instance's API URL and
// token: it makes the same HTTP call without dialing the WebSocket NewClient
// opens. It takes the same Options as NewClient. MemoryReport names the result
// type, so this call cannot share the method's name.
func ReportMemory(ctx context.Context, apiURL, token string, opts *MemoryReportOptions, clientOpts ...Option) (*MemoryReport, error) {
	return httpClient(apiURL, token, clientOpts).MemoryReport(ctx, opts)
}

// DumpHeap is Client.HeapDump with only the instance's API URL and token: it
// makes the same HTTP call without dialing the WebSocket NewClient opens. It
// takes the same Options as NewClient.
func DumpHeap(ctx context.Context, apiURL, token, localPath string, opts *HeapDumpOptions, clientOpts ...Option) error {
	return httpClient(apiURL, token, clientOpts).HeapDump(ctx, localPath, opts)
}

func httpClient(apiURL, token string, opts []Option) *Client {
	c := &Client{http: direct.Client{URL: strings.TrimRight(apiURL, "/"), Token: token, HTTPClient: proxy.Client()}}
	for _, opt := range opts {
		opt(c)
	}
	c.http = c.http.Renewing(c.connectionOptions.TokenSource)
	return c
}

// profileApp posts to one of the instance's profiling operations and hands its
// answer to read. The instance gives up after serverSeconds; the extra ten
// seconds let its own answer arrive before this side does.
func (c *Client) profileApp(ctx context.Context, operation, name, bundleID string, serverSeconds int, read func(*http.Response) error) error {
	params := map[string]any{}
	if bundleID != "" {
		params["bundleId"] = bundleID
	}
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(serverSeconds+10)*time.Second)
	defer cancel()
	res, err := c.http.Do(ctx, http.MethodPost, c.http.URL+"/performance/"+name, bytes.NewReader(body), "application/json", -1)
	if direct.IsHTTPError(err, http.StatusNotFound) {
		return ErrAppProfilingUnavailable
	}
	if err == nil {
		err = read(res)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	return nil
}
