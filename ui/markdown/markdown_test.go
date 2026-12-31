package markdown_test

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	md "github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/markdown"
	"github.com/vivaui/viva/window"
)

const source = "## Restarting nginx\n\nCheck the **config** with `nginx -t`, then read the [docs](https://nginx.org/en/docs/).\n\n1. run `systemctl status nginx`\n2. restart it\n"

type model struct {
	view  markdown.State
	input window.TextInput

	target         gfx.ID
	keys, pointers int
	scrolls, texts int
	link           int
	linkOK         bool
	control        *ui.Page
	canvas         *gfx.Canvas
}

func (m *model) wire() {
	m.view.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
		m.pointers++
		m.target = event.Target
		m.link, m.linkOK = m.view.LinkIndex(event.Target)
		return gfx.EventResult{Handled: true}
	}
	m.view.Key = func(event gfx.KeyEvent) gfx.EventResult {
		m.keys++
		m.target = event.Target
		return gfx.EventResult{Handled: true}
	}
	m.view.Scroll = func(event gfx.ScrollEvent) gfx.EventResult {
		m.scrolls++
		m.target = event.Target
		return gfx.EventResult{Handled: true}
	}
	m.view.Text = func(window.TextInputContext) *window.TextInput {
		m.texts++
		return &m.input
	}
}

func (m *model) viewPage() {
	markdown.View("Answer", &m.view).FillWidth().Height(320)
}

func drawPage(page *ui.Page, canvas *gfx.Canvas, view func()) {
	canvas.Reset()
	canvas.BeginFrame()
	page.Draw(canvas, gfx.Rect{Width: 480, Height: 360}, view)
	canvas.EndFrame()
}

func hitLabelled(canvas *gfx.Canvas, label string) (gfx.Hit, bool) {
	hits := canvas.Hits()
	for i := len(hits) - 1; i >= 0; i-- {
		if hits[i].Label == label && !hits[i].ID.IsZero() {
			return hits[i], true
		}
	}
	return gfx.Hit{}, false
}

func open(t *testing.T, m *model) {
	t.Helper()
	m.wire()
	m.view.Source = source
	m.view.Style = markdown.Style{Size: 13, LineHeight: 20}
	theme := gfx.LightTheme()
	m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
	m.canvas = new(gfx.Canvas)
	drawPage(m.control, m.canvas, m.viewPage)
}

// The page declares the view, the wrapper parses and lays the source out, and
// the renderer paints its text and the control's link regions.
func TestMarkdownViewPaintsTextAndControl(t *testing.T) {
	m := new(model)
	open(t, m)

	hit, ok := hitLabelled(m.canvas, "Answer")
	if !ok {
		t.Fatal("the markdown view painted no control named Answer")
	}
	if hit.Role != gfx.RoleGroup {
		t.Fatalf("control role = %v, want group", hit.Role)
	}
	if hit.Bounds.Width != 480 || hit.Bounds.Height != 320 {
		t.Fatalf("control bounds = %+v, want a 480x320 box", hit.Bounds)
	}
	if m.view.TextLen() == 0 || m.view.Height() == 0 {
		t.Fatalf("document = %d text bytes, height %g; want a laid-out document", m.view.TextLen(), m.view.Height())
	}
	if got := m.view.SelectedText(); got != "" {
		t.Fatalf("empty selection copied %q", got)
	}
	if m.view.LinkCount() != 1 {
		t.Fatalf("link count = %d, want 1", m.view.LinkCount())
	}
	link, ok := hitLabelled(m.canvas, "docs")
	if !ok {
		t.Fatal("the renderer painted no hit region labelled docs")
	}
	if link.Role != gfx.RoleLink {
		t.Fatalf("link role = %v, want link", link.Role)
	}
	if index, ok := m.view.LinkIndex(link.ID); !ok || index != 0 {
		t.Fatalf("LinkIndex(%v) = %d, %v; want 0, true", link.ID, index, ok)
	}
	if got := m.view.Link(0); got != "https://nginx.org/en/docs/" {
		t.Fatalf("Link(0) = %q", got)
	}
	if _, ok := m.view.OffsetAt(gfx.Point{X: hit.Bounds.X + 8, Y: hit.Bounds.Y + 8}); !ok {
		t.Fatal("OffsetAt found no text after paint")
	}
}

func TestFillTablesStyleChangeRelayoutsMarkdownView(t *testing.T) {
	m := new(model)
	m.wire()
	m.view.Source = "| ID | Description |\n|--:|--:|\n| 7 | A short service description |\n"
	m.view.Style = markdown.Style{Size: 13, LineHeight: 20}
	theme := gfx.LightTheme()
	m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
	m.canvas = new(gfx.Canvas)

	tableHeaderWidth := func() float32 {
		var width float32
		for _, rectangle := range m.canvas.Rectangles() {
			if rectangle.Radius == 4 && rectangle.Color == theme.Muted {
				width = max(width, rectangle.Bounds.Width)
			}
		}
		return width
	}

	drawPage(m.control, m.canvas, m.viewPage)
	naturalWidth := tableHeaderWidth()
	if naturalWidth <= 0 || naturalWidth >= 480 {
		t.Fatalf("natural table width = %v, want a value between zero and the 480 pixel view", naturalWidth)
	}

	m.view.Style.FillTables = true
	drawPage(m.control, m.canvas, m.viewPage)
	if filledWidth := tableHeaderWidth(); filledWidth < 479.5 || filledWidth > 480.5 {
		t.Fatalf("table width after changing FillTables = %v, want 480", filledWidth)
	}
}

// Pointer, keys, the wheel and the text service reach the callbacks, and a link
// target is still routed to the control that owns the link.
func TestMarkdownViewRoutesInput(t *testing.T) {
	m := new(model)
	open(t, m)

	hit, ok := hitLabelled(m.canvas, "Answer")
	if !ok {
		t.Fatal("the markdown view painted no control named Answer")
	}
	if result := m.control.Pointer(gfx.PointerEvent{
		Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: hit.ID,
		X: hit.Bounds.X + 8, Y: hit.Bounds.Y + 8,
	}); !result.Handled || m.pointers != 1 || m.target != hit.ID {
		t.Fatalf("pointer result = %+v after %d callbacks targeting %v", result, m.pointers, m.target)
	}
	link, _ := hitLabelled(m.canvas, "docs")
	if result := m.control.Pointer(gfx.PointerEvent{
		Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: link.ID,
		X: link.Bounds.X + 1, Y: link.Bounds.Y + 1,
	}); !result.Handled || m.pointers != 2 {
		t.Fatalf("link pointer result = %+v after %d callbacks", result, m.pointers)
	}
	if !m.linkOK || m.link != 0 {
		t.Fatalf("link target = %d, %v; want link 0", m.link, m.linkOK)
	}
	if result := m.control.Key(gfx.KeyEvent{Key: gfx.KeyDown, Target: hit.ID}); !result.Handled || m.keys != 1 {
		t.Fatalf("key result = %+v after %d callbacks", result, m.keys)
	}
	if result := m.control.Wheel(gfx.ScrollEvent{Target: hit.ID, Y: 12}); !result.Handled || m.scrolls != 1 {
		t.Fatalf("wheel result = %+v after %d callbacks", result, m.scrolls)
	}
	if m.control.TextInput(window.TextInputContext{ID: hit.ID}) == nil || m.texts != 1 {
		t.Fatalf("text service got no input; callbacks = %d", m.texts)
	}
}

// A warm repaint parses nothing and lays nothing out: the wrapper caches both
// by source, style and width.
func TestMarkdownViewWarmPaintAllocatesNothing(t *testing.T) {
	m := new(model)
	open(t, m)
	if allocations := testing.AllocsPerRun(100, func() { drawPage(m.control, m.canvas, m.viewPage) }); allocations != 0 {
		t.Fatalf("warm paint allocated %v times, want 0", allocations)
	}
}

func BenchmarkMarkdownViewWarmPaint(b *testing.B) {
	m := new(model)
	m.wire()
	m.view.Source = source
	m.view.Style = markdown.Style{Size: 13, LineHeight: 20}
	theme := gfx.LightTheme()
	m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
	m.canvas = new(gfx.Canvas)
	drawPage(m.control, m.canvas, m.viewPage)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		drawPage(m.control, m.canvas, m.viewPage)
	}
}

type faceEngine struct {
	gfx.TextEngine
	factor     float32
	generation uint32
}

func (e *faceEngine) WidthFace(value string, style gfx.TextStyle) float32 {
	factor := e.factor
	if style.Face == 0 {
		factor *= 0.5
	}
	return float32(utf8.RuneCountInString(value)) * style.Size * factor
}
func (e *faceEngine) CaretFace(value string, style gfx.TextStyle, offset int) float32 {
	return e.WidthFace(value[:offset], style)
}
func (e *faceEngine) SelectionFace(dst []gfx.TextSpan, value string, style gfx.TextStyle, start, end int) []gfx.TextSpan {
	return append(dst, gfx.TextSpan{X: e.CaretFace(value, style, start), Width: e.WidthFace(value[start:end], style)})
}
func (e *faceEngine) HitFace(value string, style gfx.TextStyle, x float32) gfx.TextHit {
	for at := range value {
		if next := e.CaretFace(value, style, at); next >= x {
			return gfx.TextHit{Offset: at, X: next}
		}
	}
	return gfx.TextHit{Offset: len(value), X: e.WidthFace(value, style)}
}
func (e *faceEngine) SetFontFamily(string)   {}
func (e *faceEngine) FontGeneration() uint32 { return e.generation }

func TestLayoutKeyRelayoutsOnFaceCodeSizeTabWidthHeadingAlignAndFontGeneration(t *testing.T) {
	t.Run("Face", func(t *testing.T) {
		m := new(model)
		m.wire()
		m.view.Source = "Alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron"
		m.view.Style = markdown.Style{Size: 16, LineHeight: 24}
		theme := gfx.LightTheme()
		m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
		engine := &faceEngine{TextEngine: gfx.ReferenceTextEngine(), factor: 0.8}
		m.canvas = new(gfx.Canvas)
		m.canvas.SetTextEngine(engine)

		drawPage(m.control, m.canvas, m.viewPage)
		beforeHeight := m.view.Height()

		m.view.Style.Face = gfx.FontFamily("Test Serif")
		drawPage(m.control, m.canvas, m.viewPage)
		if m.view.Height() <= beforeHeight {
			t.Fatalf("changing Style.Face did not trigger relayout: height %v <= %v", m.view.Height(), beforeHeight)
		}
		foundFace := false
		for _, text := range m.canvas.Texts() {
			if !text.Style.Mono && text.Style.Face == m.view.Style.Face {
				foundFace = true
				break
			}
		}
		if !foundFace {
			t.Fatal("painted text did not use updated Style.Face")
		}
	})

	t.Run("CodeSize", func(t *testing.T) {
		m := new(model)
		m.wire()
		m.view.Source = "```go\nfmt.Println(\"hello\")\n```"
		m.view.Style = markdown.Style{Size: 13, LineHeight: 20}
		theme := gfx.LightTheme()
		m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
		m.canvas = new(gfx.Canvas)

		drawPage(m.control, m.canvas, m.viewPage)
		beforeHeight := m.view.Height()

		m.view.Style.CodeSize = 24
		drawPage(m.control, m.canvas, m.viewPage)
		if m.view.Height() <= beforeHeight {
			t.Fatalf("changing Style.CodeSize did not trigger relayout: height %v <= %v", m.view.Height(), beforeHeight)
		}
		foundCode := false
		for _, text := range m.canvas.Texts() {
			if text.Style.Mono && text.Style.Size == 24 {
				foundCode = true
				break
			}
		}
		if !foundCode {
			t.Fatal("painted code did not use updated Style.CodeSize")
		}
	})

	t.Run("TabWidth", func(t *testing.T) {
		m := new(model)
		m.wire()
		m.view.Source = "```go\na\tb\n```"
		m.view.Style = markdown.Style{Size: 13, LineHeight: 20, TabWidth: 2}
		theme := gfx.LightTheme()
		m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
		m.canvas = new(gfx.Canvas)

		hasCode := func(want string) bool {
			for _, text := range m.canvas.Texts() {
				if text.Style.Mono && text.Value == want {
					return true
				}
			}
			return false
		}

		drawPage(m.control, m.canvas, m.viewPage)
		if !hasCode("a b") {
			t.Fatal("initial TabWidth=2 did not render 2-cell tab")
		}

		m.view.Style.TabWidth = 8
		drawPage(m.control, m.canvas, m.viewPage)
		if !hasCode("a       b") {
			t.Fatal("changing Style.TabWidth=8 did not trigger relayout")
		}
	})

	t.Run("HeadingAlign", func(t *testing.T) {
		m := new(model)
		m.wire()
		m.view.Source = "# Title"
		m.view.Style = markdown.Style{Size: 14, LineHeight: 20, HeadingAlign: md.AlignLeft}
		theme := gfx.LightTheme()
		m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
		m.canvas = new(gfx.Canvas)

		titleX := func() float32 {
			for _, text := range m.canvas.Texts() {
				if strings.Contains(text.Value, "Title") {
					return text.Bounds.X
				}
			}
			t.Fatal("heading text not painted")
			return 0
		}

		drawPage(m.control, m.canvas, m.viewPage)
		leftX := titleX()

		m.view.Style.HeadingAlign = md.AlignCenter
		drawPage(m.control, m.canvas, m.viewPage)
		centerX := titleX()
		if math.Abs(float64(centerX-leftX)) < 20 {
			t.Fatalf("changing Style.HeadingAlign did not trigger relayout: leftX=%v centerX=%v", leftX, centerX)
		}
	})

	t.Run("FontGeneration", func(t *testing.T) {
		m := new(model)
		m.wire()
		m.view.Source = "Alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron"
		m.view.Style = markdown.Style{Size: 16, LineHeight: 24, Face: gfx.FontFamily("Test Serif")}
		theme := gfx.LightTheme()
		m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
		engine := &faceEngine{TextEngine: gfx.ReferenceTextEngine(), factor: 0.4}
		m.canvas = new(gfx.Canvas)
		m.canvas.SetTextEngine(engine)

		drawPage(m.control, m.canvas, m.viewPage)
		beforeHeight := m.view.Height()

		engine.factor = 1.0
		engine.generation++
		drawPage(m.control, m.canvas, m.viewPage)
		if m.view.Height() <= beforeHeight {
			t.Fatalf("bumping FontGeneration did not trigger relayout: height %v <= %v", m.view.Height(), beforeHeight)
		}
	})
}

func TestAutoHeightInColumnAndScroll(t *testing.T) {
	longSource := strings.Repeat("Paragraph with enough words to wrap across multiple lines inside narrow containers.\n\n", 12)
	theme := gfx.LightTheme()

	t.Run("Column", func(t *testing.T) {
		var view markdown.State
		view.Source = longSource
		view.Style = markdown.Style{Size: 13, LineHeight: 20}
		view.AutoHeight = true
		var after ui.Box
		var page *ui.Page
		declare := func() {
			ui.Column().Fill().Gap(12).Children(func() {
				markdown.View("Answer", &view)
				after = ui.Text("After")
			})
		}
		page = ui.NewPage(ui.PageConfig{View: declare, Theme: &theme})
		canvas := new(gfx.Canvas)
		drawAt := func(width float32) gfx.Hit {
			canvas.Reset()
			canvas.BeginFrame()
			page.Draw(canvas, gfx.Rect{Width: width, Height: 400}, declare)
			canvas.EndFrame()
			hit, ok := hitLabelled(canvas, "Answer")
			if !ok {
				t.Fatal("auto-height markdown view painted no control named Answer")
			}
			return hit
		}

		wide := drawAt(480)
		wantWide := view.Height()
		if wantWide <= 0 || math.Abs(float64(wide.Bounds.Height-wantWide)) > 0.5 {
			t.Fatalf("column wide height = %v, want %v", wide.Bounds.Height, wantWide)
		}
		if got, want := after.Rect().Y, wide.Bounds.Y+wide.Bounds.Height+12; math.Abs(float64(got-want)) > 0.5 {
			t.Fatalf("sibling Y = %v, want %v after auto-height markdown", got, want)
		}

		// Narrowing the container re-measures and grows the intrinsic height.
		narrow := drawAt(220)
		wantNarrow := view.Height()
		if wantNarrow <= wantWide || math.Abs(float64(narrow.Bounds.Height-wantNarrow)) > 0.5 {
			t.Fatalf("narrowed column height = %v (laid out %v), want > %v", narrow.Bounds.Height, wantNarrow, wantWide)
		}

		// Changing Style.Size re-measures and updates the intrinsic height.
		view.Style.Size = 20
		view.Style.LineHeight = 30
		larger := drawAt(220)
		wantLarger := view.Height()
		if wantLarger <= wantNarrow || math.Abs(float64(larger.Bounds.Height-wantLarger)) > 0.5 {
			t.Fatalf("larger style height = %v (laid out %v), want > %v", larger.Bounds.Height, wantLarger, wantNarrow)
		}

		// Warm paint allocates nothing in AutoHeight mode.
		if allocs := testing.AllocsPerRun(100, func() { drawAt(220) }); allocs != 0 {
			t.Fatalf("auto-height column warm paint allocated %v times, want 0", allocs)
		}
	})

	t.Run("Scroll", func(t *testing.T) {
		var view markdown.State
		view.Source = longSource
		view.Style = markdown.Style{Size: 13, LineHeight: 20}
		view.AutoHeight = true
		var area, mdBox ui.Box
		declare := func() {
			area = ui.ScrollAt(0).Width(320).Height(180).Children(func() {
				mdBox = markdown.View("Answer", &view)
			})
		}
		page := ui.NewPage(ui.PageConfig{View: declare, Theme: &theme})
		canvas := new(gfx.Canvas)
		drawScroll := func() {
			canvas.Reset()
			canvas.BeginFrame()
			page.Draw(canvas, gfx.Rect{Width: 480, Height: 360}, declare)
			canvas.EndFrame()
		}
		drawScroll()

		if _, ok := hitLabelled(canvas, "Answer"); !ok {
			t.Fatal("auto-height markdown view inside scroll painted no control")
		}
		if math.Abs(float64(mdBox.Rect().Height-view.Height())) > 0.5 {
			t.Fatalf("scroll child rect height = %v, want %v", mdBox.Rect().Height, view.Height())
		}
		scrollState := area.ScrollState()
		if scrollState.Content < view.Height()-0.5 || scrollState.Max() <= 0 {
			t.Fatalf("scroll content = %v (max %v), want >= %v with positive scroll range", scrollState.Content, scrollState.Max(), view.Height())
		}

		if allocs := testing.AllocsPerRun(100, drawScroll); allocs != 0 {
			t.Fatalf("auto-height scroll warm paint allocated %v times, want 0", allocs)
		}
	})

	t.Run("ZeroWidthAndInput", func(t *testing.T) {
		m := new(model)
		m.wire()
		m.view.Source = source
		m.view.Style = markdown.Style{Size: 13, LineHeight: 20}
		m.view.AutoHeight = true
		var mdBox ui.Box
		declare := func() {
			ui.Column().Fill().Children(func() {
				mdBox = markdown.View("Answer", &m.view)
			})
		}
		m.control = ui.NewPage(ui.PageConfig{View: declare, Theme: &theme})
		m.canvas = new(gfx.Canvas)

		// Zero width produces zero height without using stale layout height.
		m.canvas.Reset()
		m.canvas.BeginFrame()
		m.control.Draw(m.canvas, gfx.Rect{Width: 0, Height: 360}, declare)
		m.canvas.EndFrame()
		if h := mdBox.Rect().Height; h != 0 {
			t.Fatalf("zero-width auto-height = %v, want 0", h)
		}

		drawPage(m.control, m.canvas, declare)
		link, ok := hitLabelled(m.canvas, "docs")
		if !ok {
			t.Fatal("auto-height mode painted no link hit")
		}
		if res := m.control.Pointer(gfx.PointerEvent{
			Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: link.ID,
			X: link.Bounds.X + 1, Y: link.Bounds.Y + 1,
		}); !res.Handled || !m.linkOK || m.link != 0 {
			t.Fatalf("auto-height link pointer = %+v, linkOK=%v link=%d", res, m.linkOK, m.link)
		}
	})
}

func TestExplicitHeightAndFillPreserveOffsetBehavior(t *testing.T) {
	longSource := "First line\n\n" + strings.Repeat("Middle line\n\n", 16) + "Last line\n"
	theme := gfx.LightTheme()

	for _, tc := range []struct {
		name       string
		autoHeight bool
		fill       bool
	}{
		{name: "ExplicitHeight", autoHeight: false, fill: false},
		{name: "Fill", autoHeight: false, fill: true},
		{name: "ExplicitHeightWithAutoHeight", autoHeight: true, fill: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var view markdown.State
			view.Source = longSource
			view.Style = markdown.Style{Size: 13, LineHeight: 20}
			view.AutoHeight = tc.autoHeight

			declare := func() {
				box := markdown.View("Answer", &view)
				if tc.fill {
					box.Fill()
				} else {
					box.FillWidth().Height(120)
				}
			}
			page := ui.NewPage(ui.PageConfig{View: declare, Theme: &theme})
			canvas := new(gfx.Canvas)
			draw := func() {
				canvas.Reset()
				canvas.BeginFrame()
				page.Draw(canvas, gfx.Rect{Width: 480, Height: 200}, declare)
				canvas.EndFrame()
			}

			firstY := func() float32 {
				for _, text := range canvas.Texts() {
					if strings.Contains(text.Value, "First") {
						return text.Bounds.Y
					}
				}
				return float32(math.NaN())
			}

			draw()
			hit, ok := hitLabelled(canvas, "Answer")
			if !ok {
				t.Fatal("markdown view painted no control")
			}
			wantH := float32(120)
			if tc.fill {
				wantH = 200
			}
			if hit.Bounds.Height != wantH {
				t.Fatalf("control height = %v, want %v", hit.Bounds.Height, wantH)
			}
			if view.Height() <= wantH {
				t.Fatalf("document height %v not taller than viewport %v", view.Height(), wantH)
			}
			y0 := firstY()
			if math.IsNaN(float64(y0)) {
				t.Fatal("first line not painted at Offset=0")
			}

			view.Offset = 40
			draw()
			if y1 := firstY(); !math.IsNaN(float64(y1)) {
				if math.Abs(float64((y0-y1)-40)) > 0.5 {
					t.Fatalf("Offset=40 shifted first line from %v to %v, want delta 40", y0, y1)
				}
			}
			// Verify clipping: no painted text extends well past the viewport bottom.
			for _, text := range canvas.Texts() {
				if text.Bounds.Y >= hit.Bounds.Y+hit.Bounds.Height {
					t.Fatalf("text %q painted below clipped bounds %+v at %+v", text.Value, hit.Bounds, text.Bounds)
				}
			}
		})
	}
}

func TestMarkdownViewPrebuiltDocument(t *testing.T) {
	var doc1 md.Document
	doc1.AppendParagraph(0, 0, []md.Span{
		{Text: "See "},
		{Text: "[[Alpha]]", Link: "note://alpha"},
		{Text: " and "},
		{Text: "#tag", Link: "#sec"},
	})
	var doc2 md.Document
	doc2.AppendHeading(0, 2, []md.Span{{Text: "Second Doc"}})
	doc2.AppendParagraph(0, 0, []md.Span{{Text: "Updated body"}})

	m := new(model)
	m.wire()
	m.view.Source = "Fallback source"
	m.view.Document = &doc1
	m.view.Style = markdown.Style{Size: 13, LineHeight: 20}
	theme := gfx.LightTheme()
	m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
	m.canvas = new(gfx.Canvas)

	drawPage(m.control, m.canvas, m.viewPage)
	if got := m.view.PlainText(); got != "See [[Alpha]] and #tag" {
		t.Fatalf("PlainText = %q, want prebuilt doc1", got)
	}
	if m.view.LinkCount() != 2 || m.view.Link(0) != "note://alpha" || m.view.Link(1) != "#sec" {
		t.Fatalf("links = %d (%q, %q)", m.view.LinkCount(), m.view.Link(0), m.view.Link(1))
	}
	linkHit, ok := hitLabelled(m.canvas, "[[Alpha]]")
	if !ok || linkHit.Role != gfx.RoleLink {
		t.Fatalf("link hit = %+v, %v", linkHit, ok)
	}
	if idx, ok := m.view.LinkIndex(linkHit.ID); !ok || idx != 0 {
		t.Fatalf("LinkIndex = %d, %v; want 0, true", idx, ok)
	}

	// Warm paint with pre-built Document allocates nothing.
	if allocs := testing.AllocsPerRun(50, func() { drawPage(m.control, m.canvas, m.viewPage) }); allocs != 0 {
		t.Fatalf("warm paint with Document allocated %v times, want 0", allocs)
	}

	// Mutating Document in place and calling Relayout updates the view.
	doc1.AppendParagraph(0, 0, []md.Span{{Text: "Appended line"}})
	m.view.Relayout()
	drawPage(m.control, m.canvas, m.viewPage)
	if got := m.view.PlainText(); !strings.Contains(got, "Appended line") {
		t.Fatalf("PlainText after Relayout = %q, want Appended line", got)
	}

	// Changing Document pointer triggers relayout.
	m.view.Document = &doc2
	drawPage(m.control, m.canvas, m.viewPage)
	if got := m.view.PlainText(); got != "Second Doc\nUpdated body" {
		t.Fatalf("PlainText after switching Document = %q", got)
	}
	if m.view.LinkCount() != 0 {
		t.Fatalf("LinkCount after switching Document = %d, want 0", m.view.LinkCount())
	}

	// Switching Document back to nil falls back to Source.
	m.view.Document = nil
	drawPage(m.control, m.canvas, m.viewPage)
	if got := m.view.PlainText(); got != "Fallback source" {
		t.Fatalf("PlainText after clearing Document = %q, want Fallback source", got)
	}
}

func TestMarkdownViewPrebuiltDocumentAutoHeight(t *testing.T) {
	var doc md.Document
	for range 8 {
		doc.AppendParagraph(0, 0, []md.Span{{Text: "Prebuilt paragraph with enough words to wrap across multiple lines in a narrow container."}})
	}
	var view markdown.State
	view.Document = &doc
	view.Style = markdown.Style{Size: 13, LineHeight: 20}
	view.AutoHeight = true
	theme := gfx.LightTheme()
	var after ui.Box
	declare := func() {
		ui.Column().Fill().Gap(10).Children(func() {
			markdown.View("Doc", &view)
			after = ui.Text("After")
		})
	}
	page := ui.NewPage(ui.PageConfig{View: declare, Theme: &theme})
	canvas := new(gfx.Canvas)
	draw := func() {
		canvas.Reset()
		canvas.BeginFrame()
		page.Draw(canvas, gfx.Rect{Width: 260, Height: 600}, declare)
		canvas.EndFrame()
	}
	draw()
	hit, ok := hitLabelled(canvas, "Doc")
	if !ok {
		t.Fatal("auto-height prebuilt doc painted no control")
	}
	if view.Height() <= 0 || math.Abs(float64(hit.Bounds.Height-view.Height())) > 0.5 {
		t.Fatalf("height = %v, want %v", hit.Bounds.Height, view.Height())
	}
	if got, want := after.Rect().Y, hit.Bounds.Y+hit.Bounds.Height+10; math.Abs(float64(got-want)) > 0.5 {
		t.Fatalf("sibling Y = %v, want %v", got, want)
	}
	if allocs := testing.AllocsPerRun(50, draw); allocs != 0 {
		t.Fatalf("auto-height prebuilt document warm paint allocated %v times, want 0", allocs)
	}
}

func TestMarkdownViewParseOptions(t *testing.T) {
	m := new(model)
	m.wire()
	m.view.Source = "first [rel](./a.md)\n\nsecond [app](note://1)"
	m.view.ParseOptions = md.ParseOptions{
		AllowLink: func(dest string) bool { return strings.HasPrefix(dest, "./") },
	}
	m.view.Style = markdown.Style{Size: 13, LineHeight: 20}
	theme := gfx.LightTheme()
	m.control = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
	m.canvas = new(gfx.Canvas)

	drawPage(m.control, m.canvas, m.viewPage)
	if m.view.LinkCount() != 1 || m.view.Link(0) != "./a.md" {
		t.Fatalf("links = %d (%q), want 1 (./a.md)", m.view.LinkCount(), m.view.Link(0))
	}
	if allocs := testing.AllocsPerRun(50, func() { drawPage(m.control, m.canvas, m.viewPage) }); allocs != 0 {
		t.Fatalf("warm paint with ParseOptions allocated %v times, want 0", allocs)
	}

	// A prepared document's relayout must leave the Source parse invalidated.
	var prepared md.Document
	prepared.AppendParagraph(0, 0, []md.Span{{Text: "Prepared text"}})
	m.view.Document = &prepared
	drawPage(m.control, m.canvas, m.viewPage)

	m.view.ParseOptions.AllowLink = func(dest string) bool { return strings.HasPrefix(dest, "note://") }
	m.view.Relayout()
	drawPage(m.control, m.canvas, m.viewPage)
	if got := m.view.PlainText(); got != "Prepared text" {
		t.Fatalf("PlainText before returning to Source = %q, want Prepared text", got)
	}
	m.view.Document = nil
	drawPage(m.control, m.canvas, m.viewPage)
	if m.view.LinkCount() != 1 || m.view.Link(0) != "note://1" {
		t.Fatalf("links after Relayout = %d (%q), want 1 (note://1)", m.view.LinkCount(), m.view.Link(0))
	}
}

func TestMarkdownViewRelayoutsWhenHeadingAndVisibilityCallbacksAreInstalled(t *testing.T) {
	state := markdown.State{Source: "# Heading\n\nBody"}
	canvas := new(gfx.Canvas)
	state.Measure(canvas, 400)
	if _, ok := state.View.BlockAnchorTop(1); !ok {
		t.Fatal("body missing before fold")
	}
	state.Style.BlockHidden = func(index int) bool { return index == 1 }
	state.Measure(canvas, 400)
	if _, ok := state.View.BlockAnchorTop(1); ok {
		t.Fatal("body is still laid out after installing BlockHidden")
	}
	state.Style.BlockHidden = nil
	state.Measure(canvas, 400)
	if _, ok := state.View.BlockAnchorTop(1); !ok {
		t.Fatal("body did not return after clearing BlockHidden")
	}
	calls := 0
	state.Style.HeadingBlock = func(int) components.MarkdownHeadingStyle {
		calls++
		return components.MarkdownHeadingStyle{Prefix: "1"}
	}
	state.Measure(canvas, 400)
	if calls != 1 {
		t.Fatalf("heading callback called %d times after installation, want once", calls)
	}
}
