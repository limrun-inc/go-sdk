package limrun

import "time"

// SetEgressHeaderRetryDelays shortens New's waits between egress header
// attempts for a test, and returns a function that restores them.
func SetEgressHeaderRetryDelays(delays []time.Duration) (restore func()) {
	previous := egressHeaderRetryDelays
	egressHeaderRetryDelays = delays
	return func() { egressHeaderRetryDelays = previous }
}
