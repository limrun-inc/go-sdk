package limrun

import "github.com/limrun-inc/go-sdk/packages/param"

// InstanceSidecar names the servers that run next to the instance.
type InstanceSidecar struct {
	// Runs an agent-device daemon next to the device, so an agent can drive it from any machine
	// without installing a simulator or an emulator there. It reports to
	// Status.Sidecar.AgentDevice.
	AgentDevice InstanceSidecarAgentDevice `json:"agentDevice,omitzero"`
	paramObj
}

func (r InstanceSidecar) MarshalJSON() ([]byte, error) {
	type shadow InstanceSidecar
	return param.MarshalObject(r, (*shadow)(&r))
}

// InstanceSidecarAgentDevice configures the agent-device daemon.
type InstanceSidecarAgentDevice struct {
	Enabled param.Opt[bool] `json:"enabled,omitzero"`
	// Exact agent-device version to run, 0.21.46 or later. A version other than the preinstalled
	// default is installed from npm while the instance starts. Omit it to run the default.
	Version param.Opt[string] `json:"version,omitzero"`
	paramObj
}

func (r InstanceSidecarAgentDevice) MarshalJSON() ([]byte, error) {
	type shadow InstanceSidecarAgentDevice
	return param.MarshalObject(r, (*shadow)(&r))
}

// InstanceSidecarStatus reports the servers that run next to the instance.
type InstanceSidecarStatus struct {
	AgentDevice InstanceSidecarAgentDeviceStatus `json:"agentDevice"`
}

// InstanceSidecarAgentDeviceStatus is where the agent-device daemon answers.
type InstanceSidecarAgentDeviceStatus struct {
	// Pass this to agent-device as AGENT_DEVICE_DAEMON_BASE_URL, and the instance's Status.Token as
	// AGENT_DEVICE_DAEMON_AUTH_TOKEN.
	URL string `json:"url,omitempty"`
	// The agent-device version that is running.
	Version string `json:"version,omitempty"`
	// Why agent-device did not start. The instance still becomes ready without it.
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// InstanceAdapters are endpoints that serve the instance in another tool's own protocol.
type InstanceAdapters struct {
	T3code InstanceT3codeAdapter `json:"t3code"`
}

// InstanceT3codeAdapter is where T3 Code connects to the instance.
type InstanceT3codeAdapter struct {
	// Base URL where T3 Code shows and drives the device. It speaks the protocol of Expo's
	// serve-sim on iOS and serve-emu on Android. Send the control or stream token as a bearer
	// token. GET <url>/api describes the stream.
	URL string `json:"url"`
}
