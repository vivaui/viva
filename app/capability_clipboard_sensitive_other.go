//go:build ((!darwin || ios) && !windows && (!linux || android)) || (viva_host && linux && !android)

package app

func clipboardSensitiveCapability() Capability { return 0 }
