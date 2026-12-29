package ui_test

import (
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type memoRow struct {
	ID      int
	Name    string
	done    bool
	version uint64
}

type memoModel struct {
	rows  []memoRow
	calls int // how many times a row was declared
	top   string
	// fns are the rows' functions, made once: the tests drive the same rows
	// across paints.
	fns []func()
}

func newMemoModel(n int) *memoModel {
	m := &memoModel{}
	for i := range n {
		m.rows = append(m.rows, memoRow{ID: i, Name: "host " + strconv.Itoa(i), version: 1})
	}
	m.fns = make([]func(), len(m.rows))
	for i := range m.rows {
		r := &m.rows[i]
		m.fns[i] = func() { m.row(r) }
	}
	return m
}

func (m *memoModel) row(r *memoRow) {
	m.calls++
	ui.Row().Pad(8).Gap(8).Children(func() {
		ui.Text(r.Name)
		ui.Checkbox(&r.done, "")
		ui.Button("Open")
	})
}

func (m *memoModel) View() {
	ui.Column().Fill().Gap(4).Children(func() {
		if m.top != "" {
			ui.Text(m.top).Height(30)
		}
		for i := range m.rows {
			r := &m.rows[i]
			ui.KeyInt(r.ID)
			ui.MemoOn(r.version, m.fns[i])
		}
	})
}

type memoPage struct {
	page    *ui.Page
	Surface *gfx.Canvas
}

func newMemoPage() *memoPage { return newMemoPageWith(ui.PageConfig{}) }

func newMemoPageWith(config ui.PageConfig) *memoPage {
	canvas := benchCanvas()
	canvas.KeepPrevious(true)
	if config.Theme == nil {
		config.Theme = &pageTheme
	}
	return &memoPage{page: ui.NewPage(config), Surface: canvas}
}

func (mp *memoPage) draw(View func()) { drawPage(mp.page, mp.Surface, View) }

type painted struct {
	Rectangles []gfx.Rectangle
	Texts      []gfx.Text
	Hits       []gfx.Hit
	HitTexts   []gfx.HitText
}

func (mp *memoPage) output() painted {
	canvas := mp.Surface
	hits := append([]gfx.Hit(nil), canvas.Hits()...)
	texts := make([]gfx.HitText, len(hits))
	for index := range hits {
		texts[index], _ = canvas.HitText(&hits[index])
		texts[index].Placement = nil // the placement is the caller's, not something replay copies
		hits[index].Text = 0         // the side entries are compared through HitTexts
	}
	return painted{
		append([]gfx.Rectangle(nil), canvas.Rectangles()...),
		append([]gfx.Text(nil), canvas.Texts()...),
		hits, texts,
	}
}

// What a page paints with its rows copied is what it paints declaring them.
func TestMemoCopyEqualsDeclaring(t *testing.T) {
	m := newMemoModel(20)
	fresh := newMemoPage()
	fresh.draw(m.View)
	want := fresh.output()

	cached := newMemoPage()
	cached.draw(m.View)
	m.calls = 0
	cached.draw(m.View)
	if m.calls != 0 {
		t.Fatalf("%d rows were declared in a paint where nothing changed", m.calls)
	}
	if got := cached.output(); !reflect.DeepEqual(got, want) {
		t.Fatal("the copied page differs from the declared one")
	}
	cached.draw(m.View) // a copy of a copy
	if got := cached.output(); !reflect.DeepEqual(got, want) {
		t.Fatal("the page copied twice differs from the declared one")
	}
}

func TestMemoDeclaresAgainWhenTheVersionChanges(t *testing.T) {
	m := newMemoModel(5)
	mp := newMemoPage()
	mp.draw(m.View)
	mp.draw(m.View)
	m.rows[2].Name, m.rows[2].version = "renamed", 2
	m.calls = 0
	mp.draw(m.View)
	if m.calls != 1 {
		t.Fatalf("%d rows declared after one row's version changed, want 1", m.calls)
	}
	if !strings.Contains(textsOf(mp.Surface), "renamed") {
		t.Fatal("the changed row does not show its new text")
	}
}

// A row added above moves the rows under it: they are copied moved, and what is
// painted is what declaring them gives.
func TestMemoRowsMoveWithoutBeingDeclared(t *testing.T) {
	m := newMemoModel(10)
	mp := newMemoPage()
	mp.draw(m.View)
	mp.draw(m.View)
	m.top = "a heading above the rows"
	m.calls = 0
	mp.draw(m.View)
	if m.calls != 0 {
		t.Fatalf("%d rows were declared after only moving", m.calls)
	}
	fresh := newMemoPage()
	fresh.draw(m.View)
	if !reflect.DeepEqual(mp.output(), fresh.output()) {
		t.Fatal("the moved copies differ from the rows declared there")
	}
}

// Rows in a Scroll are copied as rows outside one are: the scroll area's clip is
// opened as the page paints, after the Memo decides, and the copy checks it.
// Rows the area scrolls are copied moved, and show as rows declared there.
func TestMemoRowsInAScrollAreCopied(t *testing.T) {
	m := newMemoModel(12)
	offset := float32(0)
	view := func() {
		area := ui.Scroll().FillWidth().Height(200)
		area.ScrollState().ScrollTo(offset)
		area.Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(r.ID)
				ui.MemoOn(r.version, func() { m.row(r) })
			}
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	mp.draw(view)
	m.calls = 0
	mp.draw(view)
	if m.calls != 0 {
		t.Fatalf("%d rows in the Scroll were declared, not copied", m.calls)
	}
	offset = 4 // within the rows, so each moves under the clip without leaving it
	mp.draw(view)
	mp.draw(view)
	fresh := newMemoPage()
	fresh.draw(view)
	fresh.draw(view)
	if !reflect.DeepEqual(mp.output(), fresh.output()) {
		t.Fatal("the rows copied in the Scroll differ from the rows declared there")
	}
}

func TestMemoDeclaresAgainWhenTheWindowResizes(t *testing.T) {
	m := newMemoModel(5)
	mp := newMemoPage()
	mp.draw(m.View)
	mp.draw(m.View)
	m.calls = 0
	mp.Surface.Reset()
	mp.Surface.BeginFrame()
	mp.page.Draw(mp.Surface, gfx.Rect{Width: 500, Height: 400}, m.View)
	mp.Surface.EndFrame()
	if m.calls != 5 {
		t.Fatalf("%d rows declared after a resize, want 5", m.calls)
	}
}

// Through a window: clicks, focus and typing reach the controls of a copied row,
// and its names stay the same across copies.
func TestMemoRowsStayInteractive(t *testing.T) {
	m := newMemoModel(3)
	opened := -1
	view := func() {
		ui.Column().Fill().Gap(4).Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(r.ID)
				ui.MemoOn(r.version, func() {
					ui.Row().Gap(8).Children(func() {
						ui.Checkbox(&r.done, r.Name)
						if ui.Button("Open " + r.Name).Clicked() {
							opened = r.ID
						}
					})
				})
			}
		})
	}
	d := openPage(t, view)
	ids := map[string]gfx.ID{}
	for _, hit := range d.driver.Snapshot().Hits {
		ids[hit.Label] = hit.ID
	}
	for range 3 {
		d.repaint()
	}
	for _, hit := range d.driver.Snapshot().Hits {
		if id, ok := ids[hit.Label]; ok && id != hit.ID {
			t.Fatalf("%q changed its name across copies", hit.Label)
		}
	}
	d.click("Open host 1")
	if opened != 1 {
		t.Fatalf("opened %d", opened)
	}
	d.click("host 2")
	if !m.rows[2].done {
		t.Fatal("a checkbox in a copied row did not take its click")
	}
	d.key(gfx.KeySpace)
	if m.rows[2].done {
		t.Fatal("the focused checkbox of a row did not take the key")
	}
}

func TestMemoCheckCatchesAValueThatMissesAChange(t *testing.T) {
	m := newMemoModel(3)
	mp := newMemoPageWith(ui.PageConfig{MemoCheck: true})
	mp.draw(m.View)
	m.rows[1].Name = "changed without a new value"
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "MemoCheck") {
			t.Fatalf("recover() = %v, want MemoCheck to report the row", r)
		}
	}()
	mp.draw(m.View)
}

func TestMemoValueSnapshotDeclaresAgainOnChange(t *testing.T) {
	m := newMemoModel(5)
	mp := newMemoPage()
	view := func() {
		ui.Column().Fill().Gap(4).Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(r.ID)
				ui.MemoOn(*r, func() { m.row(r) })
			}
		})
	}
	mp.draw(view)
	mp.draw(view)
	m.rows[2].Name = "renamed"
	m.calls = 0
	mp.draw(view)
	if m.calls != 1 {
		t.Fatalf("%d rows declared after one row's value changed, want 1", m.calls)
	}
	if !strings.Contains(textsOf(mp.Surface), "renamed") {
		t.Fatal("the changed row does not show its new text")
	}
}

func TestMemoValueSnapshotSteadyPaintAllocatesNothing(t *testing.T) {
	m := newMemoModel(100)
	mp := newMemoPage()
	view := func() {
		ui.Column().Fill().Gap(4).Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(r.ID)
				ui.MemoOn(*r, m.fns[i])
			}
		})
	}
	for range 3 {
		mp.draw(view)
	}
	if allocs := testing.AllocsPerRun(30, func() { mp.draw(view) }); allocs != 0 {
		t.Fatalf("a steady value-snapshot page allocates %v times", allocs)
	}
}

func TestMemoDeclaresAgainWhenTheThemeChanges(t *testing.T) {
	m := newMemoModel(3)
	theme := gfx.LightTheme()
	mp := newMemoPageWith(ui.PageConfig{Theme: &theme})
	mp.draw(m.View)
	mp.draw(m.View)
	m.calls = 0
	theme = gfx.DarkTheme()
	mp.draw(m.View)
	if m.calls != 3 {
		t.Fatalf("%d rows declared after the theme changed, want 3", m.calls)
	}
}

func TestMemoDeclaresAgainWhenTheScaleChanges(t *testing.T) {
	m := newMemoModel(3)
	mp := newMemoPage()
	mp.draw(m.View)
	mp.draw(m.View)
	m.calls = 0
	mp.Surface.SetPixelScale(3)
	mp.draw(m.View)
	if m.calls != 3 {
		t.Fatalf("%d rows declared after the scale changed, want 3", m.calls)
	}
}

func TestMemoDeclaresAgainWhenTheInheritedOpacityChanges(t *testing.T) {
	m := newMemoModel(3)
	mp := newMemoPage()
	opacity := float32(1)
	view := func() {
		ui.Column().Opacity(opacity).Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(r.ID)
				ui.MemoOn(r.version, func() { m.row(r) })
			}
		})
	}
	mp.draw(view)
	mp.draw(view)
	m.calls = 0
	opacity = 0.5
	mp.draw(view)
	if m.calls != 3 {
		t.Fatalf("%d rows declared after the inherited opacity changed, want 3", m.calls)
	}
}

// fontGenerationEngine is a reference text engine with a generation a test moves.
type fontGenerationEngine struct {
	gfx.TextEngine
	generation uint32
}

func (e *fontGenerationEngine) SetFontFamily(string) {}

func (e *fontGenerationEngine) FontGeneration() uint32 { return e.generation }

func TestMemoDeclaresAgainWhenTheFontGenerationChanges(t *testing.T) {
	m := newMemoModel(3)
	mp := newMemoPage()
	engine := &fontGenerationEngine{TextEngine: gfx.ReferenceTextEngine(), generation: 1}
	mp.Surface.SetTextEngine(engine)
	mp.draw(m.View)
	mp.draw(m.View)
	m.calls = 0
	engine.generation++
	mp.draw(m.View)
	if m.calls != 3 {
		t.Fatalf("%d rows declared after the font generation changed, want 3", m.calls)
	}
}

// What a Memo cannot keep is what a copied part would lose. The controls that
// keep state by identity are retained now; a Dialog's root content is declared
// outside its parts, so it is still refused rather than silently dropped.
func TestMemoRejectsWhatItCannotKeep(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "not retained") {
			t.Fatalf("recover() = %v", r)
		}
	}()
	mp := newMemoPage()
	mp.draw(func() {
		ui.MemoOn(1, func() {
			ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900)}).Children(func() {
				ui.Text("Direct content")
			})
		})
	})
}

func TestMemoSteadyPaintAllocatesNothing(t *testing.T) {
	m := newMemoModel(100)
	mp := newMemoPage()
	for range 3 {
		mp.draw(m.View)
	}
	if allocs := testing.AllocsPerRun(30, func() { mp.draw(m.View) }); allocs != 0 {
		t.Fatalf("a steady memoized page allocates %v times", allocs)
	}
}

// Rows that come and go leave nothing behind.
func TestMemoRetainedHeapStaysFlat(t *testing.T) {
	mp := newMemoPage()
	m := newMemoModel(30)
	heap := func() uint64 {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}
	page := 0
	view := func() {
		ui.Column().Fill().Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(page*30 + i)
				ui.MemoOn(1, func() { m.row(r) })
			}
		})
	}
	for page = range 100 {
		mp.draw(view)
	}
	before := heap()
	for page = 100; page < 2_100; page++ {
		mp.draw(view)
	}
	if after := heap(); after > before+256<<10 {
		t.Fatalf("the heap grew from %d to %d bytes over 60,000 rows", before, after)
	}
}

func textsOf(Surface *gfx.Canvas) string {
	var b strings.Builder
	for _, text := range Surface.Texts() {
		b.WriteString(text.Value)
		b.WriteByte('\n')
	}
	return b.String()
}

func BenchmarkRows200Declared(b *testing.B) {
	m := newMemoModel(200)
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	view := func() {
		ui.Column().Fill().Gap(4).Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(r.ID)
				ui.Row().Children(func() { m.row(r) })
			}
		})
	}
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, view)
	}
}

func BenchmarkRows200Memo(b *testing.B) {
	m := newMemoModel(200)
	mp := newMemoPage()
	mp.draw(m.View)
	b.ReportAllocs()
	for b.Loop() {
		mp.draw(m.View)
	}
}

// The same list, each row memoized by the value itself rather than a counter.
func BenchmarkRows200MemoValue(b *testing.B) {
	m := newMemoModel(200)
	mp := newMemoPage()
	view := func() {
		ui.Column().Fill().Gap(4).Children(func() {
			for i := range m.rows {
				r := &m.rows[i]
				ui.KeyInt(r.ID)
				ui.MemoOn(*r, func() { m.row(r) })
			}
		})
	}
	mp.draw(view)
	b.ReportAllocs()
	for b.Loop() {
		mp.draw(view)
	}
}

// One row of two hundred changes in every paint.
func BenchmarkRows200MemoOneChanging(b *testing.B) {
	m := newMemoModel(200)
	mp := newMemoPage()
	mp.draw(m.View)
	b.ReportAllocs()
	for b.Loop() {
		m.rows[7].version++
		mp.draw(m.View)
	}
}

// The whole list in one Memo, each row in its own: an unchanged list is one copy.
func BenchmarkRows200MemoList(b *testing.B) {
	m := newMemoModel(200)
	mp := newMemoPage()
	var version uint64 = 1
	view := func() {
		ui.Column().Fill().Children(func() {
			ui.MemoOn(version, func() { m.View() })
		})
	}
	mp.draw(view)
	b.ReportAllocs()
	for b.Loop() {
		mp.draw(view)
	}
}

func TestSettledEachFollowsTextMetrics(t *testing.T) {
	mp := newMemoPage()
	engine := &fontGenerationEngine{TextEngine: gfx.ReferenceTextEngine(), generation: 1}
	mp.Surface.SetTextEngine(engine)
	items := lazyItems(400)
	lastCalls := 0
	view := func() {
		ui.Scroll().Size(300, 200).Children(func() {
			ui.Each(items, lazyKey, func(it lazyItem) {
				if it.ID == 399 {
					lastCalls++
				}
				ui.Text(it.Label).Height(30)
			})
		})
	}
	for _, change := range []func(){func() { engine.generation++ }, func() { mp.Surface.SetPixelScale(mp.Surface.PixelScale() + 1) }} {
		for range 4 {
			mp.draw(view)
		}
		lastCalls = 0
		mp.draw(view)
		if lastCalls != 0 {
			t.Fatal("last row did not settle")
		}
		change()
		mp.draw(view)
		if lastCalls == 0 {
			t.Fatal("old measurements survived a text metric change")
		}
	}
}
