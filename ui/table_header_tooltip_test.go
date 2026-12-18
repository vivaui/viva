package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/ui"
)

// A table whose columns carry HeaderTooltips shows each column's hint as a
// tooltip while the pointer rests on that column's heading: a data grid says what
// a column HOLDS, which the title alone cannot.
func TestTableHeaderTooltipsShowOnHeading(t *testing.T) {
	var state ui.TableState
	d := openPage(t, func() {
		ui.Table(&state, ui.TableSpec{
			Source:         wholeRows{},
			Columns:        titledColumns(nil, []string{"Host", "Port"}, []bool{true, true}),
			HeaderTooltips: []string{"the server name", "the TCP port"},
		}).Width(400).Height(200)
	})
	d.rest("Host", 2*time.Second)
	if got := textTooltip(d); got != "the server name" {
		t.Fatalf("tooltip over the Host heading = %q, want %q", got, "the server name")
	}
	d.rest("Port", 2*time.Second)
	if got := textTooltip(d); got != "the TCP port" {
		t.Fatalf("tooltip over the Port heading = %q, want %q", got, "the TCP port")
	}
}

// A table without HeaderTooltips shows no tooltip on its heading: the field is
// additive, so a table that does not set it behaves exactly as before.
func TestTableWithoutHeaderTooltipsShowsNone(t *testing.T) {
	var state ui.TableState
	d := openPage(t, func() {
		ui.Table(&state, ui.TableSpec{
			Source:  wholeRows{},
			Columns: titledColumns(nil, []string{"Host", "Port"}, []bool{true, true}),
		}).Width(400).Height(200)
	})
	d.rest("Host", 2*time.Second)
	if got := textTooltip(d); got != "" {
		t.Fatalf("a table without HeaderTooltips showed tooltip %q on its heading", got)
	}
}
