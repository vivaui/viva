package ui_test

import (
	"strconv"
	"testing"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// MaxLength cuts what is typed beyond the cap, and ShowCount shows how full the
// field is at its end.
func TestMaxLengthCapsTheFieldAndShowCountReportsIt(t *testing.T) {
	var name string
	d := openPage(t, func(c ui.C) {
		ui.TextField(c, &name, "Name", "", ui.MaxLength(5), ui.ShowCount())
	})
	d.click("Name")
	d.typeText("abcdefgh")
	if name != "abcde" {
		t.Fatalf("name = %q after typing eight runes into a field capped at five, want abcde", name)
	}
	d.repaint()
	found := false
	for _, text := range d.driver.Snapshot().Texts {
		if text.Value == "5/5" {
			found = true
		}
	}
	if !found {
		t.Fatal("the field does not show its count 5/5")
	}
}

// A field with no cap counts without a total, and one with no ShowCount shows no count.
func TestCountWithoutACapAndCapWithoutACount(t *testing.T) {
	var a, b string
	d := openPage(t, func(c ui.C) {
		ui.TextField(c, &a, "Title", "", ui.ShowCount())
		ui.TextField(c, &b, "Body", "", ui.MaxLength(3))
	})
	d.click("Title")
	d.typeText("hey")
	d.click("Body")
	d.typeText("abcdef")
	d.repaint()
	var counts []string
	for _, text := range d.driver.Snapshot().Texts {
		if text.Value == "3" || text.Value == "3/3" {
			counts = append(counts, text.Value)
		}
	}
	if len(counts) != 1 || counts[0] != "3" {
		t.Fatalf("counts shown = %v, want only the uncapped field's 3", counts)
	}
	if b != "abc" {
		t.Fatalf("body = %q, want abc", b)
	}
}

// A capped, counting field repaints without allocating: the count's words are made
// when the numbers change.
func TestCountedFieldRepaintsWithoutAllocating(t *testing.T) {
	name := "abc"
	d := openPage(t, func(c ui.C) {
		ui.TextField(c, &name, "Name", "", ui.MaxLength(10), ui.ShowCount())
	})
	d.repaint()
	d.repaint()
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}

// A TextArea shows its count under its text, as a TextField shows it at its end:
// inside the box, clear of every row, also when the rows scroll, and updated as
// the user types.
func TestTextAreaShowCountSitsUnderItsRows(t *testing.T) {
	notes := ""
	for line := 1; line <= 12; line++ {
		if line > 1 {
			notes += "\n"
		}
		notes += "line " + strconv.Itoa(line)
	}
	d := openPage(t, func(c ui.C) {
		ui.TextArea(c, &notes, "Notes", "", ui.MaxLength(200), ui.ShowCount()).Height(120)
	})
	// count is the row the count is painted on, and rows the box the text rows are
	// laid out and clipped in, which the platform's editor is also given.
	geometry := func() (count, box, rows gfx.Rect) {
		t.Helper()
		snapshot := d.driver.Snapshot()
		want := strconv.Itoa(utf8.RuneCountInString(notes)) + "/200"
		found := false
		for index, text := range snapshot.Texts {
			if text.Value == want && index < len(snapshot.TextWidths) {
				// A line is recorded from where it starts, with the box it was
				// placed in; what is drawn is its measured width from there.
				count, found = text.Bounds, true
				count.Width = snapshot.TextWidths[index]
			}
		}
		if !found {
			t.Fatalf("the text area does not show its count %s", want)
		}
		for index, hit := range snapshot.Hits {
			if hit.Label == "Notes" {
				box = hit.Bounds
				if text, ok := snapshot.HitTextAt(index); ok {
					rows = text.Bounds
				}
			}
		}
		return count, box, rows
	}
	check := func(when string) {
		t.Helper()
		count, box, rows := geometry()
		if count.X < box.X || count.Y < box.Y || count.X+count.Width > box.X+box.Width || count.Y+count.Height > box.Y+box.Height {
			t.Fatalf("%s: the count %+v is outside the text area %+v", when, count, box)
		}
		if rows.Height <= 0 || rows.Y+rows.Height > count.Y {
			t.Fatalf("%s: the rows %+v reach into the count's row %+v", when, rows, count)
		}
	}
	check("before typing")
	d.click("Notes")
	d.typeText("!")
	d.repaint()
	check("after typing")
}

// A counting TextArea repaints without allocating, as a counting TextField does.
func TestCountedTextAreaRepaintsWithoutAllocating(t *testing.T) {
	notes := "abc"
	d := openPage(t, func(c ui.C) {
		ui.TextArea(c, &notes, "Notes", "", ui.MaxLength(10), ui.ShowCount())
	})
	d.repaint()
	d.repaint()
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}
