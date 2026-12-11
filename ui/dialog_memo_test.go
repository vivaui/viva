package ui_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoDialogCallbacksRunImmediatelyAndKeepMultipleParts(t *testing.T) {
	// A Dialog shows its caller's content, so its caller is declared in every
	// paint while it shows, and each declaration runs the parts in call order.
	runs := 0
	var order []string
	view := func() {
		ui.Memo(func() {
			runs++
			order = order[:0]
			dialog := ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900), NoClose: true})
			dialog.Body(func() {
				order = append(order, "body-first")
				ui.Text("First body")
			})
			if len(order) != 1 {
				t.Fatal("Body did not run before its call returned")
			}
			dialog.Header(func() {
				order = append(order, "header")
				ui.Text("Header")
			})
			dialog.Footer(func() {
				order = append(order, "footer-first")
				ui.Button("Cancel")
			})
			dialog.Body(func() {
				order = append(order, "body-last")
				ui.Text("Last body")
			})
			dialog.Footer(func() {
				order = append(order, "footer-last")
				ui.Button("Accept")
			})
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	mp.draw(view)
	wantOrder := []string{"body-first", "header", "footer-first", "body-last", "footer-last"}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("callback order = %v, want %v", order, wantOrder)
	}
	want := mp.output()
	for range 4 {
		mp.draw(view)
		if !reflect.DeepEqual(mp.output(), want) {
			t.Fatal("retaining multiple Dialog parts changed the painted output")
		}
	}
	if runs != 5 || !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("a shown Dialog's caller was declared %d times in 5 paints, parts %v", runs, order)
	}
}

func TestMemoDialogShowsAChangedPart(t *testing.T) {
	var field ui.Field
	field.SetText("Before")
	parentRuns, headerRuns, bodyRuns, footerRuns := 0, 0, 0, 0
	view := func() {
		ui.Memo(func() {
			parentRuns++
			dialog := ui.Dialog(ui.DialogSpec{Title: "Edit", Scope: gfx.Item(900)})
			dialog.Header(func() {
				headerRuns++
				ui.Text("Header")
			})
			dialog.Body(func() {
				bodyRuns++
				ui.TextField(&field, "Name", "")
			})
			dialog.Footer(func() {
				footerRuns++
				ui.Button("Save")
			})
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 4 {
		mp.draw(view)
	}
	field.SetText("After")
	mp.draw(view)
	found := false
	for _, text := range mp.Surface.Texts() {
		found = found || text.Value == "After"
	}
	if !found || parentRuns != headerRuns || parentRuns != bodyRuns || parentRuns != footerRuns {
		t.Fatalf("updated text=%v; declarations parent/header/body/footer=%d/%d/%d/%d",
			found, parentRuns, headerRuns, bodyRuns, footerRuns)
	}
}

func TestMemoDialogPreservesCrossPartFocusDeclarationOrder(t *testing.T) {
	for _, bodyLast := range []bool{false, true} {
		t.Run(map[bool]string{false: "FooterLast", true: "BodyLast"}[bodyLast], func(t *testing.T) {
			body, footer, pane := "", "", ""
			open := true
			view := func() {
				ui.Memo(func() {
					dialog := ui.Dialog(ui.DialogSpec{Title: "Edit", Scope: gfx.Item(900)})
					addBody := func() {
						dialog.Body(func() {
							ui.Drawer(&open, "Pane", ui.DrawerSpec{NonModal: true, Size: 300}, func() {
								ui.TextField(&pane, "Pane field", "").AutoFocus()
							}, nil)
							ui.TextField(&body, "Body field", "").AutoFocus()
						})
					}
					addFooter := func() {
						dialog.Footer(func() { ui.TextField(&footer, "Footer field", "").Width(160).AutoFocus() })
					}
					if bodyLast {
						addFooter()
						addBody()
					} else {
						addBody()
						addFooter()
					}
				})
			}
			mp := newMemoPage()
			defer mp.page.Close()
			for range 4 {
				mp.draw(view)
				last := "Footer field"
				if bodyLast {
					last = "Body field"
				}
				if mp.Surface.FocusRequest() != embeddedHitID(t, mp.Surface, last) {
					t.Fatal("retaining Dialog parts reordered nested overlays and autofocus")
				}
			}
		})
	}
}

func TestMemoDialogKeepsExplicitTargetsAndFooterKeyboardBehavior(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			open, presses := false, 0
			scope, dismiss, closeID := gfx.Item(900), gfx.Item(901), gfx.Item(902)
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.MemoOn(open, func() {
					if ui.Button("Launch").Clicked() {
						open = true
					}
					if !open {
						return
					}
					dialog := ui.Dialog(ui.DialogSpec{Title: "Review", Scope: scope, DismissID: dismiss, CloseID: closeID})
					dialog.Body(func() { ui.Button("Details") })
					dialog.Footer(func() { ui.Button("Cancel") })
					dialog.Footer(func() {
						ui.Button("Unavailable").Disabled(true)
						if ui.Button("Accept").Clicked() {
							presses++
						}
					})
					if dialog.Dismissed() {
						open = false
					}
				})
			}}, app.Config{})
			for range 3 {
				d.repaint()
			}
			d.click("Launch")
			if d.Focused() != "Details" {
				t.Fatal("Dialog did not focus its first body control")
			}
			d.key(gfx.KeyTab)
			if d.Focused() != "Cancel" {
				t.Fatal("Dialog lost its first footer Tab stop")
			}
			d.key(gfx.KeyLeft)
			if d.Focused() != "Accept" {
				t.Fatal("footer arrows did not skip the disabled button")
			}
			d.key(gfx.KeyEnter)
			if presses != 1 {
				t.Fatal("Enter did not activate the retained footer button exactly once")
			}
			d.key(gfx.KeyEscape)
			if open || d.Focused() != "Launch" {
				t.Fatal("Escape did not dismiss Dialog and return focus")
			}
			d.click("Launch")
			d.click("Close dialog")
			if open || d.page.Overlay() {
				t.Fatal("Dialog lost the caller's explicit close target")
			}
		})
	}
}

func TestMemoDialogRootModifiersSurviveSkippedParent(t *testing.T) {
	view := func() {
		ui.Memo(func() {
			dialog := ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900)}).Disabled(true).Pad(7)
			dialog.Body(func() { ui.Button("Unavailable") })
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	mp.draw(view)
	want := mp.output()
	for range 4 {
		mp.draw(view)
		if !reflect.DeepEqual(mp.output(), want) {
			t.Fatal("Dialog lost its root layout or disabled modifier")
		}
	}
	for _, hit := range mp.Surface.Hits() {
		if hit.Label == "Unavailable" && !hit.Disabled {
			t.Fatal("Dialog did not preserve inherited disabled state")
		}
	}
}

func TestMemoDialogRetiresItsDetachedEditor(t *testing.T) {
	show, value, runs := true, "", 0
	view := func() {
		if show {
			ui.Memo(func() {
				runs++
				ui.Dialog(ui.DialogSpec{Title: "Edit", Scope: gfx.Item(900)}).
					Body(func() { ui.TextField(&value, "Name", "") })
			})
		}
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
	}
	id := embeddedHitID(t, mp.Surface, "Name")
	show = false
	mp.draw(view)
	if mp.page.Overlay() || mp.page.TextInput(app.TextInputContext{ID: id}) != nil {
		t.Fatal("removing the caller left Dialog or its native editor registered")
	}
	if mp.page.Key(gfx.KeyEvent{Target: id, Text: "x"}).Handled || value != "" {
		t.Fatal("a removed Dialog still handled editor input")
	}
	show = true
	mp.draw(view)
	mp.page.Close()
	if mp.page.TextInput(app.TextInputContext{ID: embeddedHitID(t, mp.Surface, "Name")}) != nil {
		t.Fatal("closing the page kept a detached editor")
	}
}

func TestMemoDialogKeepsRootFileDropOrderingAndRetiresIt(t *testing.T) {
	for _, rootLast := range []bool{false, true} {
		t.Run(map[bool]string{false: "ChildLast", true: "RootLast"}[rootLast], func(t *testing.T) {
			var root, child ui.FileDropState
			show := true
			runs := 0
			d := openPage(t, func() {
				if !show {
					ui.Text("Closed")
					return
				}
				ui.Memo(func() {
					runs++
					dialog := ui.Dialog(ui.DialogSpec{Title: "Drop", Scope: gfx.Item(900)})
					if !rootLast {
						dialog.DropFiles(&root)
					}
					dialog.Body(func() {
						ui.Text("Drop here").Height(40).DropFiles(&child)
					})
					if rootLast {
						dialog.DropFiles(&root)
					}
				})
			})
			for range 4 {
				d.repaint()
			}
			// The Dialog enters with a transition: let it end before reading
			// where the drop target is.
			if err := d.driver.Advance(2 * time.Second); err != nil {
				t.Fatal(err)
			}
			at := d.driver.Snapshot().Texts
			var bounds gfx.Rect
			for _, text := range at {
				if text.Value == "Drop here" {
					bounds = text.Bounds
				}
			}
			x, y := center(bounds)
			taken, err := d.driver.Drop(gfx.FileDropEvent{Phase: gfx.FileDropDrop, X: x, Y: y, Paths: []string{"pending"}})
			if err != nil || !taken {
				t.Fatalf("retained Dialog rejected the file drop: taken=%v error=%v", taken, err)
			}
			_, rootPaths := root.Dropped()
			_, childPaths := child.Dropped()
			if rootLast && (len(rootPaths) != 1 || len(childPaths) != 0) ||
				!rootLast && (len(rootPaths) != 0 || len(childPaths) != 1) {
				t.Fatal("retaining Dialog reordered its root and body file-drop routes")
			}
			show = false
			d.repaint()
			taken, err = d.driver.Drop(gfx.FileDropEvent{Phase: gfx.FileDropOver, X: x, Y: y})
			if err != nil || taken || root.Over() || child.Over() {
				t.Fatal("removing Dialog kept its root or body file-drop route")
			}
		})
	}
}

func TestMemoDialogDoesNotRepeatOneShotFocusCommands(t *testing.T) {
	request, runs := true, 0
	view := func() {
		ui.Memo(func() {
			ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900)}).Body(func() {
				runs++
				button := ui.Button("Target")
				if request {
					button.RequestFocus()
					request = false
				}
			})
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	mp.draw(view)
	if mp.Surface.FocusOnce() != embeddedHitID(t, mp.Surface, "Target") {
		t.Fatal("Dialog did not issue the initial one-shot focus command")
	}
	for range 4 {
		mp.draw(view)
		if !mp.Surface.FocusOnce().IsZero() {
			t.Fatal("retained Dialog repeated a one-shot focus command")
		}
	}
}

func TestMemoDialogRetainsItsRootDropTarget(t *testing.T) {
	var drag ui.DragState
	runs, drops := 0, 0
	rootID := gfx.Item(903)
	drop := func(source, target gfx.ID) {
		if target != rootID {
			t.Fatal("Dialog drop target lost the caller's identity")
		}
		drops++
	}
	d := openPage(t, func() {
		ui.Memo(func() {
			runs++
			dialog := ui.Dialog(ui.DialogSpec{Title: "Drop", Scope: gfx.Item(900), CloseID: gfx.Item(902)})
			dialog.Body(func() { ui.Button("Source").DragSource(&drag) })
			dialog.Hit(rootID, "Root").DropTarget(&drag, nil, drop)
		})
	})
	for range 4 {
		d.repaint()
	}
	sx, sy := center(d.hit("Source").Bounds)
	tx, ty := center(d.hit("Close dialog").Bounds)
	if err := d.driver.Press(sx, sy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(tx, ty); err != nil {
		t.Fatal(err)
	}
	if !drag.Dragging() || drag.Target() != rootID {
		t.Fatal("Dialog's retained root did not accept a body source")
	}
	if err := d.driver.Release(tx, ty, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if drops != 1 || drag.Dragging() {
		t.Fatal("Dialog's retained root did not finish the drop exactly once")
	}
}

func TestOrdinaryDialogDoesNotCreateRetainedParts(t *testing.T) {
	mp := newMemoPage()
	defer mp.page.Close()
	view := func() {
		ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900)}).
			Body(func() { ui.Text("Body") }).
			Footer(func() { ui.Button("Save") })
	}
	for range 4 {
		mp.draw(view)
	}
	if len(mp.page.GetMemos()) != 0 {
		t.Fatal("an ordinary Dialog allocated retained parts without Memo")
	}
	if allocs := testing.AllocsPerRun(100, func() { mp.draw(view) }); allocs != 0 {
		t.Fatalf("a warm ordinary Dialog allocated %v times", allocs)
	}
}

func TestMemoDialogCreatesPartsOnDemandAndRetiresRemovedParts(t *testing.T) {
	footer, value := false, ""
	view := func() {
		ui.MemoOn(footer, func() {
			dialog := ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900), NoClose: true})
			dialog.Body(func() { ui.Text("Body") })
			if footer {
				dialog.Footer(func() { ui.TextField(&value, "Footer", "").Width(160) })
			}
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 3 {
		mp.draw(view)
	}
	if len(mp.page.GetMemos()) != 2 {
		t.Fatal("a body-only Dialog allocated unused header or footer Memos")
	}
	footer = true
	for range 3 {
		mp.draw(view)
	}
	if len(mp.page.GetMemos()) != 3 {
		t.Fatal("adding a footer did not allocate just its own Memo")
	}
	id := embeddedHitID(t, mp.Surface, "Footer")
	footer = false
	for range 3 {
		mp.draw(view)
	}
	if len(mp.page.GetMemos()) != 2 || mp.page.TextInput(app.TextInputContext{ID: id}) != nil {
		t.Fatal("removing a footer kept its Memo or native editor")
	}
	footer = true
	mp.draw(view)
	if mp.page.TextInput(app.TextInputContext{ID: embeddedHitID(t, mp.Surface, "Footer")}) == nil {
		t.Fatal("remounting a footer did not restore its editor")
	}
}

func TestMemoDialogRetainsElementAnchorPlacement(t *testing.T) {
	top, runs := float32(0), 0
	var dialog ui.Box
	view := func() {
		ui.Slot().Height(top)
		ui.Memo(func() {
			runs++
			target := ui.Button("Anchor")
			dialog = ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900)}).
				Size(300, 200).BelowBox(target, 4, ui.Start).
				Body(func() { ui.Text("Body") })
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	mp.draw(view)
	initial := dialog.Rect()
	for _, next := range []float32{20, 60, 10} {
		top = next
		mp.draw(view)
		// The retained call has no new Box handle, so inspect the visible body.
		fresh := newMemoPage()
		before := runs
		fresh.draw(view)
		runs = before
		assertScrollPaint(t, mp, fresh)
		fresh.page.Close()
		if initial.Height != 200 {
			t.Fatal("anchoring Dialog changed its explicit root size")
		}
	}
}

func BenchmarkMemoDialogParts(b *testing.B) {
	for _, retained := range []bool{false, true} {
		b.Run(map[bool]string{false: "Declared", true: "Retained"}[retained], func(b *testing.B) {
			body := func() {
				dialog := ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900)})
				dialog.Header(func() { ui.Text("Header") })
				dialog.Body(func() { ui.Text("Body") })
				dialog.Footer(func() { ui.Button("Save") })
			}
			view := body
			if retained {
				view = func() { ui.Memo(func() { body() }) }
			}
			mp := newMemoPage()
			defer mp.page.Close()
			for range 4 {
				mp.draw(view)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				mp.draw(view)
			}
		})
	}
}
