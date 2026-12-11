package base

import "testing"

func TestClosedModalRouteIsRetainedAndRetiredWithItsOwner(t *testing.T) {
	p, canvas := identityPage()
	open, show, runs := false, true, 0
	view := func() {
		if show {
			Memo(func() {
				runs++
				Modal(&open, "Edit", ModalSpec{}, nil, nil)
			})
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if runs != 1 || len(p.modalRoutes) != 1 || p.detachedRoots != 0 || p.identityWork.modals != 0 {
		t.Fatal("a closed retained modal lost or renewed its declaration route")
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.modalRoutes) != 0 || p.detachedRoots != 0 {
		t.Fatal("removing the caller retained its closed modal route")
	}
	p.Close()
}

// An overlay's contents hang off a root of their own, outside the page's list of
// Memos. Closing the page has to end them, or what they own stays live and keeps
// routing input for a page that is closed.
func TestClosingPageRetiresAnOpenOverlayRoot(t *testing.T) {
	p, canvas := identityPage()
	open := true
	view := func() {
		Memo(func() {
			Modal(&open, "Edit", ModalSpec{}, func() {
				State[int]("body")
				Control("Field", &Handlers{})
			}, nil)
		})
	}
	paintIdentities(p, canvas, view)
	paintIdentities(p, canvas, view)
	if p.detachedRoots != 1 || len(p.modalRoutes) != 1 || len(p.controls) == 0 {
		t.Fatal("an open modal did not declare its contents on a root of its own")
	}
	p.Close()
	if len(p.modalRoutes) != 0 || p.detachedRoots != 0 || len(p.controls) != 0 || len(p.States) != 0 ||
		len(p.Bound) != 0 || len(p.names) != 0 || len(p.memos) != 0 {
		t.Fatal("closing a page kept an overlay's root or what it owned")
	}
}
