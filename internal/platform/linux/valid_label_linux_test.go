package linux

import (
	"testing"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// A file name in another encoding reaches the text layer as a label; it must draw with
// replacement characters instead of failing the frame, and its runs must still cover
// the same text.
func TestValidLabelReplacesInvalidBytesAndKeepsRunsInStep(t *testing.T) {
	label := validLabel(platform.TextLabel{Value: "caf\xe9.txt", Runs: []gfx.TextRun{{Bytes: 4}, {Bytes: 4}}})
	if !utf8.ValidString(label.Value) {
		t.Fatalf("label text %q is not valid UTF-8", label.Value)
	}
	total := 0
	for _, run := range label.Runs {
		total += int(run.Bytes)
	}
	if total != len(label.Value) {
		t.Fatalf("runs cover %d bytes of %d", total, len(label.Value))
	}
	plain := validLabel(platform.TextLabel{Value: "\xff"})
	if plain.Value != "�" {
		t.Fatalf("plain label text = %q", plain.Value)
	}
}
