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
