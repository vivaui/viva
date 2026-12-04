package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestPageAccordionOpensOneRowAtATime(t *testing.T) {
	state := ui.NewAccordionState(2)
	d := openPage(t, func(c ui.C) {
		ui.Accordion(c, state, []ui.AccordionItem{
			{Title: "Shipping", Content: func() { ui.Button(c, "Shipping details") }},
			{Title: "Returns", Content: func() { ui.Button(c, "Return details") }},
		})
	})
	if hit := d.hit("Shipping"); hit.Expanded || !hit.Expandable {
		t.Fatalf("closed header expanded=%v expandable=%v", hit.Expanded, hit.Expandable)
	}
	d.click("Shipping")
	if !state.Open[0] {
		t.Fatal("clicking Shipping did not open it")
	}
	if hit := d.hit("Shipping"); !hit.Expanded {
		t.Fatal("the open header does not report itself expanded")
	}
	if !d.has("Shipping details") {
		t.Fatal("open content was not declared")
	}
	d.click("Returns")
	if state.Open[0] || !state.Open[1] {
		t.Fatalf("open = %v, want only Returns", state.Open)
	}
	if d.has("Shipping details") || !d.has("Return details") {
		t.Fatal("switching rows did not switch the content")
	}
}

func TestPageAccordionMultipleKeepsBothOpen(t *testing.T) {
	state := ui.NewAccordionState(2)
	state.Multiple = true
	d := openPage(t, func(c ui.C) {
		ui.Accordion(c, state, []ui.AccordionItem{
			{Title: "Shipping", Content: func() { ui.Button(c, "Shipping details") }},
			{Title: "Returns", Content: func() { ui.Button(c, "Return details") }},
		})
	})
	d.click("Shipping")
	d.click("Returns")
	if !state.Open[0] || !state.Open[1] {
		t.Fatalf("open = %v, want both rows", state.Open)
	}
	d.click("Shipping")
	if state.Open[0] || !state.Open[1] {
		t.Fatalf("open = %v, want only Returns after closing Shipping", state.Open)
	}
}

func TestPageCollapsibleFlipsItsValue(t *testing.T) {
	state := ui.CollapsibleState{}
	d := openPage(t, func(c ui.C) {
		ui.Collapsible(c, &state, "Advanced", func() {
			ui.Button(c, "Advanced settings")
		})
	})
	hit := d.hit("Advanced")
	if hit.Role != gfx.RoleButton || hit.Expanded || !hit.Expandable {
		t.Fatalf("header = %+v, want a collapsed disclosure button", hit)
	}
	d.click("Advanced")
	if !state.Open || !d.has("Advanced settings") {
		t.Fatal("clicking the header did not open the content")
	}
	d.click("Advanced")
	if state.Open || d.has("Advanced settings") {
		t.Fatal("the second click did not close the content")
	}
}

func TestPageAccordionDisabledStaysInert(t *testing.T) {
	state := ui.NewAccordionState(1)
	state.Disabled = true
	d := openPage(t, func(c ui.C) {
		ui.Accordion(c, state, []ui.AccordionItem{
			{Title: "Shipping", Content: func() { ui.Button(c, "Shipping details") }},
		})
	})
	if hit := d.hit("Shipping"); !hit.Disabled {
		t.Fatal("the disabled accordion header is not disabled")
	}
	d.click("Shipping")
	if state.Open[0] || d.has("Shipping details") {
		t.Fatal("a disabled accordion opened")
	}
}

func BenchmarkPageAccordion(b *testing.B) {
	state := ui.NewAccordionState(3)
	state.Open[0] = true
	items := []ui.AccordionItem{
		{Title: "Shipping", Content: func() {}},
		{Title: "Returns", Content: func() {}},
		{Title: "Warranty", Content: func() {}},
	}
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, func(c ui.C) {
			ui.Accordion(c, state, items)
		})
	}
}

func TestPageAccordionPanelOpensOneRowAndSkipsDisabledRows(t *testing.T) {
	state := ui.NewAccordionState(3)
	state.Style = ui.AccordionPanel
	d := openPage(t, func(c ui.C) {
		ui.Accordion(c, state, []ui.AccordionItem{
			{Title: "Company", Content: func() { ui.Button(c, "Company details") }},
			{Title: "Introduce", Disabled: true, Content: func() { ui.Button(c, "Introduce details") }},
			{Title: "Technology", Extra: "more", Content: func() { ui.Button(c, "Technology details") }},
		})
	})
	settle := func() {
		t.Helper()
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
	}
	d.click("Company")
	settle()
	if !state.Open[0] || !d.has("Company details") {
		t.Fatalf("open = %v, clicking the first header did not open it", state.Open)
	}
	d.click("Introduce")
	settle()
	if state.Open[1] || d.has("Introduce details") {
		t.Fatal("a disabled row opened")
	}
	d.click("Technology")
	settle()
	if state.Open[0] || !state.Open[2] || d.has("Company details") || !d.has("Technology details") {
		t.Fatalf("open = %v, want only Technology", state.Open)
	}
}

// An opening panel grows over time instead of appearing: it is taller than closed and
// shorter than open while the motion runs, and reaches the open height when it ends.
func TestPageAccordionPanelOpensWithMotion(t *testing.T) {
	state := ui.NewAccordionState(1)
	state.Style = ui.AccordionPanel
	var root ui.Box
	d := openPage(t, func(c ui.C) {
		root = ui.Accordion(c, state, []ui.AccordionItem{{Title: "Company", Content: func() { ui.Text(c, "Company details").Height(60) }}})
	})
	closed := root.Rect().Height
	d.click("Company")
	if err := d.driver.Advance(40 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	partly := root.Rect().Height
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	open := root.Rect().Height
	if !(closed < partly && partly < open) {
		t.Fatalf("heights closed %v, partly open %v, open %v: want them to grow", closed, partly, open)
	}
}
