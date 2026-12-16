package linux

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestSelectUnlockedItemNeverUnlocksALockedItem(t *testing.T) {
	if item, err := selectUnlockedItem([]string{"/item/unlocked", "/item/other"}, []string{"/item/locked"}); err != nil || item != "/item/unlocked" {
		t.Fatalf("with an unlocked item: %q, %v", item, err)
	}
	if _, err := selectUnlockedItem(nil, []string{"/item/locked"}); !errors.Is(err, platform.ErrSecretLocked) {
		t.Fatalf("with only a locked item: %v", err)
	}
	if _, err := selectUnlockedItem(nil, nil); !errors.Is(err, platform.ErrSecretNotFound) {
		t.Fatalf("with no item: %v", err)
	}
}
