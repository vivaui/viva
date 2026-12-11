package base

import "testing"

func TestClosedComboKeepsItsOwnerAndModelBinding(t *testing.T) {
	p, canvas := identityPage()
	value, runs, show := "", 0, true
	var state *ComboState
	view := func() {
		if show {
			Memo(func() {
				runs++
				state = Combobox(&value, []string{"alpha", "beta"}, nil, "Choice").ComboState()
			})
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if runs != 1 || len(p.combos) != 1 || state.route == nil || p.identityWork.combos != 0 {
		t.Fatal("a closed Combobox lost or renewed its retained route")
	}
	if input := p.ComboText(state.ids.input); input == nil || input.Editor != &state.list.Query {
		t.Fatal("a retained Combobox lost its native query editor")
	}
	value = "beta"
	paintIdentities(p, canvas, view)
	if runs != 2 || state.list.Value() != state.keys[1] {
		t.Fatal("a model value update replayed the Combobox's old selection")
	}
	show = false
	paintIdentities(p, canvas, view)
	if state.route != nil || len(p.combos) != 0 || value != "beta" {
		t.Fatal("unmounting kept the Combobox route or discarded the model choice")
	}
	p.Close()
}

// The page's root owns what it declares, as a scope owns what it declares: an
// ordinary Combobox's route is the root's, and belongs to no retained scope.
func TestOrdinaryComboRouteBelongsToThePageRoot(t *testing.T) {
	p, canvas := identityPage()
	value := "alpha"
	var state *ComboState
	view := func() {
		state = Combobox(&value, []string{"alpha", "beta"}, nil, "Choice").ComboState()
	}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	scope := p.rootScope.comboScope()
	if state.route == nil || state.route.owner != &p.identities || scope == nil || len(scope.routes) != 1 ||
		scope.routes[0] != state.route || p.memoRoots.first != nil {
		t.Fatal("an ordinary Combobox's route is not the page root's own")
	}
	p.Close()
}
