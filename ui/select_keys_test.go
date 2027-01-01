package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// selectPage opens a page with one Select and puts the keyboard on its trigger,
// as Tab does.
func selectPage(t *testing.T, Size *string) *pageDriver {
	t.Helper()
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() {
			ui.Select(Size, []string{"S", "M", "L"}, nil).Placeholder("Size")
		})
	})
	d.key(gfx.KeyTab)
	if got := d.Focused(); got != "Size" {
		t.Fatalf("Tab focused %q, want the select's trigger", got)
	}
	return d
}

// A Select is usable from the keyboard: Enter opens its list on the first option,
// the arrows move, Enter chooses, and the trigger takes the focus back.
func TestSelectOpensAndChoosesFromTheKeyboard(t *testing.T) {
	size := ""
	d := selectPage(t, &size)
	d.key(gfx.KeyEnter)
	if got := d.Focused(); got != "S" {
		t.Fatalf("Enter opened the list on %q, want the first option", got)
	}
	d.key(gfx.KeyDown)
	if got := d.Focused(); got != "M" {
		t.Fatalf("Down focused %q", got)
	}
	d.key(gfx.KeyEnter)
	if size != "M" {
		t.Fatalf("Enter chose %q", size)
	}
	if d.has("S") {
		t.Fatal("the list stayed open after a keyboard choice")
	}
	if got := d.Focused(); got != "Size" {
		t.Fatalf("the focus went to %q, want the trigger", got)
	}
}

// Up on the closed trigger opens on the last option, as a select does.
func TestSelectArrowUpFromTheTriggerStartsAtTheLastOption(t *testing.T) {
	size := ""
	d := selectPage(t, &size)
	d.key(gfx.KeyUp)
	if got := d.Focused(); got != "L" {
		t.Fatalf("Up focused %q, want the last option", got)
	}
	d.key(gfx.KeyEnter)
	if size != "L" {
		t.Fatalf("Enter chose %q", size)
	}
}

// Escape closes the list and leaves the value alone.
func TestSelectEscapeClosesTheListFromTheKeyboard(t *testing.T) {
	size := "S"
	d := selectPage(t, &size)
	d.key(gfx.KeyEnter)
	d.key(gfx.KeyEscape)
	if size != "S" {
		t.Fatalf("Escape changed the value to %q", size)
	}
	if d.has("M") {
		t.Fatal("Escape left the list open")
	}
	if got := d.Focused(); got != "Size" {
		t.Fatalf("Escape left the focus on %q, want the trigger", got)
	}
}

// A Select given WithID names the trigger with the application's identity, so a row's words
// can be its label and the click still opens and chooses.
func TestSelectWithIDNamesTheTrigger(t *testing.T) {
	size := ""
	var trigger gfx.ID
	d := openPage(t, func() {
		if trigger.IsZero() {
			trigger = ui.ID()
		}
		ui.Select(&size, []string{"S", "M"}, nil, ui.WithID(trigger)).Label("Size")
	})
	if hit := d.hit("Size"); hit.ID != trigger {
		t.Fatalf("the trigger's hit is %v, want %v", hit.ID, trigger)
	}
	d.click("Size")
	if !d.has("S") {
		t.Fatal("a click on the named trigger did not open the list")
	}
	d.click("M")
	if size != "M" {
		t.Fatalf("chose %q", size)
	}
}

// A list opened with the pointer takes the keys too: it starts on the chosen option, or
// on the first that can be chosen.
func TestSelectOpenedWithThePointerTakesTheKeys(t *testing.T) {
	for _, test := range []struct{ size, focused, down string }{{"", "S", "M"}, {"M", "M", "L"}} {
		size := test.size
		d := openPage(t, func() {
			ui.Column().Pad(16).Children(func() {
				ui.Select(&size, []string{"S", "M", "L"}, nil).Label("Size")
			})
		})
		d.click("Size")
		if got := d.Focused(); got != test.focused {
			t.Errorf("%q: the press opened the list on %q, want %q", test.size, got, test.focused)
		}
		d.key(gfx.KeyDown)
		if got := d.Focused(); got != test.down {
			t.Errorf("%q: Down focused %q, want %q", test.size, got, test.down)
		}
		d.key(gfx.KeyEnter)
		if size != test.down || d.has("S") {
			t.Errorf("%q: Enter chose %q, list open: %v", test.size, size, d.has("S"))
		}
		if got := d.Focused(); got != "Size" {
			t.Errorf("%q: the focus went to %q, want the trigger", test.size, got)
		}
	}
}

// The focus does not go to an option that cannot be chosen.
func TestSelectOpenedWithThePointerSkipsDisabledOptions(t *testing.T) {
	size := "S"
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() {
			ui.Select(&size, []string{"S", "M", "L"}, nil).Label("Size").DisabledOptions([]bool{true, false, false})
		})
	})
	d.click("Size")
	if got := d.Focused(); got != "M" {
		t.Errorf("the press opened the list on %q, want the first option that can be chosen", got)
	}
	d.key(gfx.KeyEscape)
	if size != "S" || d.has("M") || d.Focused() != "Size" {
		t.Errorf("Escape: value %q, list open: %v, focus on %q", size, d.has("M"), d.Focused())
	}
}
