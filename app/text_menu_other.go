//go:build !viva_host && !((darwin && !ios) || windows)

package app

// defaultNativeTextMenus reports that this platform has no menu of its own to show for
// a text field outside a toolkit, so the page draws one.
func defaultNativeTextMenus() bool { return false }
