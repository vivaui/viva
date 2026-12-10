//go:build !android

package app

import linuxplatform "github.com/vivaui/viva/internal/platform/linux"

func nativeAddRecentDocument(path string) error {
	return linuxSystemError(linuxplatform.AddRecentDocument(path))
}
