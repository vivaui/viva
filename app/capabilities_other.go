//go:build (!darwin && !windows && !linux && !(js && wasm)) || (js && wasm && viva_host)

package app

func nativeCapabilities() Capabilities { return 0 }
