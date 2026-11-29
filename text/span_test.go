package text

import (
	"strings"
	"testing"
	"unicode/utf8"
)

var spanValues = []string{
	"", "a", "alpha beta_two 中文测试\ngamma delta", "é 👩‍💻 🇨🇳🇺🇸", "host.example.com:22\n\n\nx",
	"tail\n", "\n", "ab\xff\xfecd", "\x80x", "a\r\nb",
}

// checkSpans compares the byte spans at every rune start of value with the
// rune ranges, which count from the start of the text.
func checkSpans(t testing.TB, value string) {
	t.Helper()
	index := 0
	for at := range value {
		for _, tc := range []struct {
			name  string
			span  func(string, int) (int, int)
			rng   func(string, int) Range
			label string
		}{{"WordSpan", WordSpan, WordRange, "word"}, {"LineSpan", LineSpan, LineRange, "line"}} {
			start, end := tc.span(value, at)
			want := tc.rng(value, index)
			gotStart, gotEnd := utf8.RuneCountInString(value[:start]), utf8.RuneCountInString(value[:end])
			if utf8.ValidString(value) && (gotStart != want.Start || gotEnd != want.End) {
				t.Fatalf("%s(%q, %d) = [%d,%d) in runes, %s range is %+v", tc.name, value, at, gotStart, gotEnd, tc.label, want)
			}
			if start > at || end <= at && at < len(value) || end > len(value) {
				t.Fatalf("%s(%q, %d) = [%d,%d) does not hold the offset", tc.name, value, at, start, end)
			}
		}
		index++
	}
}

func TestSpansAgreeWithRanges(t *testing.T) {
	for _, value := range spanValues {
		checkSpans(t, value)
	}
}

func TestSpansClampTheOffset(t *testing.T) {
	value := "héllo wörld"
	last := strings.LastIndex(value, "d")
	for _, at := range []int{-5, len(value), len(value) + 9} {
		start, end := WordSpan(value, at)
		if want := strings.Index(value, "wörld"); at < 0 && start != 0 || at >= len(value) && (start != want || end != len(value)) {
			t.Fatalf("WordSpan(%q, %d) = [%d,%d), last rune at %d", value, at, start, end, last)
		}
	}
	// An offset inside a rune is the rune's start.
	inside := strings.Index(value, "é") + 1
	if a, b := WordSpan(value, inside); a != 0 || b != len("héllo") {
		t.Fatalf("WordSpan inside a rune = [%d,%d)", a, b)
	}
	if a, b := WordSpan("", 3); a != 0 || b != 0 {
		t.Fatalf("WordSpan of nothing = [%d,%d)", a, b)
	}
}

func FuzzSpansAgreeWithRanges(f *testing.F) {
	for _, value := range spanValues {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if len(value) > 256 {
			return
		}
		checkSpans(t, value)
	})
}

// A span costs what the word costs, not what the text does.
func BenchmarkWordSpanLongText(b *testing.B) {
	value := strings.Repeat("alpha beta_two gamma delta\n", 4096)
	at := len(value) - 8
	b.ReportAllocs()
	for b.Loop() {
		WordSpan(value, at)
		LineSpan(value, at)
	}
}
