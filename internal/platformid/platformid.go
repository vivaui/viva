// Package platformid names the platform the application runs on when that is a
// runtime fact rather than a build target. A native build knows it from the
// target; the browser build asks the page, because the same wasm binary runs on
// macOS, Windows and Linux.
package platformid

// Mac is true when the application presents itself with macOS conventions
// (Command as the primary modifier, ⌘ in shortcut keycaps). It is a variable,
// not a constant, because Go's browser target is one platform at build time and
// any of them at run time.
var Mac = false
