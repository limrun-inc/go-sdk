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

// SnapshotSaveFollowOptions configures FollowSnapshot of an iOS, macOS, Windows or Chrome instance.
// T is the instance's Status.Snapshot type.
type SnapshotSaveFollowOptions[T any] struct {
	// How long to wait for the save to end. Defaults to 12 minutes; the server bounds a save at ten.
	Timeout time.Duration
	// Called once per distinct state, including the state the stream opens with.
	OnUpdate func(T)
	// Called when the stream is open, and again after each reconnect. Wait for the first call before
	// deleting the instance to see every step: a save can end within seconds.
	OnOpen func()
}

type SnapshotSaveFollowResult[T any] struct {
	// How the save ended, or the last state seen when Gone is set.
	Snapshot T
	// True if the instance disappeared without a recorded outcome, so how its save ended is unknown.
	Gone bool
}

// SnapshotSaveGoneError means the instance was gone before the stream opened and has no recorded
// outcome.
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

// IsSnapshotSaveTerminal reports whether nothing more will happen to an iOS, macOS, Windows or Chrome
// instance's save in this phase. An iOS save that succeeded ends as "saved", the others as
// "published".
func IsSnapshotSaveTerminal(phase string) bool {
	return slices.Contains([]string{"published", "saved", "skipped", "failed", "timed_out"}, phase)
}

// FollowSnapshot follows the save of the simulator snapshot until it ends. Start it before Delete,
// and delete once OnOpen is called, to see every step. The save is "idle" while the instance runs,
// and "disabled" when nothing will be saved.
func (r *IosInstanceService) FollowSnapshot(ctx context.Context, id string, options SnapshotSaveFollowOptions[IosInstanceSnapshot], opts ...option.RequestOption) (*SnapshotSaveFollowResult[IosInstanceSnapshot], error) {
	return followSnapshotSave(ctx, "ios_instances", id, options, func(s IosInstanceSnapshot) string { return s.Save.Phase }, slices.Concat(r.Options, opts))
}

// GetSnapshot returns how far the save of the disk snapshot got. It is empty until the instance is
// deleted.
func (r *MacosInstanceService) GetSnapshot(ctx context.Context, id string, opts ...option.RequestOption) (*MacosInstanceStatusSnapshot, error) {
	return getSnapshotSave[MacosInstanceStatusSnapshot](ctx, "macos_instances", id, slices.Concat(r.Options, opts))
}

// FollowSnapshot follows the save of the disk snapshot until it ends. Start it before Delete, and
// delete once OnOpen is called, to see every step.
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
// delete once OnOpen is called, to see every step.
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
// delete once OnOpen is called, to see every step.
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
	deadline := time.Now().Add(timeout)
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
	}
	if gone {
		// The save can end between two connections, and the instance keeps the outcome after it is gone.
		if recorded, err := recordedSnapshotSave[T](ctx, deadline, resource, id, opts); err != nil {
			return nil, err
		} else if recorded != nil && IsSnapshotSaveTerminal(phase(*recorded)) {
			if options.OnUpdate != nil {
				options.OnUpdate(*recorded)
			}
			return &SnapshotSaveFollowResult[T]{Snapshot: *recorded}, nil
		}
	}
	if last == nil {
		return nil, &SnapshotSaveGoneError{id}
	}
	return &SnapshotSaveFollowResult[T]{Snapshot: *last, Gone: gone}, nil
}

// recordedSnapshotSave returns the snapshot status a terminated instance keeps, or nil when nothing
// says how its save ended by the deadline. Only an ended ctx is an error.
func recordedSnapshotSave[T any](ctx context.Context, deadline time.Time, resource, id string, opts []option.RequestOption) (*T, error) {
	var instance struct {
		Status struct {
			Snapshot *T `json:"snapshot"`
			// What the iOS API calls its snapshot.
			DeviceState *T `json:"deviceState"`
		} `json:"status"`
	}
	readCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if err := requestconfig.ExecuteNewRequest(readCtx, http.MethodGet, "v1/"+resource+"/"+url.PathEscape(id), nil, &instance, opts...); err != nil {
		return nil, ctx.Err()
	}
	if instance.Status.DeviceState != nil {
		return instance.Status.DeviceState, nil
	}
	return instance.Status.Snapshot, nil
}
