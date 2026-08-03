package run

import "time"

const (
	DefaultRunTimeout  = 5 * time.Minute
	DefaultToolTimeout = 30 * time.Second
)

// NormalizeTimeouts applies defaults when a timeout is not configured.
func NormalizeTimeouts(runTimeout, toolTimeout time.Duration) (time.Duration, time.Duration) {
	if runTimeout <= 0 {
		runTimeout = DefaultRunTimeout
	}
	if toolTimeout <= 0 {
		toolTimeout = DefaultToolTimeout
	}
	return runTimeout, toolTimeout
}
