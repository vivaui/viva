package base

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestMemoFocusBindingsStayLiveWithoutOwnerRenewal(t *testing.T) {
	p, canvas := identityPage()
	wanted, runs, show := 2, 0, true
	var first, second gfx.ID
	view := func() {
		if show {
			Memo(func() {
				runs++
				a, b := Button("First"), Button("Second")
				first, second = a.N().ID, b.N().ID
				FocusBind(a, &wanted, 1)
				FocusBind(b, &wanted, 2)
			})
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	state := p.focusFields[&wanted].(*focusBindings[int])
	if runs != 1 || len(state.bindings) != 2 || len(state.owners) != 1 || p.identityWork.focusBindings != 0 {
		t.Fatal("a retained focus group lost or renewed its registrations")
	}
	wanted = 1
	paintIdentities(p, canvas, view)
	if canvas.FocusRequest() != first || runs != 1 {
		t.Fatal("changing desired focus did not use the retained bindings")
	}
	wanted = 2
	paintIdentities(p, canvas, view)
	if canvas.FocusRequest() != second {
		t.Fatal("the second retained target could not receive desired focus")
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.focusFields) != 0 || len(p.focusPaint) != 0 || wanted != 2 {
		t.Fatal("removing bindings retained routes or changed application data")
	}
}

func TestFocusBindingsConnectCachedOwnersAndWaitForMissingTargets(t *testing.T) {
	p, canvas := identityPage()
	wanted, version, showA, runs := 1, 0, true, 0
	var first gfx.ID
	view := func() {
		MemoOn(version, func() {
			if showA {
				Key("first")
				Memo(func() {
					runs++
					b := Button("First")
					first = b.N().ID
					FocusBind(b, &wanted, 1)
				})
			}
			Key("second")
			Memo(func() {
				runs++
				FocusBind(Button("Second"), &wanted, 2)
			})
		})
	}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	version++
	paintIdentities(p, canvas, view)
	state := p.focusFields[&wanted].(*focusBindings[int])
	if runs != 2 || len(state.bindings) != 2 || len(state.owners) != 2 {
		t.Fatal("a fresh parent lost or duplicated bindings from cached owners")
	}
	showA, version = false, version+1
	paintIdentities(p, canvas, view)
	if len(state.owners) != 1 || len(state.bindings) != 1 || !state.missing || wanted != 1 {
		t.Fatal("a removed target did not leave a pending application request")
	}
	showA, version = true, version+1
	paintIdentities(p, canvas, view)
	if canvas.FocusRequest() != first || state.missing {
		t.Fatal("the pending target did not receive focus on remount")
	}
	p.Close()
	if len(p.focusFields) != 0 {
		t.Fatal("closing retained focus binding owners")
	}
}

func TestFocusBindRejectsDuplicateValuesAcrossOwners(t *testing.T) {
	p, canvas := identityPage()
	wanted := 1
	defer func() {
		message, _ := recover().(string)
		if !strings.Contains(message, "unique") {
			t.Fatalf("duplicate focus values were not rejected: %q", message)
		}
	}()
	paintIdentities(p, canvas, func() {
		Key("first")
		Memo(func() { FocusBind(Button("First"), &wanted, 1) })
		Key("second")
		Memo(func() { FocusBind(Button("Second"), &wanted, 1) })
	})
}

func TestMemoCheckDetectsUntrackedFocusBindingValues(t *testing.T) {
	p, canvas := identityPage()
	p.checkMemos = true
	wanted, value := 0, 1
	view := func() {
		Memo(func() { FocusBind(Button("Target"), &wanted, value) })
	}
	paintIdentities(p, canvas, view)
	value = 2
	defer func() {
		message, _ := recover().(string)
		if !strings.Contains(message, "MemoCheck") {
			t.Fatalf("untracked focus binding change escaped checking: %q", message)
		}
	}()
	paintIdentities(p, canvas, view)
}
