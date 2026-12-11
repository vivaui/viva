package base

import "testing"

func TestClosedAlertRouteLivesWithItsOwner(t *testing.T) {
	p, canvas := identityPage()
	open, show := false, true
	view := func() {
		if show {
			Memo(func() { AlertDialog(&open, AlertDialogSpec{}) })
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if len(p.alertRoutes) != 1 || p.identityWork.alerts != 0 {
		t.Fatal("a closed retained alert lost or renewed its route")
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.alertRoutes) != 0 {
		t.Fatal("an unmounted caller retained its alert route")
	}
	p.Close()
}
