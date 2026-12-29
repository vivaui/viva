//go:build linux && !android

package app

// windowBorderDrawnByViva is true on Linux, where custom-titlebar windows
// have no system decorations or border and Viva draws the inner edge itself.
const windowBorderDrawnByViva = true
