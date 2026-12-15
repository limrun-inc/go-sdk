package limrun

import "github.com/limrun-inc/go-sdk/packages/param"

// DesktopSnapshotConfig is the disk snapshot a macOS or Windows instance is created with. A
// snapshot is an asset named by its key, so the instance's role decides what it may use: it needs
// read on each restore key's asset name, and upload, and create or update, on Key's. A create
// whose role cannot save Key is refused. The restore starts when a client calls the guest
// client's RestoreSnapshot, which is also where an encryption key and excluded paths go.
type DesktopSnapshotConfig struct {
	// Key is the asset name the instance saves its changes under when it terminates: 1 to 128
	// letters, digits or . _ @ : + - /, starting with a letter or digit. Slashes group keys,
	// such as mac/main. Each save replaces the snapshot. Omit it to restore without saving.
	Key param.Opt[string] `json:"key,omitzero"`
	// RestoreKeys are asset names the instance restores from, tried in order: the exact name
	// first, then the newest snapshot whose name starts with it. Up to 10. They default to Key.
	RestoreKeys []string `json:"restoreKeys,omitzero"`
	paramObj
}

func (r DesktopSnapshotConfig) MarshalJSON() ([]byte, error) {
	type shadow DesktopSnapshotConfig
	return param.MarshalObject(r, (*shadow)(&r))
}
