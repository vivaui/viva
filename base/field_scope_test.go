package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/window"
)

func TestMemoFieldRetainsRoutingWithoutRenewingItsOwner(t *testing.T) {
	p, canvas := identityPage()
	var field Field
	show := true
	view := func() {
		if show {
			Memo(func() { TextField(&field, "Name", "").Width(200) })
		}
	}
	paintIdentities(p, canvas, view)
	id := field.ID
	entry := p.fieldRoutes[id]
	for range 8 {
		paintIdentities(p, canvas, view)
		if p.fieldRoutes[id] != entry || entry.epoch == p.epoch || p.identityWork.fields != 0 {
			t.Fatal("a cached field lost or renewed its owned input registration")
		}
		if input := p.TextInput(window.TextInputContext{ID: id}); input == nil || input.Editor != field.editor {
			t.Fatal("a cached field lost its platform editor")
		}
	}
	show = false
	paintIdentities(p, canvas, view)
	if len(p.fields) != 0 || len(p.fieldRoutes) != 0 || !field.ID.IsZero() ||
		p.TextInput(window.TextInputContext{ID: id}) != nil {
		t.Fatal("unmounting retained a field's input registration")
	}
}

func TestMemoBoundTextExpiresWithItsIdentity(t *testing.T) {
	p, canvas := identityPage()
	value, show := "secret", true
	view := func() {
		if show {
			Memo(func() { TextField(&value, "Password", "").Secure().Width(200) })
		}
	}
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	entry := p.fields[0]
	editor := entry.field.editor
	show = false
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if len(p.texts) != 0 || editor.String() != "" || editor.CanUndo() || editor.CanRedo() {
		t.Fatal("expiring a secure field kept text or undo history")
	}
	if value != "secret" {
		t.Fatal("retiring the page-owned editor changed the application string")
	}
}

func TestFieldCanTransferScopesAndResetWithoutLosingRouting(t *testing.T) {
	p, canvas := identityPage()
	var field Field
	at := 1
	view := func() {
		KeyInt(at)
		Memo(func() { TextField(&field, "Name", "").Width(200) })
	}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	field.SetText("kept")
	at = 2
	paintIdentities(p, canvas, view)
	if field.Text() != "kept" || len(p.fieldRoutes) != 1 || field.ID.IsZero() {
		t.Fatal("a moved field lost its editor or new route")
	}
	field = Field{}
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	if len(p.fieldRoutes) != 1 || field.ID.IsZero() {
		t.Fatal("resetting a mounted field lost or duplicated its route")
	}
	p.Close()
	if len(p.fieldRoutes) != 0 || len(p.fields) != 0 || !field.ID.IsZero() {
		t.Fatal("closing the page retained live field input")
	}
}

func TestFieldRoutePeakIsReleasedWhenThePageShrinks(t *testing.T) {
	p, canvas := identityPage()
	fields := make([]Field, 2000)
	n := len(fields)
	view := func() {
		for i := range n {
			KeyInt(i)
			TextField(&fields[i], "Name", "", WithID(gfx.Item(100+i)))
		}
	}
	paintIdentities(p, canvas, view)
	n = 1
	paintIdentities(p, canvas, view)
	if len(p.fieldRoutes) != 1 || p.fieldPeak != 1 {
		t.Fatal("a shrunken page kept peak field routing storage")
	}
}

func TestOrdinaryFieldSteadyPaintAllocatesNothing(t *testing.T) {
	p, canvas := identityPage()
	var field Field
	view := func() { TextField(&field, "Name", "").Width(200) }
	for range 3 {
		paintIdentities(p, canvas, view)
	}
	// The page's root keeps a snapshot of what it declared: it is what the
	// page compares when it asks whether it can be replayed.
	if p.fieldRoutes[field.ID].cache == nil {
		t.Fatal("an ordinary field kept no snapshot of what the root declared")
	}
	if allocs := testing.AllocsPerRun(50, func() { paintIdentities(p, canvas, view) }); allocs != 0 {
		t.Fatalf("an ordinary steady field allocates %v times", allocs)
	}
}

func TestBoundTextPeakIsReleasedAndCanRemount(t *testing.T) {
	p, canvas := identityPage()
	values := make([]string, 2000)
	n := len(values)
	view := func() {
		for i := range n {
			KeyInt(i)
			TextField(&values[i], "Name", "", WithID(gfx.Item(100+i)))
		}
	}
	paintIdentities(p, canvas, view)
	n = 1
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if len(p.texts) != 1 || p.textPeak != 1 {
		t.Fatal("a shrunken page kept the bound editor table's peak capacity")
	}
	n = 0
	for range 4 {
		paintIdentities(p, canvas, view)
	}
	if p.texts != nil {
		t.Fatal("an empty page kept its bound editor table")
	}
	n = 1
	paintIdentities(p, canvas, view)
	if len(p.texts) != 1 {
		t.Fatal("a released bound editor table could not remount")
	}
	p.Close()
	if p.texts != nil {
		t.Fatal("closing kept the bound editor table")
	}
}

// A scope a paint keeps, and that loses a route to a scope declared after it,
// is reconciled for that route alone: the rest of what it holds stays. Without
// that it is reconciled as a scope that declared in this paint, and the field
// it did not lose is detached and named afresh when the paint is done again.
func TestKeptScopeThatLostARouteKeepsWhatIsStillItsOwn(t *testing.T) {
	p, canvas := identityPage()
	var handlers Handlers
	var own Field
	var id gfx.ID
	root, runs := false, 0
	view := func() {
		Part("old")
		Memo(func() {
			runs++
			if !root {
				Part("control")
				id = Control("Canvas", &handlers).N().ID
			}
			TextField(&own, "Own", "").Width(200)
		})
		if root {
			p.keepControl(id, &handlers)
		}
	}
	paintIdentities(p, canvas, view)
	ownID := own.ID
	if ownID.IsZero() || p.fieldRoutes[ownID] == nil {
		t.Fatal("the scope did not mount its own field")
	}
	root = true
	paintIdentities(p, canvas, view)
	if runs != 2 {
		t.Fatal("the scope was not kept and then made to declare again by the transfer")
	}
	if p.controls[id].owner != &p.identities {
		t.Fatal("the root did not take the control's route from the scope")
	}
	for range 3 {
		paintIdentities(p, canvas, view)
		if p.fieldRoutes[ownID] == nil || own.ID != ownID || p.TextInput(window.TextInputContext{ID: ownID}) == nil {
			t.Fatal("a scope that lost a route while kept lost the field it did not lose with it")
		}
	}
}

func BenchmarkTextAreaOnKey(b *testing.B) {
	p, canvas := identityPage()
	var field Field
	paintIdentities(p, canvas, func() {
		TextArea(&field, "Draft", "").OnKey(func(event gfx.KeyEvent) gfx.EventResult {
			return gfx.EventResult{Handled: event.Key == gfx.KeyUp}
		})
	})
	event := gfx.KeyEvent{Target: field.ID, Key: gfx.KeyUp}
	b.ReportAllocs()
	for b.Loop() {
		if _, ok := p.RouteKey(event); !ok {
			b.Fatal("key was not routed")
		}
	}
}
