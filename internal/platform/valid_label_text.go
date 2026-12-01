package platform

import (
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
)

// ValidLabelText returns the text a label gives a platform text layer, which decodes
// it as UTF-8 and fails the whole label on a byte it cannot decode. A
// file name stored in another encoding on a remote host is such text. Each
// invalid byte becomes U+FFFD, as the platform text systems substitute it, so
// the label still draws and the rest of the window keeps updating.
//
// runBytes is the byte count of each run in the returned text, because a
// replacement changes the length of the bytes it stands for. It is nil when
// the text was already valid, and then the runs keep their own counts.
func ValidLabelText(value string, runs []gfx.TextRun) (string, []int32) {
	if utf8.ValidString(value) {
		return value, nil
	}
	// bounds holds the end of each run in value, clamped to its length, so the
	// runs cover value in order and never past it.
	bounds := make([]int, len(runs))
	end := 0
	for index, run := range runs {
		end = min(end+int(max(run.Bytes, 0)), len(value))
		bounds[index] = end
	}
	ends := make([]int, len(runs))
	out := make([]byte, 0, len(value)+len(runs))
	next := 0
	for position := 0; position < len(value); {
		for next < len(runs) && bounds[next] <= position {
			ends[next] = len(out)
			next++
		}
		decoded, size := utf8.DecodeRuneInString(value[position:])
		if decoded == utf8.RuneError && size == 1 {
			out = utf8.AppendRune(out, utf8.RuneError)
		} else {
			out = append(out, value[position:position+size]...)
		}
		position += size
	}
	for ; next < len(runs); next++ {
		ends[next] = len(out)
	}
	counts := make([]int32, len(runs))
	previous := 0
	for index, at := range ends {
		counts[index] = int32(at - previous)
		previous = at
	}
	return string(out), counts
}
