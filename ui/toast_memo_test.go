package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/ui"
)

// Toasts read the clock, so they are declared on every paint: a toast shown by
// a Memo that is not declared still goes away when its time is up.
func TestMemoToastsCountDownWhileTheMemoIsNotDeclared(t *testing.T) {
	var toaster ui.Toaster
	d := openPage(t, func() {
		ui.Memo(func() {
			ui.Text("Body")
			ui.Toasts(&toaster)
		})
	})
	toaster.Show("Saved", "", ui.ToastSuccess)
	d.repaint()
	if !tooltipShown(d, "Saved") {
		t.Fatal("a toast declared in a Memo was not painted")
	}
	if err := d.driver.Advance(8 * time.Second); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Advance(2 * time.Second); err != nil { // its exit
		t.Fatal(err)
	}
	if tooltipShown(d, "Saved") || toaster.Len() != 0 {
		t.Fatalf("a toast in a Memo that was not declared did not expire: %d up", toaster.Len())
	}
}
