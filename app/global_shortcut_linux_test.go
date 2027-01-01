//go:build !android

package app

import (
	"errors"
	"fmt"
	"testing"

	linuxplatform "github.com/vivaui/viva/internal/platform/linux"
)

func TestMapPortalGlobalShortcutError(t *testing.T) {
	denied := fmt.Errorf("%w: An app id is required", linuxplatform.ErrGlobalShortcutPermissionDenied)
	got := mapPortalGlobalShortcutError(denied)
	if !errors.Is(got, ErrPermissionDenied) {
		t.Fatalf("mapPortalGlobalShortcutError(denied) = %v, want ErrPermissionDenied", got)
	}
	if errors.Is(got, ErrUnsupported) {
		t.Fatalf("mapPortalGlobalShortcutError(denied) = %v must not map to ErrUnsupported", got)
	}

	other := errors.New("other portal failure")
	if got := mapPortalGlobalShortcutError(other); got != other {
		t.Fatalf("mapPortalGlobalShortcutError(other) = %v, want original error", got)
	}
}
