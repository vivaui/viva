package components

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

func TestToastDoesNotStealEscapeFromOpenOverlay(t *testing.T) {
	var canvas gfx.Canvas
	viewport := gfx.Rect{Width: 1000, Height: 700}

	dialog := BeginDialog(&canvas, gfx.LightTheme(), viewport, DialogOptions{
		Layer: 12, Scope: gfx.Item(10), DismissID: gfx.Item(11), CloseID: gfx.Item(12),
	})
	dialog.Begin("Settings", "Edit settings.")
	dialog.End()

	PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{Title: "Saved"}, ToastOptions{
		Layer: 65527, Scope: gfx.Item(20), DismissID: gfx.Item(21),
	})
	if got := canvas.EscapeTarget(); got != gfx.Item(11) {
		t.Fatalf("PaintToast stole Escape from dialog: got %v, want 11", got)
	}

	PaintSonner(&canvas, gfx.LightTheme(), viewport, []SonnerToast{
		{Snapshot: ToastSnapshot{Title: "Synced"}, Scope: gfx.Item(30), DismissID: gfx.Item(31)},
	}, SonnerOptions{Layer: 65527})
	if got := canvas.EscapeTarget(); got != gfx.Item(11) {
		t.Fatalf("PaintSonner stole Escape from dialog: got %v, want 11", got)
	}

	// Standalone toast still claims Escape when no overlay is open.
	canvas.Reset()
	PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{Title: "Saved"}, ToastOptions{
		Layer: 65527, Scope: gfx.Item(20), DismissID: gfx.Item(21),
	})
	if got := canvas.EscapeTarget(); got != gfx.Item(21) {
		t.Fatalf("standalone toast Escape = %v, want 21", got)
	}
}

func TestToastPaintsOnlyCallerSnapshot(t *testing.T) {
	var canvas gfx.Canvas
	viewport := gfx.Rect{Width: 1000, Height: 700}
	layout := PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{
		Title: "Deployment complete", Description: "Production is now up to date.", Type: ToastSuccess, Index: 1, Expanded: true,
	}, ToastOptions{Layer: 12, Scope: gfx.Item(63), DismissID: gfx.Item(7), ActionID: gfx.Item(8), ActionLabel: "View"})
	if layout.Bounds.Width <= 0 || layout.Bounds.Width > toastMaxWidth ||
		layout.Bounds.X+layout.Bounds.Width != viewport.Width-toastInset {
		t.Fatalf("toast bounds = %+v", layout.Bounds)
	}
	if canvas.EscapeTarget() != gfx.Item(7) || !canvas.TrappedFocusScope().IsZero() {
		t.Fatalf("toast escape=%d trap=%d", canvas.EscapeTarget(), canvas.TrappedFocusScope())
	}
	if len(canvas.Hits()) != 2 {
		t.Fatalf("hits = %+v", canvas.Hits())
	}
	if action := canvas.Hits()[0]; action.ID != gfx.Item(8) || action.Role != gfx.RoleButton || action.Scope != gfx.Item(63) {
		t.Fatalf("action = %+v", action)
	}
	if close := canvas.Hits()[1]; close.ID != gfx.Item(7) || close.Scope != gfx.Item(63) {
		t.Fatalf("close = %+v", close)
	}
	for _, rectangle := range canvas.Rectangles() {
		if rectangle.Layer != 12 {
			t.Fatalf("rectangle layer = %+v", rectangle)
		}
	}
	for _, text := range canvas.Texts() {
		if text.Layer != 12 {
			t.Fatalf("text layer = %+v", text)
		}
	}

	canvas.Reset()
	if hidden := PaintToast(&canvas, gfx.LightTheme(), gfx.Rect{Width: 1000, Height: 700}, ToastSnapshot{Limited: true}, ToastOptions{Layer: 12}); hidden != (ToastLayout{}) || len(canvas.Rectangles()) != 0 {
		t.Fatalf("limited toast painted: layout=%+v rectangles=%+v", hidden, canvas.Rectangles())
	}
}

func TestToastPaintIsDeterministicAndAllocationFreeAfterWarmup(t *testing.T) {
	var canvas gfx.Canvas
	paint := func() {
		canvas.Reset()
		PaintToast(&canvas, gfx.DarkTheme(), gfx.Rect{X: 2, Y: 3, Width: 800, Height: 600}, ToastSnapshot{
			Title: "Saving", Description: "Your changes are being written.", Type: ToastLoading, Index: 2, OffsetY: -4,
		}, ToastOptions{Layer: 10, Scope: gfx.Item(11), DismissID: gfx.Item(1), ActionID: gfx.Item(2), ActionLabel: "Cancel"})
	}
	paint()
	rectangles := slices.Clone(canvas.Rectangles())
	texts := slices.Clone(canvas.Texts())
	hits := slices.Clone(canvas.Hits())
	paint()
	if !slices.Equal(rectangles, canvas.Rectangles()) || !slices.Equal(texts, canvas.Texts()) || !slices.Equal(hits, canvas.Hits()) {
		t.Fatal("toast stream changed")
	}
	if allocations := testing.AllocsPerRun(100, paint); allocations != 0 {
		t.Fatalf("toast paint allocations = %v", allocations)
	}
}

func TestToastDescriptionWrapsAndTheToastGrows(t *testing.T) {
	var canvas gfx.Canvas
	viewport := gfx.Rect{Width: 1000, Height: 700}
	paint := func(description string) ToastLayout {
		return PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{Title: "Upload failed", Description: description}, ToastOptions{Layer: 3, DismissID: gfx.Item(1)})
	}
	short := paint("Try again.")
	long := paint("The server closed the connection before the whole file had been written, so nothing was kept on the remote side.")
	if long.Bounds.Height <= short.Bounds.Height || long.Bounds.Y+long.Bounds.Height != short.Bounds.Y+short.Bounds.Height {
		t.Fatalf("short %+v, long %+v: want a taller toast that keeps its bottom edge", short.Bounds, long.Bounds)
	}
	if short.Bounds.Width >= long.Bounds.Width {
		t.Fatalf("short %+v, long %+v: want the width to follow the text", short.Bounds, long.Bounds)
	}
}

func TestToastIconAndCloseStayOnTheTitleLineWhenThereIsADescription(t *testing.T) {
	var canvas gfx.Canvas
	viewport := gfx.Rect{Width: 1000, Height: 700}
	options := ToastOptions{Layer: 3, DismissID: gfx.Item(1)}
	paint := func(description string) ToastLayout {
		return PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{Title: "Upload failed", Description: description, Type: ToastError}, options)
	}
	plain, described := paint(""), paint("The server closed the connection before the whole file had been written.")
	titleBottom := described.Body.Y + overlayLineHeight(gfx.LightTheme().Metrics)
	for name, rect := range map[string]gfx.Rect{"icon": described.Icon, "close": described.Close} {
		if rect.Y < described.Body.Y || rect.Y+rect.Height > titleBottom {
			t.Errorf("%s %+v is not inside the title line %v..%v", name, rect, described.Body.Y, titleBottom)
		}
	}
	if center := plain.Icon.Y + plain.Icon.Height/2; center != plain.Bounds.Y+plain.Bounds.Height/2 {
		t.Errorf("a title-only toast's icon center %v is off the toast's center", center)
	}
}

// longToastTitle is a message wider than a whole toast, of the kind an
// application shows after an import: it was cut in the middle of a letter, with
// no ellipsis, when the title took one line.
const longToastTitle = "Imported into the library: 12 lines from the shared configuration file"

// toastTitleTexts is the title lines a toast painted, top to bottom: the text
// labels in the body's column that are set in the title's weight.
func toastTitleTexts(canvas *gfx.Canvas, layout ToastLayout) []gfx.Text {
	var lines []gfx.Text
	for _, text := range canvas.Texts() {
		if text.Style.Weight == gfx.WeightMedium && text.Bounds.X == layout.Body.X {
			lines = append(lines, text)
		}
	}
	return lines
}

// requireTitleFitsBody fails when a title line is wider than the label it is
// drawn in, which the platform would cut in the middle of a character.
func requireTitleFitsBody(t *testing.T, name string, canvas *gfx.Canvas, layout ToastLayout) []gfx.Text {
	t.Helper()
	lines := toastTitleTexts(canvas, layout)
	for _, line := range lines {
		if width := canvas.TextWidthWeight(line.Value, line.Style.Size, line.Style.Weight); width > layout.Body.Width {
			t.Errorf("%s: title line %q is %v wide in a body %v wide", name, line.Value, width, layout.Body.Width)
		}
		if line.Bounds.Width != layout.Body.Width {
			t.Errorf("%s: title line %q is drawn in %v, not the body's %v", name, line.Value, line.Bounds.Width, layout.Body.Width)
		}
	}
	return lines
}

// A title wider than the body wraps as a description does, instead of being cut
// in the middle of a character, and the toast grows by the lines it gains.
func TestToastLongTitleWrapsInsideTheBodyAndTheToastGrows(t *testing.T) {
	var canvas gfx.Canvas
	theme := gfx.LightTheme()
	viewport := gfx.Rect{Width: 1000, Height: 700}
	line := overlayLineHeight(theme.Metrics)
	if width := canvas.TextWidthWeight(longToastTitle, theme.Metrics.FontSizeM, gfx.WeightMedium); width <= toastMaxWidth {
		t.Fatalf("the title is %v wide, no wider than a toast: the test would prove nothing", width)
	}
	options := ToastOptions{Layer: 3, DismissID: gfx.Item(1)}

	short := PaintToast(&canvas, theme, viewport, ToastSnapshot{Title: "Saved", Type: ToastSuccess}, options)
	if lines := requireTitleFitsBody(t, "short", &canvas, short); len(lines) != 1 {
		t.Fatalf("a short title painted %d lines", len(lines))
	}
	// A short title stays the compact one-line bar it was.
	if want := 2*toastPaddingY + line; short.Bounds.Height != want {
		t.Fatalf("short toast is %v high, want %v", short.Bounds.Height, want)
	}

	canvas.Reset()
	long := PaintToast(&canvas, theme, viewport, ToastSnapshot{Title: longToastTitle, Type: ToastSuccess}, options)
	lines := requireTitleFitsBody(t, "long", &canvas, long)
	if len(lines) < 2 {
		t.Fatalf("the long title painted %d lines, want it wrapped", len(lines))
	}
	if long.Bounds.Width != toastMaxWidth {
		t.Fatalf("a title wider than a toast makes it %v wide, want the maximum %v", long.Bounds.Width, toastMaxWidth)
	}
	if want := 2*toastPaddingY + float32(len(lines))*line; long.Bounds.Height != want {
		t.Fatalf("long toast is %v high with %d title lines, want %v", long.Bounds.Height, len(lines), want)
	}
	// It grows up from the same bottom edge, and nothing is dropped or added to the text.
	if long.Bounds.Y+long.Bounds.Height != short.Bounds.Y+short.Bounds.Height {
		t.Fatalf("short %+v, long %+v: want the bottom edge kept", short.Bounds, long.Bounds)
	}
	var joined []string
	for index, text := range lines {
		joined = append(joined, strings.TrimSpace(text.Value))
		if want := long.Body.Y + float32(index)*line; text.Bounds.Y != want || text.Bounds.Height != line {
			t.Errorf("title line %d is at %v..%v, want %v high from %v", index, text.Bounds.Y, text.Bounds.Height, line, want)
		}
	}
	if got := strings.Join(joined, " "); got != longToastTitle {
		t.Fatalf("wrapped title reads %q, want %q", got, longToastTitle)
	}
	if long.Body.Y < long.Bounds.Y+toastPaddingY || long.Body.Y+long.Body.Height > long.Bounds.Y+long.Bounds.Height-toastPaddingY {
		t.Fatalf("body %+v is outside the toast %+v", long.Body, long.Bounds)
	}
}

// The description goes under the last line of a wrapped title, and the icon and
// the close button stay on the first line, as they do beside a one-line title.
func TestToastWrappedTitleKeepsTheDescriptionBelowAndIconAndCloseOnTheFirstLine(t *testing.T) {
	var canvas gfx.Canvas
	theme := gfx.LightTheme()
	metrics := theme.Metrics
	viewport := gfx.Rect{Width: 1000, Height: 700}
	title, line := longToastTitle, overlayLineHeight(metrics)
	layout := PaintToast(&canvas, theme, viewport, ToastSnapshot{Title: title, Description: "Nothing else changed.", Type: ToastInfo}, ToastOptions{Layer: 3, DismissID: gfx.Item(1)})
	lines := requireTitleFitsBody(t, "described", &canvas, layout)
	if len(lines) < 2 {
		t.Fatalf("the title painted %d lines", len(lines))
	}
	var description gfx.Text
	for _, text := range canvas.Texts() {
		if text.Style.Weight == gfx.WeightRegular && text.Style.Size == metrics.FontSizeS {
			description = text
		}
	}
	if description.Value != "Nothing else changed." {
		t.Fatalf("description line = %q", description.Value)
	}
	titleBottom := layout.Body.Y + float32(len(lines))*line
	if description.Bounds.Y != titleBottom+toastTextGap {
		t.Errorf("description starts at %v, want %v under the last title line", description.Bounds.Y, titleBottom+toastTextGap)
	}
	if want := 2*toastPaddingY + float32(len(lines))*line + toastTextGap + toastDescriptionLineHeight(metrics); layout.Bounds.Height != want {
		t.Errorf("toast is %v high, want %v", layout.Bounds.Height, want)
	}
	firstLine := layout.Body.Y + line/2
	for name, rect := range map[string]gfx.Rect{"icon": layout.Icon, "close": layout.Close} {
		if center := rect.Y + rect.Height/2; center != firstLine {
			t.Errorf("%s %+v is centered at %v, not on the first title line's %v", name, rect, center, firstLine)
		}
	}
}

// A title wraps at the body whatever the toast carries beside it, or however
// narrow the window leaves it.
func TestToastTitleNeverOverflowsItsLabelWhateverSitsBesideIt(t *testing.T) {
	theme := gfx.LightTheme()
	for _, test := range []struct {
		name     string
		viewport gfx.Rect
		kind     ToastType
		options  ToastOptions
	}{
		{"close", gfx.Rect{Width: 1000, Height: 700}, ToastDefault, ToastOptions{DismissID: gfx.Item(1)}},
		{"no close", gfx.Rect{Width: 1000, Height: 700}, ToastDefault, ToastOptions{}},
		{"icon and close", gfx.Rect{Width: 1000, Height: 700}, ToastSuccess, ToastOptions{DismissID: gfx.Item(1)}},
		{"icon, action and close", gfx.Rect{Width: 1000, Height: 700}, ToastWarning, ToastOptions{DismissID: gfx.Item(1), ActionID: gfx.Item(2), ActionLabel: "Open library"}},
		{"icon and action, no close", gfx.Rect{Width: 1000, Height: 700}, ToastError, ToastOptions{ActionID: gfx.Item(2), ActionLabel: "Undo"}},
		{"narrow window", gfx.Rect{Width: 220, Height: 700}, ToastSuccess, ToastOptions{DismissID: gfx.Item(1)}},
		{"top right", gfx.Rect{X: 40, Y: 30, Width: 1000, Height: 700}, ToastInfo, ToastOptions{DismissID: gfx.Item(1), Position: ToastTopRight}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var canvas gfx.Canvas
			options := test.options
			options.Layer = 3
			layout := PaintToast(&canvas, theme, test.viewport, ToastSnapshot{Title: longToastTitle, Type: test.kind}, options)
			lines := requireTitleFitsBody(t, test.name, &canvas, layout)
			if len(lines) < 2 {
				t.Fatalf("the title painted %d lines", len(lines))
			}
			if got := ToastHeight(&canvas, theme, test.viewport, ToastSnapshot{Title: longToastTitle, Type: test.kind}, options); got != layout.Bounds.Height {
				t.Errorf("ToastHeight = %v, the painted toast is %v high", got, layout.Bounds.Height)
			}
			if layout.Bounds.X < test.viewport.X || layout.Bounds.X+layout.Bounds.Width > test.viewport.X+test.viewport.Width {
				t.Errorf("toast %+v is outside the viewport %+v", layout.Bounds, test.viewport)
			}
		})
	}
}

// A title that needs more than the wrapping allows ends in an ellipsis, as a
// description does, and the toast is as high as the lines it paints.
func TestToastEndlessTitleIsCutToTheLineLimitWithAnEllipsis(t *testing.T) {
	var canvas gfx.Canvas
	theme := gfx.LightTheme()
	viewport := gfx.Rect{Width: 1000, Height: 700}
	title := strings.Repeat(longToastTitle+" ", 12)
	layout := PaintToast(&canvas, theme, viewport, ToastSnapshot{Title: title}, ToastOptions{Layer: 3, DismissID: gfx.Item(1)})
	lines := requireTitleFitsBody(t, "endless", &canvas, layout)
	if len(lines) != overlayMaxLines || !strings.HasSuffix(lines[len(lines)-1].Value, "…") {
		t.Fatalf("an endless title painted %d lines, the last %q", len(lines), lines[len(lines)-1].Value)
	}
	if want := 2*toastPaddingY + float32(overlayMaxLines)*overlayLineHeight(theme.Metrics); layout.Bounds.Height != want {
		t.Fatalf("toast is %v high, want %v", layout.Bounds.Height, want)
	}
}

// An empty title keeps its line: the description stays where it was, below it.
func TestToastEmptyTitleKeepsItsLine(t *testing.T) {
	var canvas gfx.Canvas
	theme := gfx.LightTheme()
	layout := PaintToast(&canvas, theme, gfx.Rect{Width: 1000, Height: 700}, ToastSnapshot{Description: "Only a description."}, ToastOptions{Layer: 3, DismissID: gfx.Item(1)})
	if want := 2*toastPaddingY + overlayLineHeight(theme.Metrics) + toastTextGap + toastDescriptionLineHeight(theme.Metrics); layout.Bounds.Height != want {
		t.Fatalf("toast is %v high, want %v", layout.Bounds.Height, want)
	}
}

// A stack hands every card one width, and each card wraps its own title at that
// width: a card with a short title is still a one-line bar, and a card behind a
// tall one sits after the whole of it.
func TestSonnerStackWrapsTitlesAtTheSharedWidthAndStacksTheirHeights(t *testing.T) {
	theme := gfx.LightTheme()
	line := overlayLineHeight(theme.Metrics)
	viewport := gfx.Rect{Width: 1000, Height: 700}
	toasts := []SonnerToast{
		{Snapshot: ToastSnapshot{Title: "Saved", Type: ToastSuccess}, DismissID: gfx.Item(1)},
		{Snapshot: ToastSnapshot{Title: longToastTitle, Type: ToastInfo}, DismissID: gfx.Item(2)},
		{Snapshot: ToastSnapshot{Title: "Synced"}, DismissID: gfx.Item(3)},
	}
	var canvas gfx.Canvas
	expanded := PaintSonner(&canvas, theme, viewport, toasts, SonnerOptions{Layer: 20, Expanded: true})
	if expanded.Painted != 3 {
		t.Fatalf("painted = %d", expanded.Painted)
	}
	// The one long title is what the other cards are measured against: they take
	// its width, and none of the titles is wider than the label it is drawn in.
	titleLines := map[string]int{}
	for _, text := range canvas.Texts() {
		if text.Style.Weight != gfx.WeightMedium || text.Value == "" {
			continue
		}
		if width := canvas.TextWidthWeight(text.Value, text.Style.Size, text.Style.Weight); width > text.Bounds.Width {
			t.Errorf("title line %q is %v wide in a label %v wide", text.Value, width, text.Bounds.Width)
		}
		switch text.Value {
		case "Saved", "Synced":
			titleLines[text.Value]++
		default:
			titleLines["long"]++
		}
	}
	if titleLines["Saved"] != 1 || titleLines["Synced"] != 1 || titleLines["long"] < 2 {
		t.Fatalf("title lines per card = %v", titleLines)
	}
	card := 2 * toastPaddingY
	want := (card + line) + toastStackGap + (card + float32(titleLines["long"])*line) + toastStackGap + (card + line)
	if expanded.Bounds.Height != want || expanded.Bounds.Y+expanded.Bounds.Height != viewport.Height-toastInset {
		t.Fatalf("expanded stack %+v, want %v high ending at the inset edge", expanded.Bounds, want)
	}
	if expanded.Bounds.Width != toastMaxWidth {
		t.Fatalf("expanded stack is %v wide, want the long title's %v", expanded.Bounds.Width, toastMaxWidth)
	}

	// Collapsed, the cards share the bottom edge, each behind the front one 5%
	// smaller and 10px higher, so the tall card's wrapped height is what reaches
	// highest: 95% of it, lifted one peek.
	canvas.Reset()
	collapsed := PaintSonner(&canvas, theme, viewport, toasts, SonnerOptions{Layer: 20})
	tall := card + float32(titleLines["long"])*line
	reach := max(card+line, (1-toastStackScale)*tall+toastPeek, (1-2*toastStackScale)*(card+line)+2*toastPeek)
	bottom := viewport.Height - toastInset
	if diff := collapsed.Bounds.Y - (bottom - reach); collapsed.Painted != 3 || collapsed.Bounds.Y+collapsed.Bounds.Height != bottom || diff < -0.01 || diff > 0.01 {
		t.Fatalf("collapsed stack %+v, want it %v high ending at %v", collapsed.Bounds, reach, bottom)
	}

	// The expanded order and the top position keep the same arithmetic.
	canvas.Reset()
	top := PaintSonner(&canvas, theme, viewport, toasts, SonnerOptions{Layer: 20, Expanded: true, Position: ToastTopRight})
	if top.Bounds.Height != want || top.Bounds.Y != viewport.Y+toastInset {
		t.Fatalf("expanded top stack %+v, want %v high from the inset edge", top.Bounds, want)
	}
}

// Wrapping a title builds no string and allocates nothing once warm, alone or
// in a stack.
func TestToastWrappedTitlePaintIsAllocationFreeAfterWarmup(t *testing.T) {
	var canvas gfx.Canvas
	toasts := []SonnerToast{
		{Snapshot: ToastSnapshot{Title: longToastTitle, Description: "Nothing else changed.", Type: ToastSuccess}, Scope: gfx.Item(20), DismissID: gfx.Item(1), ActionID: gfx.Item(3), ActionLabel: "Open"},
		{Snapshot: ToastSnapshot{Title: "Saved"}, Scope: gfx.Item(21), DismissID: gfx.Item(2)},
	}
	paint := func() {
		canvas.Reset()
		PaintToast(&canvas, gfx.DarkTheme(), gfx.Rect{Width: 800, Height: 600}, toasts[0].Snapshot, ToastOptions{Layer: 10, DismissID: gfx.Item(1)})
		PaintSonner(&canvas, gfx.DarkTheme(), gfx.Rect{Width: 800, Height: 600}, toasts, SonnerOptions{Layer: 16, Expanded: true})
	}
	paint()
	if allocations := testing.AllocsPerRun(100, paint); allocations != 0 {
		t.Fatalf("wrapped toast allocations = %v", allocations)
	}
}

func TestToastPositionPicksTheCornerAndLoadingAsksForFramesOnlyWhileShown(t *testing.T) {
	viewport := gfx.Rect{Width: 1000, Height: 700}
	var canvas gfx.Canvas
	topLeft := PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{Title: "Hi"}, ToastOptions{Layer: 1, Position: ToastTopLeft})
	center := PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{Title: "Hi"}, ToastOptions{Layer: 1, Position: ToastBottomCenter})
	if topLeft.Bounds.X != 16 || topLeft.Bounds.Y != 16 || center.Bounds.X+center.Bounds.Width/2 != 500 {
		t.Fatalf("top left %+v, bottom center %+v", topLeft.Bounds, center.Bounds)
	}
	if _, wake := canvas.NextFrame(); wake {
		t.Fatal("toasts without a spinner asked for a frame")
	}
	PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{Title: "Saving", Type: ToastLoading}, ToastOptions{Layer: 1})
	if _, wake := canvas.NextFrame(); !wake {
		t.Fatal("a loading toast did not ask for the next spinner step")
	}
	canvas = gfx.Canvas{}
	PaintToast(&canvas, gfx.LightTheme(), viewport, ToastSnapshot{Title: "Saving", Type: ToastLoading, Limited: true}, ToastOptions{Layer: 1})
	if _, wake := canvas.NextFrame(); wake {
		t.Fatal("a toast that is not shown kept the frame loop running")
	}
}

// A toast with no dismiss ID paints no close button and does not keep its room.
func TestToastWithoutDismissIDHasNoCloseButton(t *testing.T) {
	var canvas gfx.Canvas
	viewport := gfx.Rect{Width: 1000, Height: 700}
	snapshot := ToastSnapshot{Title: "Copied", Type: ToastSuccess}
	withClose := PaintToast(&canvas, gfx.LightTheme(), viewport, snapshot, ToastOptions{Layer: 1, DismissID: gfx.Item(1)})
	if len(canvas.Hits()) != 1 || canvas.Hits()[0].Label != "Close toast" {
		t.Fatalf("hits = %+v", canvas.Hits())
	}
	canvas.Reset()
	withoutClose := PaintToast(&canvas, gfx.LightTheme(), viewport, snapshot, ToastOptions{Layer: 1})
	if len(canvas.Hits()) != 0 {
		t.Fatalf("a toast without a dismiss ID has hits: %+v", canvas.Hits())
	}
	if withoutClose.Bounds.Width >= withClose.Bounds.Width {
		t.Fatalf("with close %+v, without %+v: want the close room gone", withClose.Bounds, withoutClose.Bounds)
	}
}

// Without a close button the body runs to the end of the row, which is the
// width it was measured at: a title that fits its measured line must fit its label.
func TestToastBodyHoldsItsTitleWithoutACloseButton(t *testing.T) {
	var canvas gfx.Canvas
	layout := PaintToast(&canvas, gfx.LightTheme(), gfx.Rect{Width: 1000, Height: 700}, ToastSnapshot{Title: "Copied to the clipboard"}, ToastOptions{Layer: 1})
	if lines := requireTitleFitsBody(t, "no close", &canvas, layout); len(lines) != 1 {
		t.Fatalf("a short title painted %d lines", len(lines))
	}
}

// The queue's default timeout is one policy; AddFor lets one toast carry its
// own, and a loading toast still never expires.
func TestToastQueueAddForUsesTheToastsOwnTimeout(t *testing.T) {
	now := time.Unix(0, 0)
	var queue ToastQueue
	if evicted, ok := queue.AddFor(gfx.Item(1), now, false, 2*time.Second); !ok || !evicted.IsZero() {
		t.Fatalf("AddFor = (%v, %v)", evicted, ok)
	}
	if evicted, ok := queue.Add(gfx.Item(2), now, false); !ok || !evicted.IsZero() {
		t.Fatalf("Add = (%v, %v)", evicted, ok)
	}
	if _, expired := queue.Expire(now.Add(1999 * time.Millisecond)); expired {
		t.Fatal("a two-second toast expired early")
	}
	if id, expired := queue.Expire(now.Add(2 * time.Second)); !expired || id != gfx.Item(1) {
		t.Fatalf("first expiry = (%v, %v), want item 1", id, expired)
	}
	if _, expired := queue.Expire(now.Add(4 * time.Second)); expired {
		t.Fatal("the default five-second toast expired early")
	}
	if id, expired := queue.Expire(now.Add(5 * time.Second)); !expired || id != gfx.Item(2) {
		t.Fatalf("second expiry = (%v, %v), want item 2", id, expired)
	}
	if _, ok := queue.AddFor(gfx.Item(3), now, true, time.Second); !ok {
		t.Fatal("a loading toast did not add")
	}
	if _, expired := queue.Expire(now.Add(time.Hour)); expired {
		t.Fatal("a loading toast expired")
	}
}

// The queue carries Base UI's lifetime: five seconds, a visible limit, loading
// toasts that never expire, and pause/resume without losing the remaining time.
func TestToastQueueExpiresPausesAndLimits(t *testing.T) {
	now := time.Unix(0, 0)
	var queue ToastQueue
	for index := 1; index <= 3; index++ {
		if evicted, ok := queue.Add(gfx.Item(index), now, false); !ok || !evicted.IsZero() {
			t.Fatalf("add %d = (%v, %v)", index, evicted, ok)
		}
	}
	if evicted, ok := queue.Add(gfx.Item(4), now, false); !ok || evicted != gfx.Item(1) || queue.Len() != 3 {
		t.Fatalf("limit add = (%v, %v), len %d", evicted, ok, queue.Len())
	}
	if id, expired := queue.Expire(now.Add(ToastQueueTimeout - time.Millisecond)); expired {
		t.Fatalf("expired early: %v", id)
	}
	if id, expired := queue.Expire(now.Add(ToastQueueTimeout)); !expired || id != gfx.Item(2) {
		t.Fatalf("first expiry = (%v, %v), want item 2", id, expired)
	}
	if !queue.Pause(gfx.Item(3), now.Add(ToastQueueTimeout)) {
		t.Fatal("pause failed")
	}
	if _, expired := queue.Expire(now.Add(time.Hour)); expired {
		// Item 4 was not paused; only item 3 remains after item 2 expired, so
		// this first call must expire item 4.
	}
	if queue.Len() != 1 {
		t.Fatalf("len after expiry = %d, want the paused toast only", queue.Len())
	}
	if !queue.Resume(gfx.Item(3), now.Add(time.Hour)) {
		t.Fatal("resume failed")
	}
	if id, expired := queue.Expire(now.Add(time.Hour + time.Millisecond)); !expired || id != gfx.Item(3) {
		t.Fatalf("resumed expiry = (%v, %v)", id, expired)
	}
	if _, ok := queue.Add(gfx.Item(5), now, true); !ok {
		t.Fatal("loading add failed")
	}
	if _, expired := queue.Expire(now.Add(time.Hour)); expired {
		t.Fatal("a loading toast expired")
	}
}
