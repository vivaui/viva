//go:build js && wasm

package app

import (
	"errors"
	"testing"
)

func TestDesktopBrowserCapabilitiesReportUnsupported(t *testing.T) {
	window := &Window{control: struct{ WindowControl }{}}
	application := &Application{host: struct{ Host }{}}
	for _, err := range []error{window.Minimize(), window.SetDocumentIdentity(DocumentIdentity{}), application.SetDockMenu(nil), application.SetJumpList(JumpList{}), nativeAddRecentDocument("document.md")} {
		if !errors.Is(err, ErrUnsupported) {
			t.Fatalf("browser desktop capability result=%v", err)
		}
	}
}
