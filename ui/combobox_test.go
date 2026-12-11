package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type zone struct {
	ID   int
	Name string
}

func (z zone) String() string { return z.Name }

var zones = []zone{{1, "Asia/Shanghai"}, {2, "Asia/Tokyo"}, {3, "Europe/Berlin"}, {4, "Europe/London"}, {5, "America/New_York"}}

type comboModel struct {
	zone    zone
	changes int
	saves   int
}

func (m *comboModel) page() {
	if ui.Shortcut(0, "f2") { // a plain key the field must keep
		m.saves++
	}
	ui.Column().Pad(16).Gap(8).Items(ui.Start).Children(func() {
		if ui.Combobox(&m.zone, zones, zone.String, "Time zone").Width(240).Changed() {
			m.changes++
		}
		ui.Button("After")
	})
}

// options lists the labels of the open list's rows.
func options(d *pageDriver) []string {
	var out []string
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleOption && !hit.IsLabel {
			out = append(out, hit.Label)
		}
	}
	return out
}

// Typing filters the choices, the arrows and Enter choose one, and the choice is
// written to the value, by type.
func TestComboboxFiltersAndChooses(t *testing.T) {
	m := &comboModel{}
	d := openPage(t, m.page)
	d.click("Time zone")
	d.typeText("europe")
	if got := options(d); len(got) != 2 || got[0] != "Europe/Berlin" || got[1] != "Europe/London" {
		t.Fatalf("typing europe lists %v", got)
	}
	d.key(gfx.KeyDown)
	d.key(gfx.KeyEnter)
	if m.zone != zones[3] || m.changes != 1 {
		t.Fatalf("chose %v, changes %d", m.zone, m.changes)
	}
	if len(options(d)) != 0 {
		t.Fatal("the list stayed open after a choice")
	}
	if hit := d.hit("Time zone"); hit.Value != "Europe/London" {
		t.Fatalf("the field shows %q", hit.Value)
	}
}

// While the list is open the field is painted in the list's layer and focus
// scope, in front of the backdrop that dismisses it: a press on the field is
// the field's, and the field keeps the focus the list's trap asks for.
func TestComboboxPressOnTheFieldOfAnOpenListIsTheFields(t *testing.T) {
	m := &comboModel{}
	d := openPage(t, m.page)
	d.click("Time zone")
	if got := options(d); len(got) != len(zones) {
		t.Fatalf("the first press listed %v", got)
	}
	field := d.hit("Time zone")
	if field.Role != gfx.RoleCombobox {
		t.Fatalf("the front-most part of the open field is a %v", field.Role)
	}
	if err := d.driver.Click(center(field.Bounds)); err != nil {
		t.Fatal(err)
	}
	if got := options(d); len(got) != len(zones) {
		t.Fatalf("a press on the field of an open list closed it: %v", got)
	}
	d.typeText("europe")
	if got := options(d); len(got) != 2 || got[0] != "Europe/Berlin" || got[1] != "Europe/London" {
		t.Fatalf("typing after the press lists %v", got)
	}
}

// A click chooses; Escape closes without choosing; the program's value is shown.
func TestComboboxClickEscapeAndProgram(t *testing.T) {
	m := &comboModel{zone: zones[0]}
	d := openPage(t, m.page)
	d.click("Time zone")
	if !d.page.Overlay() || len(options(d)) != len(zones) {
		t.Fatalf("overlay %v, rows %v", d.page.Overlay(), options(d))
	}
	d.click("Asia/Tokyo")
	if m.zone != zones[1] {
		t.Fatalf("a click chose %v", m.zone)
	}
	d.click("Time zone")
	d.typeText("ber")
	d.key(gfx.KeyEscape)
	if m.zone != zones[1] || len(options(d)) != 0 {
		t.Fatalf("Escape: zone %v, rows %v", m.zone, options(d))
	}
	m.zone = zones[4]
	d.repaint()
	if hit := d.hit("Time zone"); hit.Value != "America/New_York" || m.changes != 1 {
		t.Fatalf("the program's value: shown %q, changes %d", hit.Value, m.changes)
	}
}

// A plain key typed in the field is the field's, not a page Shortcut's.
func TestComboboxKeepsItsKeys(t *testing.T) {
	m := &comboModel{}
	d := openPage(t, m.page)
	d.click("Time zone")
	d.key(gfx.KeyEscape) // the list is closed: the overlay no longer holds the keys
	d.key(gfx.KeyF2)
	if m.saves != 0 {
		t.Fatal("F2 in the field acted as the page's Shortcut")
	}
}

func BenchmarkComboboxOpen(b *testing.B) {
	m := &comboModel{}
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, m.page)
	}
}

type groupModel struct {
	groups  []string
	group   string
	changes int
	created []string
}

func (m *groupModel) page() {
	ui.Column().Pad(16).Items(ui.Start).Children(func() {
		field := ui.Combobox(&m.group, m.groups, nil, "Group").Width(240).Clearable().Empty("No groups").Creatable("New group ")
		if field.Changed() {
			m.changes++
		}
		if name, ok := field.Created(); ok {
			m.created = append(m.created, name)
			m.groups = append(m.groups, name)
			m.group = name
		}
	})
}

// What is typed and no choice yet is offered as one: Created reports it, the
// application adds it, and the list does not then show it twice.
func TestComboboxCreates(t *testing.T) {
	m := &groupModel{groups: []string{"prod", "staging"}}
	d := openPage(t, m.page)
	d.click("Group")
	d.typeText("dev")
	if got := options(d); len(got) != 1 || got[0] != "New group dev" {
		t.Fatalf("typing a new name lists %v", got)
	}
	d.key(gfx.KeyEnter)
	d.repaint()
	if len(m.created) != 1 || m.created[0] != "dev" || m.group != "dev" {
		t.Fatalf("created %v, group %q", m.created, m.group)
	}
	d.click("Group")
	count := 0
	for _, label := range options(d) {
		if label == "dev" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("the created group shows %d times: %v", count, options(d))
	}
}

// Clear sets the value back to none.
func TestComboboxClear(t *testing.T) {
	m := &groupModel{groups: []string{"prod", "staging"}, group: "prod"}
	d := openPage(t, m.page)
	d.click("Clear Group")
	if m.group != "" || m.changes != 1 {
		t.Fatalf("clear: group %q, changes %d", m.group, m.changes)
	}
}

// A list with nothing to show says what Empty says.
func TestComboboxEmpty(t *testing.T) {
	chosen := zones[0]
	d := openPage(t, func() {
		ui.Combobox(&chosen, zones, zone.String, "Time zone").Width(240).Empty("No zone matches")
	})
	d.click("Time zone")
	d.typeText("mars")
	if len(options(d)) != 0 || !tooltipShown(d, "No zone matches") {
		t.Fatalf("rows %v, the empty text shown %v", options(d), tooltipShown(d, "No zone matches"))
	}
}

// A clearable Combobox paints without allocating once it is warm: the clear
// action's name is kept rather than joined in each paint.
func TestComboboxPaintsWithoutAllocating(t *testing.T) {
	choice := "beta"
	d := openPage(t, func() {
		ui.Combobox(&choice, []string{"alpha", "beta", "gamma"}, nil, "Choice").Clearable()
	})
	d.repaint()
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("a warm combobox paints with %v allocations, want 0", allocs)
	}
}

type hostChoice struct {
	ID                int
	Name, addr, group string
	blocked           bool
}

var hostChoices = []hostChoice{
	{1, "Production", "10.0.0.5", "Team/Prod", false},
	{2, "Staging", "10.0.1.9", "Team/Stage", false},
	{3, "Legacy", "10.0.2.1", "Old", true},
}

func hostModelPage(chosen *hostChoice) func() {
	return func() {
		ui.Column().Pad(16).Items(ui.Start).Children(func() {
			ui.Combobox(chosen, hostChoices, func(h hostChoice) string { return h.Name }, "Host").Width(320).
				Describe(func(i int) ui.ComboboxOption {
					h := hostChoices[i]
					return ui.ComboboxOption{Detail: h.addr, Search: h.group, Disabled: h.blocked}
				})
		})
	}
}

// A choice is found by its detail and by text it does not show, and a disabled choice stays in the
// list but cannot be chosen.
func TestComboboxDescribeSearchesDetailAndSearchTextAndKeepsDisabledVisible(t *testing.T) {
	var chosen hostChoice
	d := openPage(t, hostModelPage(&chosen))
	d.click("Host")
	d.typeText("10.0.1")
	if got := options(d); len(got) != 1 || got[0] != "Staging" {
		t.Fatalf("a search by address lists %v", got)
	}
	for range 6 {
		d.key(gfx.KeyBackspace)
	}
	d.typeText("old")
	if got := options(d); len(got) != 1 || got[0] != "Legacy" {
		t.Fatalf("a search by hidden group text lists %v", got)
	}
	d.click("Legacy")
	if chosen.Name != "" {
		t.Fatalf("a disabled choice was chosen: %v", chosen)
	}
	d.key(gfx.KeyDown)
	d.key(gfx.KeyEnter)
	if chosen.Name != "" {
		t.Fatalf("Enter chose a disabled choice: %v", chosen)
	}
	for range 3 {
		d.key(gfx.KeyBackspace)
	}
	d.typeText("team/prod")
	d.click("Production")
	if chosen.ID != 1 {
		t.Fatalf("chose %v", chosen)
	}
}

func TestComboboxDescribeShowsTheChosenDetail(t *testing.T) {
	chosen := hostChoices[0]
	d := openPage(t, hostModelPage(&chosen))
	found := false
	for _, text := range d.driver.Snapshot().Texts {
		found = found || text.Value == "10.0.0.5"
	}
	if !found {
		t.Fatal("the field does not show the chosen option's detail")
	}
}

// An option can reserve room at either end of its row and paint it, and paint its own text.
func TestComboboxOptionPaintsLeadingTrailingAndContent(t *testing.T) {
	var chosen hostChoice
	leading, trailing, content := 0, 0, 0
	dot := ui.ComboboxPaint{Width: 10, Paint: func(*gfx.Canvas, gfx.Rect, ui.Theme) { leading++ }}
	tag := ui.ComboboxPaint{Width: 30, Paint: func(*gfx.Canvas, gfx.Rect, ui.Theme) { trailing++ }}
	own := ui.ComboboxPaint{Width: 80, Paint: func(*gfx.Canvas, gfx.Rect, ui.Theme) { content++ }}
	d := openPage(t, func() {
		ui.Column().Pad(16).Items(ui.Start).Children(func() {
			ui.Combobox(&chosen, hostChoices, func(h hostChoice) string { return h.Name }, "Host").Width(320).
				Describe(func(i int) ui.ComboboxOption {
					o := ui.ComboboxOption{Detail: hostChoices[i].addr, Leading: dot, Trailing: tag}
					if i == 1 {
						o.Content = own
					}
					return o
				})
		})
	})
	d.click("Host")
	// Three rows have a dot and a tag; only the second paints its own text. The list is
	// painted in more than one pass, so compare the counts with each other.
	if content == 0 || leading != 3*content || trailing != 3*content {
		t.Fatalf("painted leading %d, trailing %d, content %d; want 3, 3, 1 times the passes", leading, trailing, content)
	}
	d.click("Production")
	if chosen.ID != 1 {
		t.Fatalf("a press on an option with slots chose %v", chosen)
	}
}
