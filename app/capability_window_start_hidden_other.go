//go:build !windows

package app

// capabilityWindowStartHidden is absent on platforms that open a new window on
// screen whatever Config.StartHidden asks; see
// capability_window_start_hidden_windows.go.
const capabilityWindowStartHidden Capability = 0
