package limrun

import "github.com/limrun-inc/go-sdk/packages/param"

// IosSnapshotConfig is a simulator snapshot: the installed user apps, their data, app group
// containers, the keychain and supported privacy permissions, restored at creation and saved at
// termination. Keys are shared by the whole organization and the last save wins.
type IosSnapshotConfig struct {
	// Restore this key and save back to it at termination. Up to 128 characters: a letter or
	// digit, followed by letters, digits or ._-@:+. A new key starts clean and the first save
	// creates it.
	Key string `json:"key,omitzero" api:"required"`
	// "server" (the default) restores before the instance becomes ready. "client" returns
	// Status.Snapshot.Restore.DownloadURL and leaves the restore to the caller, who must then call
	// POST /v1/ios_instances/{id}/device_state/ready before the instance can save.
	//
	// Any of "server", "client".
	RestoreMode string `json:"restoreMode,omitzero"`
	paramObj
}

func (r IosSnapshotConfig) MarshalJSON() ([]byte, error) {
	type shadow IosSnapshotConfig
	return param.MarshalObject(r, (*shadow)(&r))
}

// IosSnapshotRestoreStatus reports how the restore went.
type IosSnapshotRestoreStatus struct {
	// "restored" applied the saved state. "empty" found nothing under the key, so the simulator
	// starts clean and the save creates the snapshot. "failed" leaves the instance ready with
	// saving disabled, because the restore may have left partial state. "pending" has not
	// finished; in client mode it stays pending until the caller reports the restore done.
	// "disabled" means no key is set.
	//
	// Any of "disabled", "pending", "restored", "empty", "failed".
	Phase string `json:"phase"`
	// Client restore mode only: pass it to the simulator's importDeviceState command. An empty
	// string means nothing is saved. It is a presigned URL, so do not log it.
	DownloadURL string `json:"downloadUrl,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Message     string `json:"message,omitempty"`
}

// IosSnapshotSaveStatus reports what the save does at termination.
type IosSnapshotSaveStatus struct {
	// "idle" saves at termination. "disabled" means no key is set or the restore did not
	// succeed. The other phases appear while the instance terminates.
	//
	// Any of "disabled", "idle", "requested", "saved", "skipped", "failed", "timed_out".
	Phase     string `json:"phase"`
	Reason    string `json:"reason,omitempty"`
	Message   string `json:"message,omitempty"`
	SizeBytes *int64 `json:"sizeBytes,omitempty"`
}

// IosInstanceSnapshot is how the restore went, and what the save will do or how it ended.
type IosInstanceSnapshot struct {
	Restore IosSnapshotRestoreStatus `json:"restore"`
	Save    IosSnapshotSaveStatus    `json:"save"`
}
