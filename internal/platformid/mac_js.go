//go:build js && wasm

package platformid

import (
	"strings"
	"syscall/js"
)

// init reads the browser's platform: the wasm binary is the same file on every
// operating system, and shortcut conventions follow the operating system the
// page is shown on.
func init() { Mac = detectMac() }

func detectMac() bool {
	navigator := js.Global().Get("navigator")
	if navigator.IsUndefined() || navigator.IsNull() {
		return false
	}
	// Chromium's structured hint is the most reliable; Safari and Firefox only
	// have navigator.platform and the user agent.
	if data := navigator.Get("userAgentData"); data.Type() == js.TypeObject {
		if platform := data.Get("platform"); platform.Type() == js.TypeString {
			return platform.String() == "macOS"
		}
	}
	if platform := navigator.Get("platform"); platform.Type() == js.TypeString {
		if strings.Contains(platform.String(), "Mac") {
			return true
		}
	}
	if agent := navigator.Get("userAgent"); agent.Type() == js.TypeString {
		return strings.Contains(agent.String(), "Macintosh")
	}
	return false
}
