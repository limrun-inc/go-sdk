package limrun

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/limrun-inc/go-sdk/build"
	"github.com/limrun-inc/go-sdk/chrome"
	"github.com/limrun-inc/go-sdk/internal/requestconfig"
	"github.com/limrun-inc/go-sdk/macos"
	"github.com/limrun-inc/go-sdk/option"
	"github.com/limrun-inc/go-sdk/websocket/android"
	"github.com/limrun-inc/go-sdk/websocket/ios"
	"github.com/limrun-inc/go-sdk/windows"
)

func instanceCredentials(apiURL, token string) error {
	if apiURL == "" {
		return errors.New("instance not ready: apiUrl is not available")
	}
	if token == "" {
		return errors.New("instance control token is not available; the caller needs full control of the instance")
	}
	return nil
}
func (r *IosInstanceService) CreateClient(instance IosInstance, opts ...ios.Option) (*ios.Client, error) {
	if err := instanceCredentials(instance.Status.APIURL, instance.Status.Token); err != nil {
		return nil, err
	}
	return ios.NewClient(instance.Status.APIURL, instance.Status.Token, opts...)
}
func (r *AndroidInstanceService) CreateClient(instance AndroidInstance, opts ...android.Option) (*android.Client, error) {
	if err := instanceCredentials(instance.Status.APIURL, instance.Status.Token); err != nil {
		return nil, err
	}
	opts = append([]android.Option{android.WithADBURL(instance.Status.AdbWebSocketURL)}, opts...)
	return android.NewClient(instance.Status.APIURL, instance.Status.Token, opts...)
}

type XcodeClient struct {
	*build.XcodeClient
	ios IosInstanceService
}

// instanceEnded builds the build.ExecOptions.InstanceEnded answer for one
// instance from its API record, so a build cut short says the instance ran out
// of memory or timed out instead of only that its stream died.
func instanceEnded(id string, status func(context.Context) (state, reason, message string, err error)) build.Option {
	return build.WithInstanceEnded(func(ctx context.Context) (string, error) {
		state, reason, message, err := status(ctx)
		var apiErr *Error
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return "instance " + id + " no longer exists", nil
		}
		if err != nil || (state != "terminating" && state != "terminated") {
			return "", err
		}
		why := strings.Join(slices.DeleteFunc([]string{reason, message}, func(s string) bool { return s == "" }), ": ")
		if why != "" {
			why = " (" + why + ")"
		}
		return "instance " + id + " was terminated while the command was running" + why, nil
	})
}

func (r *XcodeInstanceService) CreateClient(instance XcodeInstance, opts ...build.Option) (*XcodeClient, error) {
	if err := instanceCredentials(instance.Status.APIURL, instance.Status.Token); err != nil {
		return nil, err
	}
	id := instance.Metadata.ID
	opts = append(slices.Clone(opts), instanceEnded(id, func(ctx context.Context) (string, string, string, error) {
		got, err := r.Get(ctx, id)
		if err != nil {
			return "", "", "", err
		}
		return got.Status.State, got.Status.TerminationReason, got.Status.ErrorMessage, nil
	}))
	return r.CreateClientWithCredentials(instance.Status.APIURL, instance.Status.Token, opts...)
}
func (r *GradleInstanceService) CreateClient(instance GradleInstance, opts ...build.Option) (*build.GradleClient, error) {
	if err := instanceCredentials(instance.Status.APIURL, instance.Status.Token); err != nil {
		return nil, err
	}
	id := instance.Metadata.ID
	opts = append(slices.Clone(opts), instanceEnded(id, func(ctx context.Context) (string, string, string, error) {
		got, err := r.Get(ctx, id)
		if err != nil {
			return "", "", "", err
		}
		return got.Status.State, got.Status.TerminationReason, got.Status.ErrorMessage, nil
	}))
	return build.NewGradleClient(instance.Status.APIURL, instance.Status.Token, opts...), nil
}

// MacosClient runs commands, forwards ports and drives the screen inside a
// running macOS instance.
type MacosClient = macos.Client

// CreateClient connects to a running macOS instance. Options such as
// build.WithExecutionOptions set where Run writes its output.
func (r *MacosInstanceService) CreateClient(instance MacosInstance, opts ...build.Option) (*MacosClient, error) {
	return r.CreateClientWithCredentials(instance.Status.APIURL, instance.Status.Token, opts...)
}

// CreateClientWithCredentials connects to a macOS instance using an API URL and instance token.
func (r *MacosInstanceService) CreateClientWithCredentials(apiURL, token string, opts ...build.Option) (*MacosClient, error) {
	if err := instanceCredentials(apiURL, token); err != nil {
		return nil, err
	}
	return macos.NewClient(apiURL, token, opts...)
}

// WindowsClient drives the screen, manages apps and runs commands inside a
// running Windows instance.
type WindowsClient = windows.Client

// CreateClient connects to a running Windows instance.
func (r *WindowsInstanceService) CreateClient(instance WindowsInstance, opts ...build.Option) (*WindowsClient, error) {
	return r.CreateClientWithCredentials(instance.Status.APIURL, instance.Status.Token, opts...)
}

// CreateClientWithCredentials connects to a Windows instance using an API URL and instance token.
func (r *WindowsInstanceService) CreateClientWithCredentials(apiURL, token string, opts ...build.Option) (*WindowsClient, error) {
	if err := instanceCredentials(apiURL, token); err != nil {
		return nil, err
	}
	return windows.NewClient(apiURL, token, opts...)
}

// ChromeClient drives the screen of a running Chrome instance, records it and
// opens URLs in the browser's first tab.
type ChromeClient = chrome.Client

// CreateClient connects to a running Chrome instance.
func (r *ChromeInstanceService) CreateClient(instance ChromeInstance, opts ...build.Option) (*ChromeClient, error) {
	return r.CreateClientWithCredentials(instance.Status.APIURL, instance.Status.Token, opts...)
}

// CreateClientWithCredentials connects to a Chrome instance using an API URL and instance token.
func (r *ChromeInstanceService) CreateClientWithCredentials(apiURL, token string, opts ...build.Option) (*ChromeClient, error) {
	if err := instanceCredentials(apiURL, token); err != nil {
		return nil, err
	}
	return chrome.NewClient(apiURL, token, opts...)
}

type AttachedSimulator struct {
	IosInstanceID string
	Simulator     *IosInstance
}

// SimulatorDevice selects the simulator AttachNewSimulator creates, for
// example a Model of "ipad" or an OSVersion clue. These are the only spec
// fields the attachment honours; the simulator always gets no delegated
// permissions.
type SimulatorDevice struct {
	Model string
	Clues []IosInstanceNewParamsSpecClue
}

// AttachNewSimulator creates a simulator, waits for it, and attaches it to the
// Xcode instance. A simulator that fails to attach is deleted so no orphan is
// left for the caller to reap.
func (c *XcodeClient) AttachNewSimulator(ctx context.Context, device *SimulatorDevice) (*AttachedSimulator, error) {
	spec := IosInstanceNewParamsSpec{Role: IosInstanceNewParamsSpecRole{Permissions: []string{}}}
	if device != nil {
		spec.Model = device.Model
		spec.Clues = device.Clues
	}
	instance, err := c.ios.New(ctx, IosInstanceNewParams{Wait: Bool(true), Spec: spec})
	if err != nil {
		return nil, err
	}
	if _, err = c.AttachSimulator(ctx, instance.Status.APIURL, instance.Status.Token); err != nil {
		_ = c.ios.Delete(context.WithoutCancel(ctx), instance.Metadata.ID)
		return nil, err
	}
	return &AttachedSimulator{IosInstanceID: instance.Metadata.ID, Simulator: instance}, nil
}

// DeleteSimulator deletes a simulator instance on a best-effort basis and
// reports whether it succeeded.
func (c *XcodeClient) DeleteSimulator(ctx context.Context, id string) bool {
	return c.ios.Delete(ctx, id) == nil
}
func (r *XcodeInstanceService) ListBuildLogs(ctx context.Context, id string, opts ...option.RequestOption) (res []build.BuildLog, err error) {
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, "v1/xcode_instances/"+url.PathEscape(id)+"/build_logs", nil, &res, slices.Concat(r.Options, opts)...)
	return
}
func (r *GradleInstanceService) ListBuildLogs(ctx context.Context, id string, opts ...option.RequestOption) (res []build.BuildLog, err error) {
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, "v1/gradle_instances/"+url.PathEscape(id)+"/build_logs", nil, &res, slices.Concat(r.Options, opts)...)
	return
}
func (r *XcodeInstanceService) ListBazelBuildLogs(ctx context.Context, id string, opts ...option.RequestOption) (res []build.BazelBuildLog, err error) {
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, "v1/xcode_instances/"+url.PathEscape(id)+"/bazel_build_logs", nil, &res, slices.Concat(r.Options, opts)...)
	return
}

// CreateClientWithCredentials connects to a build daemon using an API URL and instance token.
func (r *XcodeInstanceService) CreateClientWithCredentials(apiURL, token string, opts ...build.Option) (*XcodeClient, error) {
	if err := instanceCredentials(apiURL, token); err != nil {
		return nil, err
	}
	return &XcodeClient{build.NewXcodeClient(apiURL, token, opts...), NewIosInstanceService(r.Options...)}, nil
}
