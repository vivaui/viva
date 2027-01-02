package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func openDraggableDialog(t *testing.T, draggable bool, width, height int) (*pageDriver, *bool, *int, gfx.ID, gfx.ID) {
	t.Helper()
	var tree gfx.Tree
	root := tree.Feature("drag-dialog")
	scope := tree.ID(root, "scope")
	closeID := tree.ID(root, "close")
	dismissID := tree.ID(root, "dismiss")
	open := true
	clicks := 0

	config := ui.PageConfig{
		Tree: &tree, Root: "drag-dialog", Theme: &pageTheme,
		View: func() {
			if !open {
				return
			}
			dialog := ui.Dialog(ui.DialogSpec{
				Title:     "Edit host",
				Scope:     scope,
				DismissID: dismissID,
				CloseID:   closeID,
				Width:     260,
				Height:    180,
				Draggable: draggable,
			})
			dialog.Body(func() {
				if ui.Button("Save").Clicked() {
					clicks++
				}
			})
			if dialog.Dismissed() {
				open = false
			}
		},
	}
	d := openPageWith(t, config, app.Config{Width: width, Height: height})
	return d, &open, &clicks, closeID, dismissID
}

func dialogDragHit(d *pageDriver, label string) (gfx.Hit, bool) {
	hits := d.driver.Snapshot().Hits
	for i := len(hits) - 1; i >= 0; i-- {
		hit := hits[i]
		if hit.Label == label && !hit.IsLabel && !hit.Backdrop && (hit.Cursor == gfx.PointerCursorGrab || hit.Cursor == gfx.PointerCursorGrabbing) {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}

func dialogHitByID(d *pageDriver, id gfx.ID) (gfx.Hit, bool) {
	hits := d.driver.Snapshot().Hits
	for i := len(hits) - 1; i >= 0; i-- {
		if hits[i].ID == id {
			return hits[i], true
		}
	}
	return gfx.Hit{}, false
}

func TestDialogDragIsOptIn(t *testing.T) {
	d, _, _, _, _ := openDraggableDialog(t, false, 600, 400)
	if hit, ok := dialogDragHit(d, "Edit host"); ok {
		t.Fatalf("non-draggable dialog exposed drag handle %+v", hit)
	}
}

func TestDialogDragMovesClampsAndResetsOnClose(t *testing.T) {
	d, open, _, _, _ := openDraggableDialog(t, true, 600, 400)

	handle, ok := dialogDragHit(d, "Edit host")
	if !ok {
		t.Fatal("draggable dialog missing title-bar drag handle")
	}
	if handle.Focusable || handle.Cursor != gfx.PointerCursorGrab {
		t.Fatalf("drag handle = %+v, want non-focusable and grab cursor", handle)
	}
	startX, startY := handle.Bounds.X, handle.Bounds.Y
	actionStart := d.hit("Save")

	grabX := handle.Bounds.X + handle.Bounds.Width/2
	grabY := handle.Bounds.Y + handle.Bounds.Height/2
	if err := d.driver.Press(grabX, grabY, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(grabX+90, grabY+60); err != nil {
		t.Fatal(err)
	}
	moved, ok := dialogDragHit(d, "Edit host")
	if !ok || moved.Cursor != gfx.PointerCursorGrabbing {
		t.Fatalf("dragging handle = %+v (ok=%v), want grabbing cursor", moved, ok)
	}
	if moved.Bounds.X != startX+90 || moved.Bounds.Y != startY+60 {
		t.Fatalf("handle moved to (%v,%v), want (%v,%v)", moved.Bounds.X, moved.Bounds.Y, startX+90, startY+60)
	}
	actionMoved := d.hit("Save")
	if actionMoved.Bounds.X != actionStart.Bounds.X+90 || actionMoved.Bounds.Y != actionStart.Bounds.Y+60 {
		t.Fatalf("body button moved to (%v,%v), want delta (90,60)", actionMoved.Bounds.X, actionMoved.Bounds.Y)
	}

	// Drag far beyond top-left and bottom-right edges: clamped to 16px margin.
	if err := d.driver.Move(grabX-500, grabY-500); err != nil {
		t.Fatal(err)
	}
	clampedTL, _ := dialogDragHit(d, "Edit host")
	if clampedTL.Bounds.X != 16 || clampedTL.Bounds.Y != 16 {
		t.Fatalf("top-left clamp = (%v,%v), want (16,16)", clampedTL.Bounds.X, clampedTL.Bounds.Y)
	}
	if err := d.driver.Move(grabX+1000, grabY+1000); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(grabX+1000, grabY+1000, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	clampedBR, _ := dialogDragHit(d, "Edit host")
	if clampedBR.Bounds.X != 600-16-260 || clampedBR.Bounds.Y != 400-16-180 {
		t.Fatalf("bottom-right clamp = (%v,%v), want (%v,%v)", clampedBR.Bounds.X, clampedBR.Bounds.Y, 600-16-260, 400-16-180)
	}

	// Shrinking the viewport re-clamps inside the new margins.
	if err := d.driver.Resize(400, 260); err != nil {
		t.Fatal(err)
	}
	shrunk, _ := dialogDragHit(d, "Edit host")
	if shrunk.Bounds.X != 400-16-260 || shrunk.Bounds.Y != 260-16-180 {
		t.Fatalf("resized clamp = (%v,%v), want (%v,%v)", shrunk.Bounds.X, shrunk.Bounds.Y, 400-16-260, 260-16-180)
	}

	// Shrinking smaller than dialog + margins centers at offset 0.
	if err := d.driver.Resize(240, 160); err != nil {
		t.Fatal(err)
	}
	tight, _ := dialogDragHit(d, "Edit host")
	if tight.Bounds.X != 16 || tight.Bounds.Y != 16 {
		t.Fatalf("tight viewport pos = (%v,%v), want (16,16)", tight.Bounds.X, tight.Bounds.Y)
	}

	// Closing and reopening resets the dialog to center.
	if err := d.driver.Resize(600, 400); err != nil {
		t.Fatal(err)
	}
	*open = false
	d.repaint()
	*open = true
	d.repaint()
	reopened, _ := dialogDragHit(d, "Edit host")
	if reopened.Bounds.X != startX || reopened.Bounds.Y != startY {
		t.Fatalf("reopened pos = (%v,%v), want centered (%v,%v)", reopened.Bounds.X, reopened.Bounds.Y, startX, startY)
	}
}

func TestDialogDragSurvivesLeaveWhileHeldAndEndsOnRelease(t *testing.T) {
	d, _, _, _, _ := openDraggableDialog(t, true, 600, 400)

	handle, _ := dialogDragHit(d, "Edit host")
	startX, startY := handle.Bounds.X, handle.Bounds.Y
	grabX := handle.Bounds.X + handle.Bounds.Width/2
	grabY := handle.Bounds.Y + handle.Bounds.Height/2

	if err := d.driver.Press(grabX, grabY, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	// Leaving the dialog and window while holding the button must keep capture.
	if err := d.driver.Leave(); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(grabX+50, grabY+35); err != nil {
		t.Fatal(err)
	}
	moved, _ := dialogDragHit(d, "Edit host")
	if moved.Cursor != gfx.PointerCursorGrabbing {
		t.Fatalf("drag ended when pointer left while held: %+v", moved)
	}
	if moved.Bounds.X != startX+50 || moved.Bounds.Y != startY+35 {
		t.Fatalf("moved to (%v,%v), want (%v,%v)", moved.Bounds.X, moved.Bounds.Y, startX+50, startY+35)
	}

	if err := d.driver.Release(grabX+50, grabY+35, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	released, _ := dialogDragHit(d, "Edit host")
	if released.Cursor != gfx.PointerCursorGrab {
		t.Fatalf("cursor after release = %v, want grab", released.Cursor)
	}
	if err := d.driver.Move(grabX-40, grabY-40); err != nil {
		t.Fatal(err)
	}
	after, _ := dialogDragHit(d, "Edit host")
	if after.Bounds.X != moved.Bounds.X || after.Bounds.Y != moved.Bounds.Y {
		t.Fatalf("dialog moved after release: got (%v,%v), want (%v,%v)", after.Bounds.X, after.Bounds.Y, moved.Bounds.X, moved.Bounds.Y)
	}
}

func TestDialogDragCancellationStopsDrag(t *testing.T) {
	cases := []struct {
		name   string
		cancel func(*app.Driver) error
	}{
		{name: "cancel", cancel: (*app.Driver).Cancel},
		{name: "deactivate", cancel: (*app.Driver).DeactivateWindow},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, _, clicks, _, _ := openDraggableDialog(t, true, 600, 400)
			handle, _ := dialogDragHit(d, "Edit host")
			grabX := handle.Bounds.X + handle.Bounds.Width/2
			grabY := handle.Bounds.Y + handle.Bounds.Height/2

			if err := d.driver.Press(grabX, grabY, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if err := d.driver.Move(grabX+40, grabY+25); err != nil {
				t.Fatal(err)
			}
			beforeCancel, _ := dialogDragHit(d, "Edit host")
			if beforeCancel.Cursor != gfx.PointerCursorGrabbing {
				t.Fatalf("expected grabbing cursor before cancel, got %v", beforeCancel.Cursor)
			}

			if err := tc.cancel(d.driver); err != nil {
				t.Fatal(err)
			}
			cancelled, _ := dialogDragHit(d, "Edit host")
			if cancelled.Cursor != gfx.PointerCursorGrab {
				t.Fatalf("cursor after %s = %v, want grab", tc.name, cancelled.Cursor)
			}
			if err := d.driver.Move(grabX+120, grabY+90); err != nil {
				t.Fatal(err)
			}
			afterMove, _ := dialogDragHit(d, "Edit host")
			if afterMove.Bounds.X != beforeCancel.Bounds.X || afterMove.Bounds.Y != beforeCancel.Bounds.Y {
				t.Fatalf("dialog kept dragging after %s: got (%v,%v), want (%v,%v)", tc.name, afterMove.Bounds.X, afterMove.Bounds.Y, beforeCancel.Bounds.X, beforeCancel.Bounds.Y)
			}

			// Clicking a control inside the dialog must still work normally.
			action := d.hit("Save")
			if err := d.driver.Press(action.Bounds.X+action.Bounds.Width/2, action.Bounds.Y+action.Bounds.Height/2, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if err := d.driver.Release(action.Bounds.X+action.Bounds.Width/2, action.Bounds.Y+action.Bounds.Height/2, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if *clicks != 1 {
				t.Fatalf("clicks after %s = %d, want 1", tc.name, *clicks)
			}
		})
	}
}

func TestDialogDragPreservesFocusAndEscape(t *testing.T) {
	d, open, clicks, closeID, _ := openDraggableDialog(t, true, 600, 400)

	if got := d.Focused(); got != "Save" {
		t.Fatalf("initial focus = %q, want %q", got, "Save")
	}
	handle, _ := dialogDragHit(d, "Edit host")
	closeHit, ok := dialogHitByID(d, closeID)
	if !ok {
		t.Fatal("close button missing")
	}
	if handle.Bounds.X+handle.Bounds.Width > closeHit.Bounds.X {
		t.Fatalf("drag handle %+v overlaps close button %+v", handle.Bounds, closeHit.Bounds)
	}

	// Pressing and dragging on the body button must click it, not move the dialog.
	startX, startY := handle.Bounds.X, handle.Bounds.Y
	action := d.hit("Save")
	ax, ay := action.Bounds.X+action.Bounds.Width/2, action.Bounds.Y+action.Bounds.Height/2
	if err := d.driver.Press(ax, ay, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(ax+40, ay+30); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(ax, ay, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	afterBody, _ := dialogDragHit(d, "Edit host")
	if afterBody.Bounds.X != startX || afterBody.Bounds.Y != startY {
		t.Fatalf("body press moved dialog to (%v,%v)", afterBody.Bounds.X, afterBody.Bounds.Y)
	}
	if *clicks != 1 {
		t.Fatalf("body button clicks = %d, want 1", *clicks)
	}

	// Move via title bar, then Escape still dismisses the dialog.
	gx, gy := handle.Bounds.X+handle.Bounds.Width/2, handle.Bounds.Y+handle.Bounds.Height/2
	if err := d.driver.Press(gx, gy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(gx+30, gy+20); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(gx+30, gy+20, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if *open {
		t.Fatal("Escape after dragging did not dismiss the dialog")
	}
}
