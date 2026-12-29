//go:build windows || (linux && !android) || (js && wasm)

package app

// Windows, Linux and Web deliver touchscreen contacts. On macOS the
// trackpad sends precise scroll events through the wheel path.
func init() { installTouch() }
