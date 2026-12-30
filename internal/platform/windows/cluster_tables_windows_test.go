package windows

import (
	"math"
	"strings"
	"testing"
	"unsafe"
)

// The advances of a line's clusters place the caret where DirectWrite's own hit test does.
func TestClusterTablesMatchHitTesting(t *testing.T) {
	engine, err := theTextEngine()
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("The quick brown fox, 0123. ", 80)
	for _, value := range []string{
		"a", " ", "Hello, wide world  ", "office affluent fjord waffle", "AVATAR To. Ty", "tab\there", long,
		"中文输入法，混排 English 与数字 42。", "かな漢字カタカナ", "한국어 문장", "e\u0301 a\u0308\u0304 n\u0303", "👩‍👩‍👧‍👦 🇨🇳 👍🏽 😀",
		"हिन्दी क्षत्रिय", "ภาษาไทยน้ำ", "नमस्ते world 😀 中", "\u200bzero\u200dwidth\ufeff", "\xff bad \xc3 bytes",
	} {
		for _, size := range []float32{12, 14, 17.5} {
			for _, weight := range []float32{400, 700} {
				line, err := engine.shape(value, size, weight)
				if err != nil {
					t.Fatal(err)
				}
				if err := engine.ensureTables(line, value); err != nil {
					t.Fatal(err)
				}
				tables := line.tables
				unit := uint32(0)
				for at := 0; at <= len(value); {
					position, trailing := unit, uintptr(0)
					if at == len(value) {
						position, trailing = unit-1, 1
					}
					var x, y float32
					var hit hitMetrics
					if err := hresult(comCall5(line.layout, writeHitTestTextPosition, uintptr(position), trailing, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&hit)))); err != nil {
						t.Fatal(err)
					}
					// DirectWrite adds the advances up in single precision, so it drifts far along a line.
					if got := tables.caret[at]; math.Abs(float64(got-(x-line.left))) > max(0.02, float64(x)*1e-5) {
						t.Fatalf("%.40q at %g/%g: caret %d is %v, DirectWrite says %v", value, size, weight, at, got, x-line.left)
					}
					if at == len(value) {
						break
					}
					if hit.Position != unit {
						t.Fatalf("%.40q at %g/%g: byte %d starts a cluster, DirectWrite's starts at unit %d, not %d", value, size, weight, at, hit.Position, unit)
					}
					next := int(tables.next[at])
					for _, r := range value[at:next] {
						unit++
						if r > 0xffff {
							unit++
						}
					}
					if unit != hit.Position+hit.Length {
						t.Fatalf("%.40q at %g/%g: the cluster at %d ends at unit %d, DirectWrite's at %d", value, size, weight, at, unit, hit.Position+hit.Length)
					}
					at = next
				}
				line.close()
			}
		}
	}
}

func BenchmarkLongLineCarets(b *testing.B) {
	engine, err := theTextEngine()
	if err != nil {
		b.Fatal(err)
	}
	value := strings.Repeat("Hello wide world ", 600)
	line, err := engine.shape(value, 14, 400)
	if err != nil {
		b.Fatal(err)
	}
	defer line.close()
	for b.Loop() {
		line.tables = nil
		if err := engine.ensureTables(line, value); err != nil {
			b.Fatal(err)
		}
	}
}
