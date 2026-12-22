//go:build darwin || windows || linux

package base

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// A Field works end to end: a click focuses it, typed text reaches its editor, a
// secure one stays in the editor but not on the screen, and none of it needs wiring
// beyond Fields.
func TestFieldsTakeTypedTextThroughTheDriver(t *testing.T) {
	var name, password Field
	password.Secure = true
	var view View
	nameID, passwordID := tree.ID(page, "name"), tree.ID(page, "password")
	config := app.Config{
		Tree: &tree, Title: "form", Width: 300, Height: 200,
		Paint: func(Surface *gfx.Canvas, Size gfx.Size) {
			view.Draw(Surface, gfx.LightTheme(), gfx.Rect{Width: Size.Width, Height: Size.Height}, func(f *Frame) {
				f.Column().Fill().Pad(12).Gap(8).Children(func() {
					f.Field(&name, nameID, "Name", "Your name")
					f.Field(&password, passwordID, "Password", "")
				})
			})
		},
		TextInput: Fields(&name, &password),
	}
	var canvas gfx.Canvas
	driver, err := app.NewDriver(config, &canvas)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	click := func(ID gfx.ID) {
		for _, hit := range driver.Snapshot().Hits {
			if hit.ID == ID {
				if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("no field %v on screen", ID)
	}
	click(nameID)
	if err := driver.Type("Ada"); err != nil {
		t.Fatal(err)
	}
	click(passwordID)
	if err := driver.Type("s3cret"); err != nil {
		t.Fatal(err)
	}
	if name.Text() != "Ada" || password.Text() != "s3cret" {
		t.Fatalf("typed %q and %q, want Ada and s3cret", name.Text(), password.Text())
	}
	for _, label := range driver.Snapshot().Labels {
		if label.Value == "s3cret" {
			t.Error("the secure field's text is on the screen")
		}
	}
	name.SetText("Grace")
	if name.Text() != "Grace" {
		t.Errorf("SetText gave %q", name.Text())
	}
}

// Leaving a self-painted field in its dark phase must not carry that phase
// back when the same editor and caret position regain the keyboard.
func TestFieldCaretRestartsWhenFocusReturns(t *testing.T) {
	var password, code Field
	password.Secure = true
	password.SetText("secret")
	var view View
	passwordID, codeID := tree.ID(page, "password"), tree.ID(page, "code")
	config := app.Config{
		Tree: &tree, Title: "form", Width: 300, Height: 120,
		Paint: func(surface *gfx.Canvas, size gfx.Size) {
			view.Draw(surface, gfx.LightTheme(), gfx.Rect{Width: size.Width, Height: size.Height}, func(f *Frame) {
				f.Column().Fill().Pad(12).Gap(8).Children(func() {
					f.Field(&password, passwordID, "Password", "")
					f.Field(&code, codeID, "Code", "")
				})
			})
		},
		TextInput: Fields(&password, &code),
	}
	var canvas gfx.Canvas
	driver, err := app.NewDriver(config, &canvas)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	var bounds gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == passwordID {
			bounds = hit.Bounds
			break
		}
	}
	if bounds.Width == 0 {
		t.Fatal("password field is not on screen")
	}
	if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	passwordCaret := func() bool {
		for _, p := range driver.Snapshot().Primitives {
			if p.Bounds.Width == 1 && p.Bounds.Height > 1 &&
				p.Bounds.Y > bounds.Y && p.Bounds.Y+p.Bounds.Height < bounds.Y+bounds.Height {
				return true
			}
		}
		return false
	}
	if !passwordCaret() {
		t.Fatal("the initially focused field has no caret")
	}
	advance := func(d time.Duration) {
		t.Helper()
		if err := driver.Advance(d); err != nil {
			t.Fatal(err)
		}
	}
	advance(CaretBlinkHalf + time.Millisecond)
	if passwordCaret() {
		t.Fatal("the caret did not enter its dark phase")
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if canvas.Focused() != codeID || passwordCaret() {
		t.Fatal("Tab did not move the caret to the code field")
	}
	if err := driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	if canvas.Focused() != passwordID {
		t.Fatal("Shift-Tab did not refocus the password field")
	}
	if !passwordCaret() {
		t.Fatal("the caret stayed dark on refocus")
	}
	if password.Text() != "secret" || password.ensure().Caret() != len("secret") {
		t.Fatal("refocusing changed the password or caret position")
	}
	advance(CaretBlinkHalf + time.Millisecond)
	if passwordCaret() {
		t.Fatal("the refocused caret did not resume blinking")
	}
}

// Clicking a field that already has focus must make its caret visible even
// when the click leaves the caret at the same position in its dark phase.
func TestFieldCaretRestartsWhenClickedWhileFocused(t *testing.T) {
	var password Field
	password.Secure = true
	var view View
	passwordID := tree.ID(page, "password")
	config := app.Config{
		Tree: &tree, Title: "form", Width: 300, Height: 120,
		Paint: func(surface *gfx.Canvas, size gfx.Size) {
			view.Draw(surface, gfx.LightTheme(), gfx.Rect{Width: size.Width, Height: size.Height}, func(f *Frame) {
				f.Column().Fill().Pad(12).Children(func() {
					f.Field(&password, passwordID, "Password", "")
				})
			})
		},
		TextInput: Fields(&password),
	}
	var canvas gfx.Canvas
	driver, err := app.NewDriver(config, &canvas)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	var bounds gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == passwordID {
			bounds = hit.Bounds
			break
		}
	}
	if bounds.Width == 0 {
		t.Fatal("password field is not on screen")
	}
	click := func() {
		t.Helper()
		if err := driver.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
			t.Fatal(err)
		}
	}
	caretVisible := func() bool {
		for _, primitive := range driver.Snapshot().Primitives {
			r := primitive.Bounds
			if r.Width == 1 && r.Height > 1 && r.X > bounds.X && r.X < bounds.X+bounds.Width &&
				r.Y > bounds.Y && r.Y+r.Height < bounds.Y+bounds.Height {
				return true
			}
		}
		return false
	}

	click()
	if canvas.Focused() != passwordID {
		t.Fatalf("click focused %v, want %v", canvas.Focused(), passwordID)
	}
	if !caretVisible() {
		t.Fatal("the initially focused password field has no caret")
	}
	if err := driver.Advance(CaretBlinkHalf + time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if caretVisible() {
		t.Fatal("the password caret did not enter its dark phase")
	}

	click()
	if canvas.Focused() != passwordID || !caretVisible() {
		t.Fatal("clicking the already-focused field did not make its caret visible")
	}
}

// Enter pressed in a field reports Submitted once, in the paint that delivers it; a
// click on the field, typing, and Enter in a field that is not focused do not.
func TestEnterInAFieldIsSubmittedOnceAndAClickIsNot(t *testing.T) {
	var draft, other Field
	var view View
	draftID, otherID := tree.ID(page, "draft"), tree.ID(page, "other")
	var sent []string
	config := app.Config{
		Tree: &tree, Title: "chat", Width: 300, Height: 200,
		Paint: func(Surface *gfx.Canvas, Size gfx.Size) {
			view.Draw(Surface, gfx.LightTheme(), gfx.Rect{Width: Size.Width, Height: Size.Height}, func(f *Frame) {
				f.Column().Fill().Pad(12).Gap(8).Children(func() {
					if f.Field(&draft, draftID, "Message", "Type").Submitted() {
						sent = append(sent, draft.Text())
						draft.SetText("")
					}
					f.Field(&other, otherID, "Other", "")
				})
			})
		},
		TextInput: Fields(&draft, &other),
	}
	var canvas gfx.Canvas
	driver, err := app.NewDriver(config, &canvas)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	click := func(ID gfx.ID) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.ID == ID {
				if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("no field %v on screen", ID)
	}
	click(draftID)
	if len(sent) != 0 {
		t.Fatalf("a click submitted %q", sent)
	}
	if err := driver.Type("hello"); err != nil {
		t.Fatal(err)
	}
	click(draftID) // clicking the focused field again is still not Enter
	if len(sent) != 0 {
		t.Fatalf("typing or a second click submitted %q", sent)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != "hello" || draft.Text() != "" {
		t.Fatalf("Enter sent %q and left %q, want [hello] and an empty field", sent, draft.Text())
	}
	if err := driver.Type("again"); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 {
		t.Fatalf("typing after Enter sent %q", sent)
	}
	click(otherID)
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 {
		t.Fatalf("Enter in the other field submitted the first: %q", sent)
	}
}

func TestSubmittedAllocatesNothing(t *testing.T) {
	var field Field
	var view View
	canvas := testCanvas()
	id := tree.ID(page, "draft")
	draw := func() {
		view.Draw(canvas, gfx.LightTheme(), gfx.Rect{Width: 300, Height: 100}, func(f *Frame) {
			f.Column().Pad(8).Children(func() {
				if f.Field(&field, id, "Message", "").Submitted() {
					t.Error("submitted without a key")
				}
			})
		})
	}
	draw()
	if got := testing.AllocsPerRun(50, draw); got != 0 {
		t.Errorf("a page with a field and Submitted allocates %v per frame, want 0", got)
	}
}

// A Field's PaintLine reaches the textarea it is declared as: the snapshot the
// styled layer paints from carries the same callback, so an application can
// syntax-highlight a FieldArea without reaching past the declarative API.
func TestFieldAreaPaintLineReachesTheTextareaSnapshot(t *testing.T) {
	var field Field
	called := false
	field.PaintLine = func(*gfx.Canvas, string, gfx.Rect, gfx.TextStyle) { called = true }
	var view View
	canvas := testCanvas()
	id := tree.ID(page, "notes")
	var declared *Frame
	view.Draw(canvas, gfx.LightTheme(), gfx.Rect{Width: 300, Height: 120}, func(f *Frame) {
		declared = f
		f.Column().Pad(8).Children(func() {
			f.FieldArea(&field, id, "Notes", "Anything to add")
		})
	})
	textareas := WidgetsOf(declared).GetTextareas()
	if len(textareas) != 1 {
		t.Fatalf("declared one FieldArea, the styled layer holds %d textareas", len(textareas))
	}
	if textareas[0].PaintLine == nil {
		t.Fatal("FieldArea dropped the field's PaintLine: the textarea snapshot has none")
	}
	textareas[0].PaintLine(nil, "", gfx.Rect{}, gfx.TextStyle{})
	if !called {
		t.Error("the snapshot's PaintLine is not the field's callback")
	}
}

// Box.EnterRouting reaches the textarea snapshot the styled layer paints from, so
// a completion popup can toggle Return routing per frame; on a TextField it is a
// no-op (a single-line field already sends Return to the application).
func TestBoxEnterRoutingReachesTheTextareaSnapshot(t *testing.T) {
	theme := gfx.LightTheme()
	p := NewPage(PageConfig{Theme: &theme})
	canvas := testCanvas()
	var field Field
	queryID := tree.ID(page, "query")
	// Off by default: a TextArea does not route Return until asked.
	p.Draw(canvas, Rect{Width: 300, Height: 120}, func() {
		Column().Pad(8).Children(func() {
			TextArea(&field, "SQL", "Type a query", WithID(queryID))
		})
	})
	if textareas := WidgetsOf(p.View.Frame).GetTextareas(); len(textareas) != 1 || textareas[0].EnterRouting {
		t.Fatalf("TextArea defaults: %d textareas, EnterRouting %v", len(textareas), textareas[0].EnterRouting)
	}
	// The setter is chained on the returned Box, and reaches the snapshot.
	p.Draw(canvas, Rect{Width: 300, Height: 120}, func() {
		Column().Pad(8).Children(func() {
			TextArea(&field, "SQL", "Type a query", WithID(queryID)).EnterRouting(true)
		})
	})
	if textareas := WidgetsOf(p.View.Frame).GetTextareas(); len(textareas) != 1 || !textareas[0].EnterRouting {
		t.Fatalf("Box.EnterRouting(true) did not reach the textarea snapshot: %+v", textareas)
	}
	// A TextField is single-line: EnterRouting leaves it untouched and does not panic.
	var query string
	p.Draw(canvas, Rect{Width: 300, Height: 60}, func() {
		Column().Pad(8).Children(func() {
			TextField(&query, "Search", "").EnterRouting(true)
		})
	})
	if inputs := WidgetsOf(p.View.Frame).GetInputs(); len(inputs) != 1 {
		t.Fatalf("declared one TextField, the styled layer holds %d inputs", len(inputs))
	}
}
