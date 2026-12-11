package base

import "testing"

func TestClosedDrawerRouteRetainsWithoutRenewingAndRetires(t *testing.T) {
	p, canvas := identityPage()
	open, show, runs := false, true, 0
	view := func() {
		if show {
			Memo(func() {
				runs++
				Drawer(&open, "Panel", DrawerSpec{}, nil, nil)
			})
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if runs != 1 || len(p.drawerRoutes) != 1 || p.detachedRoots != 0 || p.identityWork.drawers != 0 {
		t.Fatal("a retained closed drawer lost or renewed its route")
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.drawerRoutes) != 0 || p.detachedRoots != 0 {
		t.Fatal("unmounting retained a closed drawer route")
	}
	p.Close()
}
