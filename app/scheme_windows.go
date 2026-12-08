//go:build !viva_host && windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func defaultNativeSchemeHandlerAvailable(scheme string) (bool, error) {
	return windowsplatform.SchemeHandlerAvailable(scheme)
}
