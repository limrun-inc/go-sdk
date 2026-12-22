package limrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/limrun-inc/go-sdk/internal/requestconfig"
	"github.com/limrun-inc/go-sdk/option"
)

// SnapshotSaveFollowOptions configures FollowSnapshot of a macOS, Windows or Chrome instance. T is
// the instance's Status.Snapshot type.
type SnapshotSaveFollowOptions[T any] struct {
	// How long to wait for the save to end. Defaults to 12 minutes; the server bounds a save at ten.
	Timeout time.Duration
	// Called once per distinct state, including the state the stream opens with.
	OnUpdate func(T)
	// Called when the stream is open, and again after each reconnect. Wait for the first call before
	// deleting the instance: a save can end within seconds, and its outcome is not readable later.
	OnOpen func()
}

type SnapshotSaveFollowResult[T any] struct {
	// The last state seen, terminal unless the instance was gone first.
	Snapshot T
	// True if the instance disappeared before a save reached a terminal phase.
	Gone bool
}

// SnapshotSaveGoneError means the instance was gone before the stream opened, so nothing is known
// of its save.
type SnapshotSaveGoneError struct{ InstanceID string }

func (e *SnapshotSaveGoneError) Error() string {
	return "instance " + e.InstanceID + " was gone before it reported any save"
}

// SnapshotSaveTimeoutError means the save had not ended when the wait ran out. Phase is the last
// one seen, or empty.
type SnapshotSaveTimeoutError struct {
	Timeout time.Duration
	Phase   string
}

func (e *SnapshotSaveTimeoutError) Error() string {
	msg := fmt.Sprintf("timed out after %.0fs waiting for the save to finish", e.Timeout.Seconds())
	if e.Phase != "" {
		msg += " (last phase: " + e.Phase + ")"
	}
	return msg
}

// IsSnapshotSaveTerminal reports whether nothing more will happen to a macOS, Windows or Chrome
// instance's save in this phase.
func IsSnapshotSaveTerminal(phase string) bool {
	return slices.Contains([]string{"published", "skipped", "failed", "timed_out"}, phase)
}

// GetSnapshot returns how far the save of the disk snapshot got. It is empty until the instance is
// deleted.
func (r *MacosInstanceService) GetSnapshot(ctx context.Context, id string, opts ...option.RequestOption) (*MacosInstanceStatusSnapshot, error) {
	return getSnapshotSave[MacosInstanceStatusSnapshot](ctx, "macos_instances", id, slices.Concat(r.Options, opts))
}

// FollowSnapshot follows the save of the disk snapshot until it ends. Start it before Delete, and
// delete once OnOpen is called: the instance stops reporting its save as soon as the save ends.
func (r *MacosInstanceService) FollowSnapshot(ctx context.Context, id string, options SnapshotSaveFollowOptions[MacosInstanceStatusSnapshot], opts ...option.RequestOption) (*SnapshotSaveFollowResult[MacosInstanceStatusSnapshot], error) {
	return followSnapshotSave(ctx, "macos_instances", id, options, func(s MacosInstanceStatusSnapshot) string {
		if s.Save == nil {
			return ""
		}
		return s.Save.Phase
	}, slices.Concat(r.Options, opts))
}

// GetSnapshot returns how far the save of the disk snapshot got. It is empty until the instance is
// deleted.
func (r *WindowsInstanceService) GetSnapshot(ctx context.Context, id string, opts ...option.RequestOption) (*WindowsInstanceStatusSnapshot, error) {
	return getSnapshotSave[WindowsInstanceStatusSnapshot](ctx, "windows_instances", id, slices.Concat(r.Options, opts))
}

// FollowSnapshot follows the save of the disk snapshot until it ends. Start it before Delete, and
// delete once OnOpen is called: the instance stops reporting its save as soon as the save ends.
func (r *WindowsInstanceService) FollowSnapshot(ctx context.Context, id string, options SnapshotSaveFollowOptions[WindowsInstanceStatusSnapshot], opts ...option.RequestOption) (*SnapshotSaveFollowResult[WindowsInstanceStatusSnapshot], error) {
	return followSnapshotSave(ctx, "windows_instances", id, options, func(s WindowsInstanceStatusSnapshot) string {
		if s.Save == nil {
			return ""
		}
		return s.Save.Phase
	}, slices.Concat(r.Options, opts))
}

// GetSnapshot returns how far the save of the browser profile got. It is empty until the instance
// is deleted.
func (r *ChromeInstanceService) GetSnapshot(ctx context.Context, id string, opts ...option.RequestOption) (*ChromeInstanceStatusSnapshot, error) {
	return getSnapshotSave[ChromeInstanceStatusSnapshot](ctx, "chrome_instances", id, slices.Concat(r.Options, opts))
}

// FollowSnapshot follows the save of the browser profile until it ends. Start it before Delete, and
// delete once OnOpen is called: the instance stops reporting its save as soon as the save ends.
func (r *ChromeInstanceService) FollowSnapshot(ctx context.Context, id string, options SnapshotSaveFollowOptions[ChromeInstanceStatusSnapshot], opts ...option.RequestOption) (*SnapshotSaveFollowResult[ChromeInstanceStatusSnapshot], error) {
	return followSnapshotSave(ctx, "chrome_instances", id, options, func(s ChromeInstanceStatusSnapshot) string {
		if s.Save == nil {
			return ""
		}
		return s.Save.Phase
	}, slices.Concat(r.Options, opts))
}

func getSnapshotSave[T any](ctx context.Context, resource, id string, opts []option.RequestOption) (res *T, err error) {
	if id == "" {
		return nil, errors.New("missing required id parameter")
	}
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, "v1/"+resource+"/"+url.PathEscape(id)+"/snapshot", nil, &res, opts...)
	return res, err
}

func followSnapshotSave[T any](ctx context.Context, resource, id string, options SnapshotSaveFollowOptions[T], phase func(T) string, opts []option.RequestOption) (*SnapshotSaveFollowResult[T], error) {
	if id == "" {
		return nil, errors.New("missing required id parameter")
	}
	timeout := options.Timeout
	if timeout == 0 {
		timeout = 12 * time.Minute
	}
	last, gone, err := phaseStream[T]{
		endpoint:  "v1/" + resource + "/" + url.PathEscape(id) + "/snapshot",
		eventName: "snapshot",
		confirmGone: func(ctx context.Context) error {
			_, err := getSnapshotSave[T](ctx, resource, id, opts)
			return err
		},
		transitionKey: func(s T) string {
			key, _ := json.Marshal(s)
			return string(key)
		},
		isTerminal: func(s T) bool { return IsSnapshotSaveTerminal(phase(s)) },
		onUpdate:   options.OnUpdate,
		onOpen:     options.OnOpen,
	}.follow(ctx, timeout, opts)
	var timedOut *errPhaseTimeout[T]
	switch {
	case errors.As(err, &timedOut):
		timeoutErr := &SnapshotSaveTimeoutError{Timeout: timeout}
		if timedOut.last != nil {
			timeoutErr.Phase = phase(*timedOut.last)
		}
		return nil, timeoutErr
	case err != nil:
		return nil, err
	case last == nil:
		return nil, &SnapshotSaveGoneError{id}
	}
	return &SnapshotSaveFollowResult[T]{Snapshot: *last, Gone: gone}, nil
}
