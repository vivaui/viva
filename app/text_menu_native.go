//go:build !viva_host && ((darwin && !ios) || windows)

package app

// defaultNativeTextMenus reports that this platform shows the system's own menu for a
// text field.
func defaultNativeTextMenus() bool { return true }
