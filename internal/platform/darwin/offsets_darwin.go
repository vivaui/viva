package darwin

import (
	"encoding/binary"
	"unicode/utf8"

	"github.com/vivaui/viva/text"
)

// nativeOffsets translates all four endpoints in one walk, even when the
// selection is reversed or starts inside the marked range. Equal endpoints
// (a caret) share the same offset.
func nativeOffsets(value string, selection, marked text.Range) (int, int, int, int) {
	points := [4]int{selection.Start, selection.End, marked.Start, marked.End}
	order := [4]int{0, 1, 2, 3}
	for i := 1; i < len(order); i++ {
		for j := i; j > 0 && points[order[j]] < points[order[j-1]]; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	index, units := 0, 0
	for _, i := range order {
		target := points[i]
		for index < target && len(value) > 0 {
			if value[0] < utf8.RuneSelf {
				// Every byte of an ASCII word is one rune and one UTF-16 unit.
				if target-index >= 8 && len(value) >= 8 && binary.LittleEndian.Uint64([]byte(value[:8]))&0x8080808080808080 == 0 {
					value = value[8:]
					index += 8
					units += 8
					continue
				}
				value = value[1:]
			} else {
				r, n := utf8.DecodeRuneInString(value)
				if r > 0xffff {
					units++
				}
				value = value[n:]
			}
			index++
			units++
		}
		points[i] = units
	}
	return points[0], points[1], points[2], points[3]
}

// Start at the editor checkpoint when all nonzero endpoints follow it.
// An unmarked range stays at zero, regardless of the caret's position.
func inputOffsets(s TextState) (int, int, int, int) {
	at, offset, units := s.Position()
	sel, marked := s.Selection, s.Composition
	if at == 0 || sel.Start < at || sel.End < at || marked != (text.Range{}) && (marked.Start < at || marked.End < at) {
		return nativeOffsets(s.Value, sel, marked)
	}
	a, b, c, d := nativeOffsets(s.Value[offset:], text.Range{Start: sel.Start - at, End: sel.End - at}, text.Range{Start: marked.Start - at, End: marked.End - at})
	if marked == (text.Range{}) {
		return a + units, b + units, 0, 0
	}
	return a + units, b + units, c + units, d + units
}
