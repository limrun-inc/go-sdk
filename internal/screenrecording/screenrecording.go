// Package screenrecording starts and stops screen recordings over the
// signaling WebSocket, which Windows and Chrome instances serve alike.
package screenrecording

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"time"

	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/session"
)

// stopTimeout outlasts the instance finishing the file and any upload the
// stop asks for, as on macOS.
const stopTimeout = 180 * time.Second

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Call sends one signaling command and decodes its reply into out.
type Call func(ctx context.Context, kind string, params, out any, timeout time.Duration) error

// Options mirrors each instance package's RecordingOptions, which convert to it.
type Options struct {
	RecordingID string
	Quality     *int
	Persist     *session.PersistOption
}

// SaveTo mirrors each instance package's SaveRecordingTo, which converts to it.
type SaveTo struct {
	PresignedURL string
	LocalPath    string
}

// Start starts a recording and returns its ID.
func Start(ctx context.Context, call Call, opts *Options) (string, error) {
	body := map[string]any{}
	if opts != nil {
		if opts.RecordingID != "" {
			if err := validateID(opts.RecordingID); err != nil {
				return "", err
			}
			body["recordingId"] = opts.RecordingID
		}
		if opts.Quality != nil {
			body["quality"] = *opts.Quality
		}
		fields, err := opts.Persist.Fields()
		if err != nil {
			return "", err
		}
		for k, v := range fields {
			body[k] = v
		}
	}
	var out struct {
		RecordingID string `json:"recordingId"`
	}
	if err := call(ctx, "startVideoRecordingSession", body, &out, 0); err != nil {
		return "", err
	}
	return out.RecordingID, nil
}

// Stop stops a recording, or the latest active one when id is empty, and
// returns the finished file's URL on the instance, downloading it first when
// saveTo names a local path.
func Stop(ctx context.Context, call Call, instance direct.Client, id string, saveTo *SaveTo) (string, error) {
	params := map[string]any{}
	if id != "" {
		if err := validateID(id); err != nil {
			return "", err
		}
		params["recordingId"] = id
	}
	if saveTo != nil && saveTo.PresignedURL != "" {
		params["upload"] = map[string]string{"presignedUrl": saveTo.PresignedURL}
	}
	var out struct {
		RecordingID string `json:"recordingId"`
	}
	if err := call(ctx, "stopVideoRecordingSession", params, &out, stopTimeout); err != nil {
		return "", err
	}
	if out.RecordingID == "" {
		out.RecordingID = id
	}
	if out.RecordingID == "" {
		return "", errors.New("the instance did not say which recording stopped")
	}
	downloadURL := instance.URL + "/files?" + url.Values{"name": {"recording_" + out.RecordingID + ".mp4"}}.Encode()
	if saveTo != nil && saveTo.LocalPath != "" {
		if err := instance.Download(ctx, downloadURL, saveTo.LocalPath); err != nil {
			return "", direct.WithReason(err)
		}
	}
	return downloadURL, nil
}

func validateID(id string) error {
	if !idPattern.MatchString(id) {
		return errors.New("recordingId must match ^[a-z0-9][a-z0-9_-]{0,63}$")
	}
	return nil
}
