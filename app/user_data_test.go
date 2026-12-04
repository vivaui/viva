package app

import (
	"bytes"
	"errors"
	"testing"
)

// Sealing round-trips where the target has it, rejects damaged input, and is
// ErrUnsupported exactly where the capability is absent.
func TestProtectUserDataMatchesItsCapability(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	sealed, err := ProtectUserData(key)
	if !Supports(CapabilityUserDataProtection) {
		if !errors.Is(err, ErrUnsupported) {
			t.Fatalf("ProtectUserData without the capability = %v, want ErrUnsupported", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, key) {
		t.Fatal("the sealed bytes contain the data")
	}
	opened, err := UnprotectUserData(sealed)
	if err != nil || !bytes.Equal(opened, key) {
		t.Fatalf("UnprotectUserData = %q, %v; want the data back", opened, err)
	}
	damaged := append([]byte(nil), sealed...)
	damaged[len(damaged)-1] ^= 0xff
	if _, err := UnprotectUserData(damaged); err == nil {
		t.Fatal("UnprotectUserData opened damaged data")
	}
	if _, err := ProtectUserData(nil); err == nil {
		t.Fatal("ProtectUserData accepted no data")
	}
}
