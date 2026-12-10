//go:build !android

package linux

import "fmt"

// AddRecentDocument is unavailable until updates can preserve other desktop
// applications' concurrent history changes. A GBookmarkFile load/to_file cycle
// overwrites interleaved writes, and X11 has no shared recent-manager service.
// The caller should retain its own recent files; this function never opens XBEL.
func AddRecentDocument(string) error {
	return fmt.Errorf("%w: system recent documents require a transactional desktop history service", ErrUnsupported)
}
