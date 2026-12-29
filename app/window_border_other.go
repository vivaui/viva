//go:build !linux || android

package app

// windowBorderDrawnByViva is false on platforms that draw the window border
// in their native adapter or have no native window.
const windowBorderDrawnByViva = false
