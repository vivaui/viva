//go:build !js || viva_host

package app

func platformReduceMotion() bool { return nativeReduceMotion() }
