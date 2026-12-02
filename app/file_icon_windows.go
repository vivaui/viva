//go:build !viva_host && windows

package app

import windowsplatform "github.com/vivaui/viva/internal/platform/windows"

func defaultNativeFileIcon(path string, pixels int) ([]byte, error) {
	return windowsplatform.FileIconBGRA(path, pixels)
}
