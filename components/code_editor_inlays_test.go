package components

import (
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestHintsTakeRoomBeforeTheirOffset(t *testing.T) {
	var editor CodeEditor
	value := "values (1, 'b')"
	editor.wanted = []CodeEditorInlay{{Offset: 8, Label: "id"}, {Offset: 11, Label: "名"}}
	editor.fitWithRepresentations(value, 80, false, 4, nil, nil)
	row := editor.rows[0]
	if got, want := editor.rowText(row), "values (id 1, 名 'b')"; got != want {
		t.Fatalf("the row is drawn as %q, want %q", got, want)
	}
	// "id " takes three cells, the wide name and its gap three too.
	for offset, want := range map[int]int{7: 7, 8: 11, 9: 12, 11: 17, len(value): 21} {
		if got := editor.columnOf(row, offset); got != want {
			t.Errorf("offset %d is in column %d, want %d", offset, got, want)
		}
	}
	for column, want := range map[float32]int{8.2: 8, 10.9: 8, 11.8: 9, 14.5: 11} {
		if got := editor.offsetAtColumn(row, column); got != want {
			t.Errorf("column %v is offset %d, want %d", column, got, want)
		}
	}
	if row.cells != 21 {
		t.Errorf("the row is %d cells", row.cells)
	}
	var spec gridRunSpec
	spec.tabWidth, spec.lastColumn, spec.inlays, spec.inlayColor = 4, 100, editor.inlays, gfx.RGB(9, 0, 0)
	spec.selectionStart, spec.selectionEnd = -1, -1
	runs, from, to, _, end := gridRuns(nil, value, &spec)
	bytes := 0
	for _, run := range runs {
		bytes += int(run.Bytes)
	}
	if to-from != len(editor.rowText(row)) || bytes != to-from || end != 21 {
		t.Errorf("the runs draw bytes %d:%d in %d and end at column %d", from, to, bytes, end)
	}
}

func TestHintsMoveWithTheTextWhenOnlyALineChanges(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	// Hints before every digit, as an application finds them again after each edit.
	find := func(value string) (inlays []CodeEditorInlay) {
		for at := range len(value) {
			if value[at] >= '0' && value[at] <= '9' {
				inlays = append(inlays, CodeEditorInlay{Offset: at, Label: "n" + value[at:at+1]})
			}
		}
		return inlays
	}
	pieces := []string{"a", "1", " ", "\n", "汉", "22", "word "}
	for _, wrap := range []bool{false, true} {
		var live CodeEditor
		value := "one 1\ntwo 2\nthree 3"
		for step := range 2000 {
			start := random.Intn(len(value) + 1)
			for start < len(value) && value[start]&0xc0 == 0x80 {
				start++
			}
			end := min(start+random.Intn(6), len(value))
			for end < len(value) && value[end]&0xc0 == 0x80 {
				end++
			}
			var insert strings.Builder
			for range random.Intn(4) {
				insert.WriteString(pieces[random.Intn(len(pieces))])
			}
			value = value[:start] + insert.String() + value[end:]
			live.wanted = find(value)
			live.fitWithRepresentations(value, 9, wrap, 4, nil, nil)
			var fresh CodeEditor
			fresh.wanted = find(value)
			fresh.fitWithRepresentations(value, 9, wrap, 4, nil, nil)
			same := len(live.rows) == len(fresh.rows) && live.widest == fresh.widest && slices.Equal(live.inlays, fresh.inlays)
			for i := 0; same && i < len(fresh.rows); i++ {
				got, want := live.rows[i], fresh.rows[i]
				same = got.start == want.start && got.cells == want.cells && live.rowText(got) == fresh.rowText(want)
			}
			if !same {
				t.Fatalf("wrap=%v step %d: %q is not laid out as from nothing", wrap, step, value)
			}
			if len(value) > 400 {
				value = value[:0]
			}
		}
	}
}

func TestTheBookmarkLaneTellsItsLines(t *testing.T) {
	var editor CodeEditor
	editor.fitWithRepresentations("a\nb\nc", 80, false, 4, nil, nil)
	editor.painted, editor.content, editor.lineHeight = true, gfx.Rect{X: 50, Y: 10, Width: 200, Height: 100}, 20
	editor.bookmarkX, editor.bookmarkWidth = 20, 14
	for point, want := range map[gfx.Point]int{{X: 25, Y: 10}: 0, {X: 33, Y: 55}: 2, {X: 34, Y: 15}: -1, {X: 25, Y: 75}: -1, {X: 25, Y: 5}: -1} {
		line, ok := editor.BookmarkLineAt(point)
		if !ok {
			line = -1
		}
		if line != want {
			t.Errorf("%v is on line %d, want %d", point, line, want)
		}
	}
}
