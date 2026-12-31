package linux

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/internal/grapheme"
)

// lineOffsets fills line's grapheme offsets as tablesLocked does.
func lineOffsets(line *shapedLine, value string) {
	line.offsets = append(line.offsets[:0], 0)
	for at := 0; at < len(value); {
		at = grapheme.Next(value, at)
		line.offsets = append(line.offsets, int32(at))
	}
}

// The tables a left-to-right line reads from one walk over its clusters are the
// ones asking Pango for each character gives.
func TestClusterTablesMatchPangoSearch(t *testing.T) {
	engine := newTestEngine(t)
	corpus := []string{
		"a", " ", "Hello, wide world  ", "office fluffy affinity ﬁ", "office affine ffi", "ffi", "fi", "ffl office", "AVATAR To. Ty", "tab\there",
		"é ǟ ñ", "👩‍👩‍👧‍👦 🇨🇳 👍🏽 😀", "中文输入法，混排 English 与数字 42。", "かな漢字カタカナ", "한국어 문장",
		"हिन्दी क्षत्रिय", "ภาษาไทยน้ำ", "नमस्ते world 😀 中", "\u200bzero\u200dwidth\ufeff",
		strings.Repeat("The quick brown fox, 0123. ", 200),
	}
	for _, value := range corpus {
		for _, size := range []float32{12, 14, 17.5} {
			for _, weight := range []float32{400, 700} {
				engine.mu.Lock()
				line, err := engine.lineStyleLocked(value, size, weight, false)
				if err != nil {
					engine.mu.Unlock()
					t.Fatal(err)
				}
				walked, searched := &shapedLine{layout: line.layout}, &shapedLine{layout: line.layout}
				lineOffsets(walked, value)
				lineOffsets(searched, value)
				ok := engine.clusterTablesLocked(walked, value)
				engine.searchTablesLocked(searched, value)
				engine.mu.Unlock()
				if !ok {
					t.Fatalf("%.30q at %g/%g: a left-to-right line was left to the search", value, size, weight)
				}
				for i := range searched.carets {
					if math.Abs(float64(walked.carets[i]-searched.carets[i])) > 1e-3 {
						t.Fatalf("%.30q at %g/%g: caret %d at %v, Pango says %v", value, size, weight, i, walked.carets[i], searched.carets[i])
					}
				}
				for i := range searched.edges {
					w, s := walked.edges[i], searched.edges[i]
					if math.Abs(float64(w.leading-s.leading)) > 1e-3 || math.Abs(float64(w.trailing-s.trailing)) > 1e-3 {
						t.Fatalf("%.30q at %g/%g: character %d spans %v, Pango says %v", value, size, weight, i, w, s)
					}
				}
				if len(walked.carets) != len(searched.carets) || len(walked.edges) != len(searched.edges) || walked.hasRTL != searched.hasRTL {
					t.Fatalf("%.30q: %d/%d carets, %d/%d edges, rtl %v/%v", value, len(walked.carets), len(searched.carets), len(walked.edges), len(searched.edges), walked.hasRTL, searched.hasRTL)
				}
			}
		}
	}
	for _, value := range []string{"مرحبا", "abc שלום def", "\xff bad"} {
		engine.mu.Lock()
		line, err := engine.lineStyleLocked(value, 14, 400, false)
		walked := &shapedLine{layout: line.layout}
		lineOffsets(walked, value)
		ok := err == nil && engine.clusterTablesLocked(walked, value)
		engine.mu.Unlock()
		if ok {
			t.Fatalf("%q was walked, not searched", value)
		}
	}
}

// A line's tables, built once each time it is edited: what typing in it costs.
func BenchmarkLineTables(b *testing.B) {
	engine, err := newTextEngine()
	if err != nil {
		b.Skip(err)
	}
	for _, n := range []int{100, 1000, 5000, 10000} {
		value := strings.Repeat("Hello wide world ", n/17+1)[:n]
		engine.mu.Lock()
		line, err := engine.lineStyleLocked(value, 14, 400, false)
		engine.mu.Unlock()
		if err != nil {
			b.Fatal(err)
		}
		for _, way := range []string{"walk", "search"} {
			b.Run(fmt.Sprintf("%s/%d", way, n), func(b *testing.B) {
				engine.mu.Lock()
				defer engine.mu.Unlock()
				for b.Loop() {
					lineOffsets(line, value)
					if way == "walk" {
						engine.clusterTablesLocked(line, value)
					} else {
						engine.searchTablesLocked(line, value)
					}
				}
			})
		}
	}
}
