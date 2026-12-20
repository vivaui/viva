package platform

import (
	"unicode/utf16"
	"unicode/utf8"

	"github.com/vivaui/viva/text"
)

// ReconvertContext is the text an input method reconverts (IMR_RECONVERTSTRING)
// or is fed as context (IMR_DOCUMENTFEED): the line of value around the
// selection as UTF-16 units, at most limit of them, and where the selection lies
// in it, in units. ok is false when there is no selection to reconvert or it
// does not fit in limit.
func ReconvertContext(value string, selection text.Range, limit int) (units []uint16, start, length int, ok bool) {
	if limit <= 0 || selection.End <= max(0, selection.Start) {
		return nil, 0, 0, false
	}
	a, b := text.ByteRange(value, selection)
	if a == b {
		return nil, 0, 0, false
	}
	selected := 0
	for _, r := range value[a:b] {
		selected += utf16.RuneLen(r)
		if selected > limit {
			return nil, 0, 0, false
		}
	}
	// No side of the selection can keep more than the remaining budget.
	// Stop at the first rune that crosses it. Any more distant runes
	// would be trimmed before the other side could fall below budget.
	budget := limit - selected
	first, last, before, after := a, b, 0, 0
	for first > 0 && before < budget {
		r, size := utf8.DecodeLastRuneInString(value[:first])
		if r == '\n' {
			break
		}
		first -= size
		before += utf16.RuneLen(r)
	}
	for last < len(value) && after < budget {
		r, size := utf8.DecodeRuneInString(value[last:])
		if r == '\n' {
			break
		}
		last += size
		after += utf16.RuneLen(r)
	}
	for before+after > budget {
		if before >= after {
			r, size := utf8.DecodeRuneInString(value[first:])
			first += size
			before -= utf16.RuneLen(r)
		} else {
			r, size := utf8.DecodeLastRuneInString(value[:last])
			last -= size
			after -= utf16.RuneLen(r)
		}
	}
	units = make([]uint16, 0, before+selected+after)
	for _, r := range value[first:last] {
		units = utf16.AppendRune(units, r)
	}
	return units, before, selected, true
}

// IME attributes of one unit of a composition string (ATTR_*).
const (
	imeAttrInput              = 0
	imeAttrTargetConverted    = 1
	imeAttrConverted          = 2
	imeAttrTargetNotConverted = 3
)

// CompositionTarget is the clause of a composition the input method is
// converting right now, the one drawn with the thick underline, as a range of
// runes of value. attrs holds one attribute per UTF-16 unit of value
// (GCS_COMPATTR). ok is false when no clause is the target, as while typing
// before any conversion.
func CompositionTarget(attrs []byte, value string) (target text.Range, ok bool) {
	unit, found := 0, false
	for index, r := range []rune(value) {
		width := utf16.RuneLen(r)
		inTarget := false
		if unit < len(attrs) {
			inTarget = attrs[unit] == imeAttrTargetConverted || attrs[unit] == imeAttrTargetNotConverted
		}
		unit += width
		if !inTarget {
			if found {
				return target, true
			}
			continue
		}
		if !found {
			target.Start, found = index, true
		}
		target.End = index + 1
	}
	return target, found
}
