//go:build windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func nativeWebSchemeURL(name, url string) string { return windowsplatform.WebSchemeURL(name, url) }
