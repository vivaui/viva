//go:build !windows

package app

func nativeWebSchemeURL(_, url string) string { return url }
