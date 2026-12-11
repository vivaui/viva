package base

import (
	"strings"
	"testing"
)

func TestRetainedPopupAnchorFollowsNestedScopeGeometry(t *testing.T) {
	p, canvas := identityPage()
	var anchor layoutAnchor
	var target, popup Box
	top, revision, runs := float32(0), 0, 0
	view := func() {
		c := current()

		Column().Children(func() {
			Slot().Height(top)
			Key("parent")
			MemoOn(revision, func() {
				Slot().Height(12)
				Key("target")
				Memo(func() {
					runs++
					target = Slot().Width(120).Height(24)
					anchor.bind(p, target)
				})
			})
			p.visitLayoutAnchor(&anchor)
			popup = c.f.Popup().Width(80).Height(40)
			(PopupAnchor{retained: &anchor}).Below(popup, 4, Start)
		})
	}
	paintIdentities(p, canvas, view)
	initial := anchor.rect
	for _, next := range []float32{30, 90, 20} {
		top = next
		paintIdentities(p, canvas, view)
		if runs != 1 || anchor.rect.Y != initial.Y+top || popup.Rect().Y != anchor.rect.Y+anchor.rect.Height+4 {
			t.Fatalf("nested retained anchor failed to move: runs=%d anchor=%v popup=%v", runs, anchor.rect, popup.Rect())
		}
	}
	revision++
	paintIdentities(p, canvas, view)
	if runs != 1 || popup.Rect().Y != anchor.rect.Y+anchor.rect.Height+4 {
		t.Fatal("a fresh parent lost its retained child's anchor geometry")
	}
	top = 60
	paintIdentities(p, canvas, view)
	if runs != 1 || anchor.rect.Y != initial.Y+top {
		t.Fatal("a retained parent after a fresh declaration lost the anchor's origin")
	}
	anchor.unlink(p)
	p.Close()
}

func TestRetainedNamedAnchorRebindsIndependentDeclarations(t *testing.T) {
	p, canvas := identityPage()
	var anchor layoutAnchor
	var popup Box
	top, runs := float32(0), 0
	view := func() {
		c := current()

		Slot().Height(top)
		Key("target")
		target := Row().Width(120).Height(24).Hit(ID(), "Target")
		Key("owner")
		Memo(func() {
			runs++
			anchor.bind(p, target)
		})
		p.visitLayoutAnchor(&anchor)
		popup = c.f.Popup().Width(80).Height(40)
		(PopupAnchor{retained: &anchor}).Below(popup, 4, Start)
	}
	for _, next := range []float32{0, 20, 90, 10} {
		top = next
		paintIdentities(p, canvas, view)
		if anchor.rect.Y != top || popup.Rect().Y != top+28 || runs != 1 {
			t.Fatal("a named anchor in another declaration kept an old node index")
		}
	}
	anchor.unlink(p)
	if len(p.anchorNames) != 0 {
		t.Fatal("removing a named anchor retained its name registry")
	}
	p.Close()
}

func TestSharedAnchorNameUnlinksOnlyItsOwnReference(t *testing.T) {
	p, canvas := identityPage()
	var first, last layoutAnchor
	view := func() {
		target := Row().Width(120).Height(24).Hit(ID(), "Target")
		first.bind(p, target)
		last.bind(p, target)
		p.visitLayoutAnchor(&first)
		p.visitLayoutAnchor(&last)
	}
	paintIdentities(p, canvas, view)
	id := first.id
	first.unlink(p)
	if p.anchorNames[id] != &last || last.next != nil {
		t.Fatal("removing one reference damaged a second overlay's anchor")
	}
	last.unlink(p)
	if len(p.anchorNames) != 0 {
		t.Fatal("removing the last reference retained its anchor name")
	}
	p.Close()
}

func TestAnonymousIndependentAnchorRejectsExpiredBoxGeometry(t *testing.T) {
	p, canvas := identityPage()
	var anchor layoutAnchor
	view := func() {
		c := current()

		target := Slot().Width(120).Height(24)
		Memo(func() { anchor.bind(p, target) })
		p.visitLayoutAnchor(&anchor)
		popup := c.f.Popup().Width(80).Height(40)
		(PopupAnchor{retained: &anchor}).Below(popup, 4, Start)
	}
	paintIdentities(p, canvas, view)
	defer func() {
		message, _ := recover().(string)
		if !strings.Contains(message, "lost its anchor") {
			t.Fatalf("an anonymous independently rebuilt anchor used stale node geometry: %q", message)
		}
	}()
	paintIdentities(p, canvas, view)
}
