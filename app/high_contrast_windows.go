//go:build !viva_host && windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func defaultNativeHighContrast() bool { return windowsplatform.HighContrast() }
