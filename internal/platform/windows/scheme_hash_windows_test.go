package windows

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

// The hash names an application in the registry, so it has to stay SHA-256.
func TestSystemSHA256IsSHA256(t *testing.T) {
	for _, data := range [][]byte{[]byte("a"), []byte(`c:\program files\viva\app.exe`), bytes.Repeat([]byte{0, 1, 255}, 5000)} {
		got, err := systemSHA256(data)
		if err != nil {
			t.Fatal(err)
		}
		if want := sha256.Sum256(data); got != want {
			t.Errorf("%d bytes hash to %x, want %x", len(data), got, want)
		}
	}
}
