//go:build js && wasm

package platform

import (
	"syscall/js"
	"testing"
)

func TestWebView2BridgeDeliversNativeMessages(t *testing.T) {
	window := js.Global().Get("Object").New()
	channel := js.Global().Get("EventTarget").New()
	window.Set("chrome", map[string]any{"webview": channel})
	inject := js.Global().Get("Function").New("window", WebBridgeMainFrameOnlyScript)
	window.Set("top", js.Global())
	inject.Invoke(window)
	if !window.Get("viva").IsUndefined() {
		t.Fatal("subframe received the main-frame bridge")
	}
	window.Set("top", window)
	inject.Invoke(window)
	inject.Invoke(window)

	var received []string
	handler := js.FuncOf(func(_ js.Value, args []js.Value) any {
		received = append(received, args[0].Get("data").String())
		return nil
	})
	defer handler.Release()
	window.Get("viva").Set("onmessage", handler)
	for i, want := range []string{"", "line\n引号\"\x00"} {
		event := js.Global().Get("MessageEvent").New("message", map[string]any{"data": want})
		channel.Call("dispatchEvent", event)
		if len(received) != i+1 || received[i] != want {
			t.Fatalf("message %d: received %q, want one delivery of %q", i, received, want)
		}
	}
}
