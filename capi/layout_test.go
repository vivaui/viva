//go:build darwin || linux || windows

package capi_test

import (
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func openPageView(t *testing.T, view func()) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: view})
	cfg := app.Config{Width: 520, Height: 420, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)
	return driver
}

func mountScene(t *testing.T, scene uint32) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(clientLib.entry)
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := callPlugin(clientSym(t, "viva_client_set_scene"), slot.InstancePointer(), uint64(scene), 0); st != 0 {
		t.Fatalf("set scene: status %s", capi.Status(st))
	}
	return slot
}

func goLayoutScene() {
	ui.Column().Width(320).Height(240).Gap(6).Items(ui.Start).Justify(ui.Start).
		PadSides(12, 16, 8, 20).Children(func() {
		ui.Text("L: fixed").Width(180).Height(28)
		ui.Row().Width(280).Height(56).Gap(10).Items(ui.Center).Justify(ui.Between).
			PadSides(4, 6, 8, 10).Children(func() {
			ui.Text("L: a").Width(40).Height(20)
			ui.Button("L: btn").Width(80).Height(24)
			ui.Text("L: b").Width(60).Height(20)
		})
		ui.Column().Width(120).Height(48).Clip().Grow(1).Shrink(2).
			MinWidth(100).MaxWidth(200).MinHeight(40).MaxHeight(120).Basis(90).Children(func() {
			ui.Text("L: clipped long text that overflows").Width(300).Height(20)
		})
		ui.Text("L: self").Width(70).Height(24).Self(ui.End)
		ui.Text("L: tail")
	})
}

func goLayoutZeroScene() {
	ui.Column().Width(220).Height(220).Gap(4).PadSides(8, 8, 8, 8).Children(func() {
		ui.Button("L: default")
		ui.Button("L: zero pad").PadSides(0, 0, 0, 0)
		ui.Button("L: zero left").PadLeft(0)
		ui.Text("L: auto")
		ui.Text("L: zero width").Width(0)
		ui.Row().Grow(0).Shrink(0).Gap(0).Children(func() {
			ui.Text("L: row a").Width(50).Height(18)
			ui.Text("L: row b").Width(50).Height(18)
		})
	})
}

func approx(a, b float32) bool {
	return math.Abs(float64(a-b)) <= 0.01
}

func approxRect(a, b gfx.Rect) bool {
	return approx(a.X, b.X) && approx(a.Y, b.Y) && approx(a.Width, b.Width) && approx(a.Height, b.Height)
}

func textMap(t *testing.T, snap app.Snapshot) map[string]gfx.Text {
	t.Helper()
	out := map[string]gfx.Text{}
	for _, text := range snap.Texts {
		if _, dup := out[text.Value]; dup {
			t.Fatalf("duplicate text %q", text.Value)
		}
		out[text.Value] = text
	}
	return out
}

func hitBoundsMap(t *testing.T, snap app.Snapshot) map[string]gfx.Rect {
	t.Helper()
	out := map[string]gfx.Rect{}
	for _, hit := range snap.Hits {
		if hit.Label == "" || hit.IsLabel || hit.Backdrop {
			continue
		}
		out[hit.Label] = hit.Bounds
	}
	return out
}

func compareScene(t *testing.T, cSnap, goSnap app.Snapshot) {
	t.Helper()
	cTexts := textMap(t, cSnap)
	goTexts := textMap(t, goSnap)
	if len(cTexts) != len(goTexts) {
		t.Fatalf("text count: C=%d Go=%d\nC=%v\nGo=%v", len(cTexts), len(goTexts), cSnap.Texts, goSnap.Texts)
	}
	for value, cText := range cTexts {
		goText, ok := goTexts[value]
		if !ok {
			t.Fatalf("Go reference has no text %q", value)
		}
		if !approxRect(cText.Bounds, goText.Bounds) {
			t.Errorf("text %q bounds: C=%v Go=%v", value, cText.Bounds, goText.Bounds)
		}
		if cText.HasClip != goText.HasClip {
			t.Errorf("text %q HasClip: C=%v Go=%v", value, cText.HasClip, goText.HasClip)
		}
		if cText.HasClip && !approxRect(cText.ClipOf, goText.ClipOf) {
			t.Errorf("text %q ClipOf: C=%v Go=%v", value, cText.ClipOf, goText.ClipOf)
		}
	}
	cHits := hitBoundsMap(t, cSnap)
	goHits := hitBoundsMap(t, goSnap)
	if len(cHits) != len(goHits) {
		t.Fatalf("hit count: C=%d Go=%d\nC=%v\nGo=%v", len(cHits), len(goHits), cHits, goHits)
	}
	for label, cBounds := range cHits {
		goBounds, ok := goHits[label]
		if !ok {
			t.Fatalf("Go reference has no hit %q", label)
		}
		if !approxRect(cBounds, goBounds) {
			t.Errorf("hit %q bounds: C=%v Go=%v", label, cBounds, goBounds)
		}
	}
}

// TestLayoutMatchesGoReference declares the same layout scene in C and in Go
// and compares every real layout rectangle and clip region the page produces.
func TestLayoutMatchesGoReference(t *testing.T) {
	slot := mountScene(t, 1)
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	goDriver := openPageView(t, func() {
		ui.Column().Fill().Children(goLayoutScene)
	})
	cSnap := cDriver.Snapshot()
	goSnap := goDriver.Snapshot()
	compareScene(t, cSnap, goSnap)

	clipped, ok := textMap(t, cSnap)["L: clipped long text that overflows"]
	if !ok {
		t.Fatal("clipped text missing from C scene")
	}
	if !clipped.HasClip {
		t.Fatal("clipped text was not clipped")
	}
	if !(clipped.Bounds.Width > clipped.ClipOf.Width) {
		t.Fatalf("clipped text bounds %v do not overflow clip %v", clipped.Bounds, clipped.ClipOf)
	}
	if !approx(clipped.ClipOf.Width, 120) || clipped.ClipOf.Height < 48 || clipped.ClipOf.Height > 120 {
		t.Fatalf("clip rect = %v, want width 120 and height in [48, 120]", clipped.ClipOf)
	}
}

// TestExplicitZeroDiffersFromDefault checks that a masked zero reaches Viva
// while an absent field keeps the element's default.
func TestExplicitZeroDiffersFromDefault(t *testing.T) {
	slot := mountScene(t, 2)
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	goDriver := openPageView(t, func() {
		ui.Column().Fill().Children(goLayoutZeroScene)
	})
	cSnap := cDriver.Snapshot()
	goSnap := goDriver.Snapshot()
	compareScene(t, cSnap, goSnap)

	cTexts := textMap(t, cSnap)
	auto := cTexts["L: auto"]
	zeroWidth := cTexts["L: zero width"]
	if !(auto.Bounds.Width > 0) {
		t.Fatalf("auto text width = %v, want positive", auto.Bounds.Width)
	}
	if !approx(zeroWidth.Bounds.Width, 0) {
		t.Fatalf("explicit zero width = %v, want 0", zeroWidth.Bounds.Width)
	}
	cHits := hitBoundsMap(t, cSnap)
	def := cHits["L: default"]
	zeroPad := cHits["L: zero pad"]
	zeroLeft := cHits["L: zero left"]
	if !(zeroPad.Width < def.Width) {
		t.Fatalf("zero padding button width %v is not narrower than default %v", zeroPad.Width, def.Width)
	}
	if !(zeroLeft.Width < def.Width) {
		t.Fatalf("zero left padding button width %v is not narrower than default %v", zeroLeft.Width, def.Width)
	}
}

// TestLayoutValidationProbes rejects bad struct sizes, masks, values and
// nested pending layouts with INVALID_ARG, while valid groups still work.
func TestLayoutValidationProbes(t *testing.T) {
	slot := mountScene(t, 0)
	if st := callPlugin(clientSym(t, "viva_client_set_layout_probe"), slot.InstancePointer(), 1, 0); st != 0 {
		t.Fatalf("set layout probe: %s", capi.Status(st))
	}
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	snap := driver.Snapshot()
	if !hasLabel(snap, "C: tasks") {
		t.Fatalf("normal declaration missing after probes: %v", labels(snap))
	}
	if !hasLabel(snap, "L: probe pending") || !hasLabel(snap, "L: probe garbage") {
		t.Fatalf("probe declarations missing: %v", labels(snap))
	}
	want := []capi.Status{
		capi.StatusInvalidArg, // 0 nil pointer
		capi.StatusInvalidArg, // 1 truncated size
		capi.StatusInvalidArg, // 2 illegal mask
		capi.StatusInvalidArg, // 3 negative width
		capi.StatusInvalidArg, // 4 NaN height
		capi.StatusInvalidArg, // 5 infinite gap
		capi.StatusInvalidArg, // 6 grow out of range
		capi.StatusInvalidArg, // 7 invalid items
		capi.StatusInvalidArg, // 8 invalid justify
		capi.StatusInvalidArg, // 9 invalid clip
		capi.StatusInvalidArg, // 10 second pending layout in a row
		capi.StatusOK,         // 11 declaration consumes the first pending layout
		capi.StatusOK,         // 12 empty mask is a no-op
		capi.StatusInvalidArg, // 13 nested callback leaves a layout pending
		capi.StatusOK,         // 14 unmasked garbage fields are ignored
		capi.StatusOK,         // 15 declaration consumes the valid layout
	}
	for i, expect := range want {
		got := capi.Status(callPlugin(clientSym(t, "viva_client_layout_status"), slot.InstancePointer(), uint64(i), 0))
		if got != expect {
			t.Errorf("layout probe %d = %s, want %s", i, got, expect)
		}
	}
	if !slot.Active() {
		t.Fatal("slot became inactive after rejected layout args")
	}
	// The unmasked garbage layout still carried width=10.
	garbage := textMap(t, snap)["L: probe garbage"]
	if !approx(garbage.Bounds.Width, 10) {
		t.Fatalf("probe garbage text width = %v, want 10", garbage.Bounds.Width)
	}
}

// TestDanglingLayoutFailsDraw makes sure a layout left pending when draw
// returns is a draw error, not something that leaks into a later frame.
func TestDanglingLayoutFailsDraw(t *testing.T) {
	slot := mountScene(t, 0)
	if st := callPlugin(clientSym(t, "viva_client_set_layout_probe"), slot.InstancePointer(), 2, 0); st != 0 {
		t.Fatalf("set layout probe: %s", capi.Status(st))
	}
	_ = openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	if slot.Active() {
		t.Fatal("slot stayed active after draw left a layout pending")
	}
	if err := capi.LastError(); err == nil || !strings.Contains(err.Error(), "pending") {
		t.Fatalf("LastError = %v, want pending layout error", err)
	}
}
