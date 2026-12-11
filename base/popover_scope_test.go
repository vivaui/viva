package base

import "testing"

func TestClosedPopoverRetainsAndRetiresItsAnchorAndRoute(t *testing.T) {
	p, canvas := identityPage()
	open, show, runs := false, true, 0
	view := func() {
		if show {
			Memo(func() {
				runs++
				target := Row().Width(120).Height(24).Hit(ID(), "Target")
				Popover(target, &open, PopoverSpec{}, nil)
			})
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if runs != 1 || len(p.popoverRoutes) != 1 || len(p.anchorNames) != 1 || p.detachedRoots != 0 {
		t.Fatal("a closed retained Popover lost or redeclared its route")
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.popoverRoutes) != 0 || len(p.anchorNames) != 0 || len(p.layoutAnchors) != 0 {
		t.Fatal("unmounting the caller retained a closed Popover or its anchor")
	}
	p.Close()
}
