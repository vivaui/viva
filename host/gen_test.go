package host_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/host/internal/gen"
)

func TestGeneratedUpToDate(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	want, err := gen.Render(root)
	if err != nil {
		t.Fatal(err)
	}
	for rel, expected := range want {
		actual, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v (run go generate ./host)", rel, err)
		}
		if !bytes.Equal(actual, expected) {
			t.Errorf("%s is out of date; run go generate ./host", rel)
		}
	}
}
