package ui_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
)

const (
	focusA = 1
	focusB = 2
)

type focusModel struct {
	focus int
	showB bool
	seen  int
}

func (m *focusModel) View() {
	ui.Column().Fill().Children(func() {
		ui.FocusBind(ui.Button("A"), &m.focus, focusA)
		if m.showB {
			ui.FocusBind(ui.Button("B"), &m.focus, focusB)
		}
		m.seen = ui.FocusedValue(&m.focus)
	})
}

func focusSettled(d *pageDriver, Want string) bool {
	for range 4 {
		if d.Focused() == Want {
			return true
		}
		d.repaint()
	}
	return d.Focused() == Want
}

func TestFocusBindRequestsAndWritesBack(t *testing.T) {
	m := &focusModel{focus: focusB, showB: true}
	d := openPage(t, m.View)
	if !focusSettled(d, "B") {
		t.Fatalf("focus = %q, want B", d.Focused())
	}
	d.repaint() // the paint after the one that requested the focus
	if m.seen != focusB {
		t.Fatalf("FocusedValue = %d, want %d", m.seen, focusB)
	}
	d.click("A")
	d.repaint()
	if d.Focused() != "A" {
		t.Fatalf("focus after clicking A = %q", d.Focused())
	}
	if m.focus != focusA {
		t.Fatalf("the field = %d after the user focused A, want %d", m.focus, focusA)
	}
	if m.seen != focusA {
		t.Fatalf("FocusedValue = %d, want %d", m.seen, focusA)
	}
	m.focus = focusB
	if !focusSettled(d, "B") {
		t.Fatalf("focus after setting the field to B = %q", d.Focused())
	}
}

func TestFocusBindWaitsForAHiddenElement(t *testing.T) {
	m := &focusModel{focus: focusB, showB: false}
	d := openPage(t, m.View)
	d.repaint()
	if d.Focused() == "B" {
		t.Fatal("B is focused while hidden")
	}
	m.showB = true
	if !focusSettled(d, "B") {
		t.Fatalf("focus after B appeared = %q", d.Focused())
	}
}

func TestFocusBindAsksAgainWhenTheElementComesBack(t *testing.T) {
	m := &focusModel{focus: focusB, showB: true}
	d := openPage(t, m.View)
	if !focusSettled(d, "B") {
		t.Fatalf("focus = %q, want B", d.Focused())
	}
	m.showB = false
	d.repaint()
	m.showB = true
	if !focusSettled(d, "B") {
		t.Fatalf("focus after B came back = %q", d.Focused())
	}
}

func TestFocusBindNeedsAnIdentity(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "identity") {
			t.Fatalf("recover() = %v, want an identity panic", r)
		}
	}()
	var focus int
	page := ui.NewPage(ui.PageConfig{})
	drawPage(page, benchCanvas(), func() {
		ui.FocusBind(ui.Slot().Size(10, 10), &focus, 1)
	})
}

func TestFocusBindInAMemoRetainsRequestsAndFeedback(t *testing.T) {
	m := &focusModel{focus: focusB, showB: true}
	d := openPage(t, func() {
		ui.MemoOn(m.showB, func() { m.View() })
	})
	if !focusSettled(d, "B") {
		t.Fatal("a retained focus binding did not apply its initial request")
	}
	d.click("A")
	d.repaint()
	if m.focus != focusA || d.Focused() != "A" {
		t.Fatal("a retained binding did not follow the user's focus")
	}
	m.focus = focusB
	if !focusSettled(d, "B") {
		t.Fatal("a retained binding did not apply a programmatic request")
	}
	m.showB = false
	d.repaint()
	m.showB = true
	if !focusSettled(d, "B") {
		t.Fatal("a retained binding did not focus its remounted target")
	}
}

func TestFocusBindSteadyPaintAllocatesNothing(t *testing.T) {
	m := &focusModel{focus: focusB, showB: true}
	page := ui.NewPage(ui.PageConfig{View: m.View})
	canvas := benchCanvas()
	for range 3 {
		drawPage(page, canvas, m.View)
	}
	if allocs := testing.AllocsPerRun(30, func() { drawPage(page, canvas, m.View) }); allocs != 0 {
		t.Fatalf("a steady focus-bound page allocates %v times", allocs)
	}
}
