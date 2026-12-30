package windows

import (
	"context"

	"github.com/limrun-inc/go-sdk/internal/screenrecording"
	"github.com/limrun-inc/go-sdk/session"
)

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
	return screenrecording.Start(ctx, c.call, (*screenrecording.Options)(opts))
}

// StopRecording stops a recording, or the latest active one when id is
// empty, and returns its download URL, which takes the instance token and
// lasts while the instance runs.
func (c *Client) StopRecording(ctx context.Context, id string, saveTo *SaveRecordingTo) (string, error) {
	return screenrecording.Stop(ctx, c.call, c.http, id, (*screenrecording.SaveTo)(saveTo))
}
