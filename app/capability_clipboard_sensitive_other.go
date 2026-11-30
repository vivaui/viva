//go:build (!darwin || ios) && !windows && (!linux || android)

package app

func clipboardSensitiveCapability() Capability { return 0 }
