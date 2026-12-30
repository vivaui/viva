package windows

import (
	"fmt"
	"strings"
	"testing"
)

// widthCorpus is n lines mixing scripts, marks, emoji sequences and spacing.
func widthCorpus(n int) []string {
	words := []string{"Row", "value", "中文输入法", "かな", "한국어", "é", "👩‍👩‍👧‍👦", "🇨🇳", "office", "AVATAR", "To.",
		"हिन्दी", "ภาษาไทย", "مرحبا", "שלום", "file_name.txt", "  ", "\t", "\xff", "Ünïcödé"}
	lines := make([]string, n)
	for i := range lines {
		var line strings.Builder
		fmt.Fprintf(&line, "%d ", i)
		for j := range 1 + i%5 {
			line.WriteString(words[(i*7+j*3)%len(words)])
			line.WriteByte(' ')
		}
		fmt.Fprintf(&line, "%x", uint32(i)*2654435761)
		lines[i] = line.String()
	}
	lines[3] = ""
	return lines
}

// Lines measured together have the widths Width gives each.
func TestWidthsAreWhatWidthGives(t *testing.T) {
	engine, err := theTextEngine()
	if err != nil {
		t.Fatal(err)
	}
	lines := widthCorpus(2000)
	widths := make([]float32, len(lines))
	for _, italic := range []bool{false, true} {
		for _, size := range []float32{12, 14, 17.5} {
			for _, weight := range []float32{400, 700} {
				engine.Widths(widths, lines, size, weight, italic)
				for i, line := range lines {
					if want := engine.WidthStyle(line, size, weight, italic); widths[i] != want {
						t.Fatalf("%q at %g/%g italic %v: %v together, %v alone", line, size, weight, italic, widths[i], want)
					}
				}
			}
		}
	}
	engine.Widths(widths[:2], []string{"a", "b"}, -1, 400, false)
	if widths[0] != 0 || widths[1] != 0 {
		t.Fatal("an invalid size measured lines")
	}
}

func BenchmarkWidths10000(b *testing.B) {
	engine, err := theTextEngine()
	if err != nil {
		b.Fatal(err)
	}
	lines := make([]string, 10000)
	for i := range lines {
		lines[i] = fmt.Sprintf("Row %d value %x", i, uint32(i)*2654435761)
	}
	widths := make([]float32, len(lines))
	b.Run("together", func(b *testing.B) {
		for b.Loop() {
			engine.Widths(widths, lines, 14, 400, false)
		}
	})
	b.Run("alone", func(b *testing.B) {
		for b.Loop() {
			for _, line := range lines {
				shaped, _ := engine.shape(line, 14, 400)
				shaped.close()
			}
		}
	})
}
