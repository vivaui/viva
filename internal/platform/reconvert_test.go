package platform

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/vivaui/viva/text"
)

// referenceReconvert balances the full line, trimming the longer side by one
// rune at a time. A tie removes the left rune, even if it is a pair.
func referenceReconvert(value string, sel text.Range, limit int) ([]uint16, int, int, bool) {
	r := []rune(value)
	a := min(len(r), max(0, sel.Start))
	b := min(len(r), max(a, sel.End))
	width := func(i, j int) int { return len(utf16.Encode(r[i:j])) }
	if a == b || width(a, b) > limit {
		return nil, 0, 0, false
	}
	i, j := a, b
	for i > 0 && r[i-1] != '\n' {
		i--
	}
	for j < len(r) && r[j] != '\n' {
		j++
	}
	for width(i, j) > limit {
		if width(i, a) >= width(b, j) {
			i++
		} else {
			j--
		}
	}
	return utf16.Encode(r[i:j]), width(i, a), width(a, b), true
}

func TestReconvertMatchesFullLine(t *testing.T) {
	rng := rand.New(rand.NewPCG(101, 901))
	alphabet := []rune("abc中𐐷😀🎓\n\r\u0301")
	for range 2500 {
		line := make([]rune, 1+rng.IntN(66))
		for i := range line {
			line[i] = alphabet[rng.IntN(len(alphabet))]
		}
		value := string(line)
		if rng.IntN(5) == 0 {
			value += "\xff\xff"
		}
		a := rng.IntN(len(line)+6) - 2
		sel := text.Range{Start: a, End: a + rng.IntN(10) - 1}
		limit := rng.IntN(23) - 1
		units, start, n, ok := ReconvertContext(value, sel, limit)
		want, woff, wn, wok := referenceReconvert(value, sel, limit)
		if !slices.Equal(units, want) || start != woff || n != wn || ok != wok {
			t.Fatalf("%q %v limit=%d got %v/%d/%d/%t want %v/%d/%d/%t", value, sel, limit, units, start, n, ok, want, woff, wn, wok)
		}
	}
}

func BenchmarkReconvertLongLine(b *testing.B) {
	value := strings.Repeat("文😀ab", 1024)
	sel := text.Range{Start: 2048, End: 2052}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, n, ok := ReconvertContext(value, sel, 256); !ok || n != 5 {
			b.Fatal(n)
		}
	}
}
