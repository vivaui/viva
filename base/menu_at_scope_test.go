package base

import "testing"

func TestClosedMenuAtKeepsItsRouteWithoutRenewingItsOwner(t *testing.T) {
	p, canvas := identityPage()
	open, show, runs := false, true, 0
	view := func() {
		if show {
			Memo(func() {
				runs++
				MenuAt(&open, Rect{X: 40, Y: 40, Width: 100, Height: 24}, nil)
			})
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if runs != 1 || len(p.menuDeclarations) != 1 || p.detachedRoots != 0 || p.identityWork.menuDeclarations != 0 {
		t.Fatal("a closed MenuAt lost or renewed its retained declaration")
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.menuDeclarations) != 0 || p.detachedRoots != 0 {
		t.Fatal("removing the caller retained its closed MenuAt")
	}
	p.Close()
}

func TestMenuAtOpenStateBindingsAreScopedPerDeclaration(t *testing.T) {
	p, canvas := identityPage()
	open := false
	view := func() {
		Memo(func() {
			Key("first")
			MenuAt(&open, Rect{X: 40, Y: 40}, nil)
			Key("last")
			MenuAt(&open, Rect{X: 140, Y: 40}, nil)
		})
	}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	if len(p.menuDeclarations) != 2 {
		t.Fatal("two declaration scopes sharing an open state lost a menu")
	}
	p.Close()
	if len(p.menuDeclarations) != 0 {
		t.Fatal("closing a page retained MenuAt routes")
	}
}
