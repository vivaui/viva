package windows

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

// A write that reports ERROR_NOT_FOUND must not look like a missing secret:
// StoreSecret promises ErrSecretNotFound never comes from it, and an
// application that stores a key on first use would otherwise surface the
// sentinel as its save error.
func TestSecretWriteNotFoundIsAnUnavailableStore(t *testing.T) {
	if err := secretError("write", errorNotFound); !errors.Is(err, platform.ErrSecretStoreUnavailable) || errors.Is(err, platform.ErrSecretNotFound) {
		t.Fatalf("write not found = %v, want the store unavailable", err)
	}
	for _, operation := range []string{"read", "delete"} {
		if err := secretError(operation, errorNotFound); !errors.Is(err, platform.ErrSecretNotFound) {
			t.Fatalf("%s not found = %v, want ErrSecretNotFound", operation, err)
		}
	}
}

// A Credential Manager filled by the user's entries refuses a write with
// ERROR_NOT_ENOUGH_MEMORY; that is a full store, not a missing one, and the same
// code from a read is not reinterpreted.
func TestSecretWriteOutOfMemoryIsAFullStore(t *testing.T) {
	if err := secretError("write", errorNotEnoughMemory); !errors.Is(err, platform.ErrSecretStoreFull) {
		t.Fatalf("write error 8 = %v, want ErrSecretStoreFull", err)
	}
	if err := secretError("read", errorNotEnoughMemory); errors.Is(err, platform.ErrSecretStoreFull) {
		t.Fatalf("read error 8 = %v, must not be a full store", err)
	}
}
