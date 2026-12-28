package base

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestRetainedControlRoutesDoNotRenewOrScan(t *testing.T) {
	for _, n := range []int{10, 1000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			p, canvas := identityPage()
			handlers := make([]Handlers, n)
			ids := make([]gfx.ID, n)
			view := func() {
				Memo(func() {
					for i := range n {
						KeyInt(i)
						ids[i] = Control("Canvas", &handlers[i]).N().ID
					}
				})
			}
			paintIdentities(p, canvas, view)
			initial := p.epoch
			for range 8 {
				paintIdentities(p, canvas, view)
				if p.identityWork.controls != 0 {
					t.Fatalf("retained controls were scanned: %+v", p.identityWork)
				}
				for i, id := range ids {
					if p.control(id) != &handlers[i] || p.controlOf(handlers[i].Parts().At(0)) != &handlers[i] {
						t.Fatalf("control %d lost its direct or part route", i)
					}
					if p.controls[id].epoch != initial {
						t.Fatal("a retained control rewrote its declaration epoch")
					}
				}
			}
			p.Close()
			p.Close()
			if len(p.controls) != 0 {
				t.Fatal("closing the page retained control handlers")
			}
		})
	}
}

func TestControlRemovedFromALiveScopeLosesItsRoutes(t *testing.T) {
	p, canvas := identityPage()
	show, version := true, 0
	var handlers Handlers
	var id gfx.ID
	view := func() {
		MemoOn(version, func() {
			if show {
				id = Control("Canvas", &handlers).N().ID
			}
		})
	}
	paintIdentities(p, canvas, view)
	part := handlers.Parts().At(0)
	show, version = false, 1
	paintIdentities(p, canvas, view)
	if p.control(id) != nil || p.controlOf(part) != nil || len(p.controls) != 0 {
		t.Fatal("an omitted control retained its handler routes")
	}
	show, version = true, 2
	paintIdentities(p, canvas, view)
	if p.control(id) != &handlers {
		t.Fatal("a remounted control did not register again")
	}
}

// A control that paints parts under names of the caller's own claims them: a
// key aimed at such a part reaches the control's Handlers, the claim is kept
// while the control is retained and is declared once per control, and it
// leaves with the control.
func TestControlClaimsThePartsItPaintsUnderTheCallersNames(t *testing.T) {
	p, canvas := identityPage()
	var handlers Handlers
	day := gfx.Item(42)
	handlers.Claims = func(id gfx.ID) bool { return id == day }
	keys := 0
	handlers.Key = func(gfx.KeyEvent) gfx.EventResult {
		keys++
		return gfx.EventResult{Handled: true}
	}
	show, version := true, 0
	view := func() {
		MemoOn(version, func() {
			if show {
				Control("Calendar", &handlers)
			}
		})
	}
	paintIdentities(p, canvas, view)
	if p.controlOf(day) != &handlers {
		t.Fatal("the control did not claim the part it paints")
	}
	event := gfx.KeyEvent{Key: gfx.KeyRight, Target: day}
	for range 3 {
		paintIdentities(p, canvas, view)
		if len(p.claims) != 1 {
			t.Fatalf("claims = %v, want the one control", p.claims)
		}
		if result := p.Key(event); !result.Handled {
			t.Fatalf("a retained control lost the key of its part: %+v", result)
		}
	}
	if keys != 3 {
		t.Fatalf("the control's Key ran %d times, want once per key", keys)
	}
	show, version = false, 1
	paintIdentities(p, canvas, view)
	if p.controlOf(day) != nil || len(p.claims) != 0 {
		t.Fatal("an omitted control kept its claim")
	}
}

// A key typed in a part that is a text field or a terminal is left to the text service:
// neither the control's Key nor a bare Shortcut of the page may take it.
func TestAPartThatIsAFieldKeepsWhatIsTypedInIt(t *testing.T) {
	for _, test := range []struct {
		role  gfx.Role
		types bool
	}{{gfx.RoleTextField, true}, {gfx.RoleTerminal, true}, {gfx.RoleButton, false}} {
		p, canvas := identityPage()
		var typed []string
		handlers := Handlers{Role: gfx.RoleGroup, Key: func(event gfx.KeyEvent) gfx.EventResult {
			typed = append(typed, event.Text)
			return gfx.EventResult{Handled: true}
		}}
		paintIdentities(p, canvas, func() {
			Control("View", &handlers).Size(40, 20).Draw(func(d *DrawContext) {
				d.Canvas.HitWithOptions(handlers.Parts().At(3), d.Rect, "Part", gfx.HitOptions{Role: test.role})
			})
		})
		part := handlers.Parts().At(3)
		if got := p.typing(part); got != test.types {
			t.Errorf("role %v: typing = %v", test.role, got)
		}
		result := p.onShortcut(gfx.KeyEvent{Text: "1", Target: part})
		if result.Handled == test.types || (len(typed) == 0) != test.types {
			t.Errorf("role %v: handled %v, the control got %q", test.role, result.Handled, typed)
		}
		p.Close()
	}
}

func TestControlOwnerTransferInvalidatesTheFormerScope(t *testing.T) {
	p, canvas := identityPage()
	var handlers Handlers
	var id gfx.ID
	root := false
	version, runs := 0, 0
	view := func() {
		Part("old")
		MemoOn(version, func() {
			runs++
			if !root {
				Part("control")
				id = Control("Canvas", &handlers).N().ID
			}
		})
		if root {
			p.keepControl(id, &handlers)
		}
	}
	paintIdentities(p, canvas, view)
	old := p.controls[id].owner
	root = true
	paintIdentities(p, canvas, view)
	if runs != 2 || p.controls[id].owner != &p.identities {
		t.Fatal("transferring a route did not invalidate its cached former owner")
	}
	version++
	paintIdentities(p, canvas, view)
	if p.control(id) != &handlers || old.controlCount() != 0 {
		t.Fatal("former-owner cleanup deleted the transferred route")
	}
}

func TestControlRouteStorageShrinksAfterAMassUnmount(t *testing.T) {
	p, canvas := identityPage()
	n := 10000
	handlers := make([]Handlers, n)
	view := func() {
		for i := range n {
			KeyInt(i)
			Control("Canvas", &handlers[i])
		}
	}
	paintIdentities(p, canvas, view)
	n = 1
	paintIdentities(p, canvas, view)
	if len(p.controls) != 1 || p.controlPeak > 128 || cap(p.identities.routes.controls) > 128 {
		t.Fatalf("the shrunken page kept its old route storage: routes=%d peak=%d owner capacity=%d",
			len(p.controls), p.controlPeak, cap(p.identities.routes.controls))
	}
	if allocs := testing.AllocsPerRun(50, func() { paintIdentities(p, canvas, view) }); allocs != 0 {
		t.Fatalf("the shrunken page allocates again each paint: %v", allocs)
	}
	p.Close()
	if p.controls != nil {
		t.Fatal("the closed page retained its routing map")
	}
}

func BenchmarkRetainedControlRouting(b *testing.B) {
	for _, n := range []int{10, 1000, 10000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			p, canvas := identityPage()
			handlers := make([]Handlers, n)
			var id gfx.ID
			view := func() {
				Memo(func() {
					for i := range n {
						KeyInt(i)
						id = Control("Canvas", &handlers[i]).N().ID
					}
				})
			}
			paintIdentities(p, canvas, view)
			paintIdentities(p, canvas, view)
			part := handlers[n-1].Parts().At(0)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if p.control(id) != &handlers[n-1] || p.controlOf(part) != &handlers[n-1] {
					b.Fatal("control route disappeared")
				}
			}
		})
	}
}
