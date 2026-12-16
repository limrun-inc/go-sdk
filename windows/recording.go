package windows

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"time"

	"github.com/limrun-inc/go-sdk/internal/direct"
	"github.com/limrun-inc/go-sdk/session"
)

// recordingStopTimeout outlasts the instance finishing the file and any
// upload the stop asks for, as on macOS.
const recordingStopTimeout = 180 * time.Second

var recordingIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// PersistOption keeps a recording after the instance ends.
type PersistOption = session.PersistOption

// RecordingOptions configures StartRecording.
type RecordingOptions struct {
	// RecordingID matches [a-z0-9][a-z0-9_-]{0,63}. Generated when empty; never reused.
	RecordingID string
	// Quality is the encoder quality from 5 to 10; the server default is 5.
	Quality *int
	// Persist uploads the recording when it stops, or when the instance is
	// deleted while it runs; list it with WindowsInstances.ListRecordings.
	Persist *PersistOption
}

// SaveRecordingTo says where StopRecording puts the finished MP4, besides the
// instance's own download URL.
type SaveRecordingTo struct {
	// PresignedURL is an HTTPS PUT URL the instance uploads the MP4 to before the stop returns.
	PresignedURL string
	// LocalPath is a file this client downloads the MP4 to.
	LocalPath string
}

// StartRecording starts recording the screen, without sound, and returns the
// recording's ID. Up to eight recordings may be active or finishing at once.
func (c *Client) StartRecording(ctx context.Context, opts *RecordingOptions) (string, error) {
	body := map[string]any{}
	if opts != nil {
		if opts.RecordingID != "" {
			if err := validateRecordingID(opts.RecordingID); err != nil {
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
	if err := c.call(ctx, "startVideoRecordingSession", body, &out, 0); err != nil {
		return "", err
	}
	return out.RecordingID, nil
}

// StopRecording stops a recording, or the latest active one when id is
// empty, and returns its download URL, which takes the instance token and
// lasts while the instance runs.
func (c *Client) StopRecording(ctx context.Context, id string, saveTo *SaveRecordingTo) (string, error) {
	params := map[string]any{}
	if id != "" {
		if err := validateRecordingID(id); err != nil {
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
	if err := c.call(ctx, "stopVideoRecordingSession", params, &out, recordingStopTimeout); err != nil {
		return "", err
	}
	if out.RecordingID == "" {
		out.RecordingID = id
	}
	if out.RecordingID == "" {
		return "", errors.New("the instance did not say which recording stopped")
	}
	downloadURL := c.http.URL + "/files?" + url.Values{"name": {"recording_" + out.RecordingID + ".mp4"}}.Encode()
	if saveTo != nil && saveTo.LocalPath != "" {
		if err := c.http.Download(ctx, downloadURL, saveTo.LocalPath); err != nil {
			return "", direct.WithReason(err)
		}
	}
	return downloadURL, nil
}

func validateRecordingID(id string) error {
	if !recordingIDPattern.MatchString(id) {
		return errors.New("recordingId must match ^[a-z0-9][a-z0-9_-]{0,63}$")
	}
	return nil
}
