//go:build !viva_host && darwin && !ios

package app

import darwinplatform "github.com/vivaui/viva/internal/platform/darwin"

func defaultNativeSchemeHandlerAvailable(scheme string) (bool, error) {
	return darwinplatform.SchemeHandlerAvailable(scheme)
}
