//go:build darwin || linux

package capi_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

var (
	contentOnce sync.Once
	contentLib  library
	contentErr  error
	contentSyms = map[string]uintptr{}
)

// buildContentClient compiles testdata/viva_content_client.c into its own
// shared library. The acceptance client viva_client.c stays untouched.
func buildContentClient() (library, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return library{}, fmt.Errorf("no shared library form implemented for %s", runtime.GOOS)
	}
	root, err := filepath.Abs(".")
	if err != nil {
		return library{}, err
	}
	dir, err := os.MkdirTemp("", "viva-capi-content-")
	if err != nil {
		return library{}, err
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	args := []string{"-O2", "-Wall", "-Wextra", "-Werror", "-std=c11", "-I", root}
	name := "libviva_content_client.dylib"
	if runtime.GOOS == "darwin" {
		args = append(args, "-dynamiclib")
	} else {
		args = append(args, "-shared", "-fPIC")
		name = "libviva_content_client.so"
	}
	path := filepath.Join(dir, name)
	args = append(args, filepath.Join(root, "testdata", "viva_content_client.c"), "-o", path)
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		os.RemoveAll(dir)
		return library{}, fmt.Errorf("build content client: %v\n%s", err, out)
	}
	lib, err := openLibrary(path)
	os.RemoveAll(dir)
	if err != nil {
		return library{}, err
	}
	return lib, nil
}

func loadContentLib(t testing.TB) library {
	t.Helper()
	contentOnce.Do(func() {
		contentLib, contentErr = buildContentClient()
	})
	if contentErr != nil {
		t.Fatalf("content client: %v", contentErr)
	}
	return contentLib
}

func contentSym(t testing.TB, name string) uintptr {
	t.Helper()
	if sym, ok := contentSyms[name]; ok {
		return sym
	}
	lib := loadContentLib(t)
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("resolve %s: %v", name, err)
	}
	contentSyms[name] = sym
	return sym
}

// callContent calls one exported content-client function with the instance
// pointer first and the remaining integer/pointer arguments after it.
func callContent(fn, instance uintptr, args ...uintptr) uintptr {
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, instance)
	all = append(all, args...)
	r1, _, _ := purego.SyscallN(fn, all...)
	return r1
}

func mountContent(t *testing.T, scene uint32) *capi.Instance {
	t.Helper()
	lib := loadContentLib(t)
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := int32(callContent(contentSym(t, "viva_content_set_scene"), slot.InstancePointer(), uintptr(scene))); st != 0 {
		t.Fatalf("set scene: status %s", capi.Status(st))
	}
	return slot
}

// ---- text and paragraph scene -------------------------------------------

func goParagraphScene() {
	theme := ui.PageTheme()
	ui.Column().Width(340).Height(280).Gap(8).PadSides(10, 10, 10, 10).Children(func() {
		ui.Text("T: single").Width(280).Height(28).FontSize(20).Weight(gfx.WeightBold).Color(theme.Primary)
		ui.Paragraph("T: wrapped paragraph that breaks across lines", 0).Width(200).
			FontSize(14).Weight(gfx.WeightMedium).Color(theme.MutedForeground)
		ui.Paragraph("T: truncated paragraph with more words than fit in two lines of text", 2).Width(180).
			FontSize(14).Weight(gfx.WeightSemibold).Color(theme.Danger)
		ui.Paragraph("T: ellipsized single line that keeps going past the edge", 1).Width(140).FontSize(16)
		ui.Text("T: plain")
	})
}

func compareParagraphSnapshots(t *testing.T, cSnap, goSnap app.Snapshot) {
	t.Helper()
	compareStyleSnapshots(t, cSnap, goSnap)
	cTexts, goTexts := textMap(t, cSnap), textMap(t, goSnap)
	for value, cText := range cTexts {
		goText := goTexts[value]
		if !approx(cText.Style.Size, goText.Style.Size) || !approx(cText.Style.Weight, goText.Style.Weight) {
			t.Errorf("text %q style size/weight: C=(%v,%v) Go=(%v,%v)",
				value, cText.Style.Size, cText.Style.Weight, goText.Style.Size, goText.Style.Weight)
		}
	}
}

// TestParagraphMatchesGoReference declares styled paragraphs in C and in Go and
// compares layout, font size, weight, semantic colors and clipping.
func TestParagraphMatchesGoReference(t *testing.T) {
	slot := mountContent(t, 1)
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	goDriver := openPageView(t, goParagraphScene)
	cSnap, goSnap := cDriver.Snapshot(), goDriver.Snapshot()
	compareParagraphSnapshots(t, cSnap, goSnap)

	theme := ui.LightTheme()
	single := sampleText(t, cSnap, "T: single")
	if !approx(single.Style.Size, 20) || !approx(single.Style.Weight, gfx.WeightBold) || !colorNear(single.Style.Color, theme.Primary) {
		t.Errorf("styled text: size=%v weight=%v color=%v", single.Style.Size, single.Style.Weight, single.Style.Color)
	}
	wrapped := textsWithPrefix(cSnap, "T: wrapped paragraph")
	if len(wrapped) == 0 {
		t.Fatal("wrapped paragraph first line missing")
	}
	if _, ok := textMap(t, cSnap)["breaks across lines"]; !ok {
		t.Errorf("wrapped paragraph did not wrap onto a second line: %v", labels(cSnap))
	}
	truncated := textsWithPrefix(cSnap, "T: truncated paragraph")
	if len(truncated) == 0 {
		t.Fatal("truncated paragraph missing")
	}
	if !colorNear(truncated[0].Style.Color, theme.Danger) || !approx(truncated[0].Style.Weight, gfx.WeightSemibold) {
		t.Errorf("truncated paragraph: weight=%v color=%v", truncated[0].Style.Weight, truncated[0].Style.Color)
	}
	ellipsis := textsWithPrefix(cSnap, "T: ellipsized")
	if len(ellipsis) != 1 || !strings.HasSuffix(ellipsis[0].Value, "…") {
		t.Errorf("ellipsis paragraph lines = %v, want one line ending in an ellipsis", ellipsis)
	} else if !approx(ellipsis[0].Style.Size, 16) {
		t.Errorf("ellipsis paragraph size = %v, want 16", ellipsis[0].Style.Size)
	}
	plain := sampleText(t, cSnap, "T: plain")
	if !approx(plain.Style.Size, theme.Metrics.FontSizeM) {
		t.Errorf("plain paragraph size = %v, want %v", plain.Style.Size, theme.Metrics.FontSizeM)
	}
}

func textsWithPrefix(snap app.Snapshot, prefix string) []gfx.Text {
	var out []gfx.Text
	for _, text := range snap.Texts {
		if strings.HasPrefix(text.Value, prefix) {
			out = append(out, text)
		}
	}
	return out
}

// ---- icon scene ---------------------------------------------------------

func goIconScene() {
	theme := ui.PageTheme()
	ui.Column().Width(220).Height(220).Gap(8).PadSides(8, 8, 8, 8).Children(func() {
		ui.Icon(gfx.Icon{
			ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound,
			Commands: []gfx.PathCommand{gfx.MoveTo(4, 12), gfx.LineTo(9, 17), gfx.LineTo(20, 6)},
		}).Width(24).Height(24).Color(theme.Primary)
		ui.Icon(gfx.Icon{
			ViewBox: 24, Stroke: 0, Cap: gfx.CapButt, Join: gfx.JoinMiter,
			Commands: []gfx.PathCommand{
				gfx.MoveTo(4, 4), gfx.LineTo(20, 4), gfx.LineTo(20, 20), gfx.LineTo(4, 20), gfx.ClosePath(),
			},
		}).Width(32).Height(32).Color(theme.Danger)
		ui.Icon(gfx.Icon{
			ViewBox: 24, ViewHeight: 24, Stroke: 1.5, Cap: gfx.CapSquare, Join: gfx.JoinBevel,
			Commands: []gfx.PathCommand{
				gfx.MoveTo(12, 3), gfx.QuadTo(18, 9, 12, 15), gfx.CubicTo(9, 18, 6, 15, 6, 12),
				gfx.LineTo(12, 3), gfx.ClosePath(),
			},
		}).Width(20).Height(20).Color(theme.Success)
	})
}

// TestIconMatchesGoReference declares the same vector icons in C and Go and
// compares every tessellated primitive they paint.
func TestIconMatchesGoReference(t *testing.T) {
	slot := mountContent(t, 2)
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	goDriver := openPageView(t, goIconScene)
	cSnap, goSnap := cDriver.Snapshot(), goDriver.Snapshot()
	compareStyleSnapshots(t, cSnap, goSnap)
	if len(cSnap.Primitives) == 0 {
		t.Fatal("icon scene painted no primitives")
	}
	theme := ui.LightTheme()
	for name, color := range map[string]gfx.Color{
		"primary": theme.Primary, "danger": theme.Danger, "success": theme.Success,
	} {
		found := false
		for _, primitive := range cSnap.Primitives {
			if colorNear(primitive.Color, color) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no icon primitive painted in the %s color %v", name, color)
		}
	}
}

// ---- button variant scene -----------------------------------------------

func goButtonVariantScene() {
	rows := []struct {
		label   string
		variant ui.ButtonVariant
	}{
		{"B: default", ui.ButtonDefault},
		{"B: primary", ui.ButtonPrimary},
		{"B: secondary", ui.ButtonSecondary},
		{"B: danger", ui.ButtonDanger},
		{"B: warning", ui.ButtonWarning},
		{"B: success", ui.ButtonSuccess},
		{"B: info", ui.ButtonInfo},
		{"B: ghost", ui.ButtonGhost},
		{"B: link", ui.ButtonLink},
	}
	ui.Column().Width(220).Height(380).Gap(4).PadSides(8, 8, 8, 8).Children(func() {
		for _, row := range rows {
			ui.Button(row.label).Width(180).Height(28).Variant(row.variant)
		}
	})
}

// TestButtonVariantMatchesGoReference declares every theme button variant in C
// and Go, compares their layout and paint, and proves the clicked flag reaches C.
func TestButtonVariantMatchesGoReference(t *testing.T) {
	slot := mountContent(t, 3)
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	goDriver := openPageView(t, goButtonVariantScene)
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())

	inst := slot.InstancePointer()
	clickLabel(t, cDriver, "B: primary")
	if got := int32(callContent(contentSym(t, "viva_content_clicks"), inst)); got != 1 {
		t.Fatalf("C clicks after clicking primary variant = %d, want 1", got)
	}
	if err := cDriver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	if got := uint32(callContent(contentSym(t, "viva_content_clicked_last"), inst)); got != 0 {
		t.Fatalf("clicked flag stayed %d on the next frame", got)
	}
}

// ---- status probes ------------------------------------------------------

// TestContentValidationProbes checks that each content operation rejects a
// NULL, truncated or out-of-range argument and still declares after a refusal.
func TestContentValidationProbes(t *testing.T) {
	slot := mountContent(t, 0)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	inst := slot.InstancePointer()
	path := writeContentImage(t, contentImagePNG(t))
	if st := int32(callContentString(contentSym(t, "viva_content_set_image_path"), inst, path)); st != 0 {
		t.Fatalf("set image path: status %s", capi.Status(st))
	}
	if st := int32(callContent(contentSym(t, "viva_content_set_probe"), inst, 1)); st != 0 {
		t.Fatalf("set probe: status %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	snap := driver.Snapshot()
	if !hasLabel(snap, "T: probe") {
		t.Fatalf("valid paragraph probe did not declare: %v", labels(snap))
	}
	if !hasLabel(snap, "B: probe") {
		t.Fatalf("valid button variant probe did not declare: %v", labels(snap))
	}
	if len(snap.Primitives) == 0 {
		t.Fatal("valid icon probe painted no primitives")
	}

	invalid := int32(capi.StatusInvalidArg)
	ok := int32(capi.StatusOK)
	stale := int32(capi.StatusStaleCtx)
	want := []int32{
		invalid, invalid, invalid, invalid, invalid, invalid, invalid, invalid, invalid, ok, // paragraph
		invalid, invalid, invalid, invalid, invalid, invalid, invalid, invalid, invalid, ok, // icon
		invalid, invalid, invalid, invalid, invalid, ok, // button variant
		invalid, invalid, invalid, invalid, invalid, invalid, ok, // image register
		invalid, invalid, ok, invalid, // image
		invalid, ok, stale, stale, // image release
		invalid, invalid, ok, ok, ok, invalid, // spacer, divider, slot, flow NULL
		invalid, // previous-generation handle (none set)
		invalid, // stack truncated
		ok, ok,  // empty flow and stack
	}
	for i, expected := range want {
		got := int32(callContent(contentSym(t, "viva_content_probe_status"), inst, uintptr(i)))
		if got != expected {
			t.Errorf("probe %d status = %s, want %s (last error: %v)", i, capi.Status(got), capi.Status(expected), capi.LastError())
		}
	}
}

// ---- image resources ----------------------------------------------------

func contentImagePNG(t *testing.T) []byte {
	t.Helper()
	picture := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
	picture.SetNRGBA(1, 0, color.NRGBA{R: 20, G: 180, B: 90, A: 255})
	picture.SetNRGBA(0, 1, color.NRGBA{R: 40, G: 60, B: 220, A: 255})
	picture.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 128})
	var buf bytes.Buffer
	if err := png.Encode(&buf, picture); err != nil {
		t.Fatalf("encode image: %v", err)
	}
	return buf.Bytes()
}

func writeContentImage(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "content.png")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write image: %v", err)
	}
	return path
}

func callContentString(fn, instance uintptr, text string) uintptr {
	buf := append([]byte(text), 0)
	var pins runtime.Pinner
	pins.Pin(&buf[0])
	defer pins.Unpin()
	ret := callContent(fn, instance, uintptr(unsafe.Pointer(&buf[0])))
	runtime.KeepAlive(buf)
	return ret
}

// TestImageDecoding checks that NewImage and LoadImage produce premultiplied
// BGRA pixels and reject empty, undecodable and missing images.
func TestImageDecoding(t *testing.T) {
	data := contentImagePNG(t)
	path := writeContentImage(t, data)
	decoded, err := capi.NewImage(data)
	if err != nil {
		t.Fatalf("NewImage: %v", err)
	}
	bitmap := decoded.Bitmap()
	if bitmap.Width != 2 || bitmap.Height != 2 || bitmap.Stride != 8 || len(bitmap.Pix) != 16 {
		t.Fatalf("bitmap shape = %dx%d stride %d pix %d", bitmap.Width, bitmap.Height, bitmap.Stride, len(bitmap.Pix))
	}
	sources := []color.NRGBA{
		{R: 200, G: 100, B: 50, A: 255},
		{R: 20, G: 180, B: 90, A: 255},
		{R: 40, G: 60, B: 220, A: 255},
		{R: 255, G: 255, B: 255, A: 128},
	}
	for i, source := range sources {
		r, g, b, a := source.RGBA()
		want := [4]byte{byte(b >> 8), byte(g >> 8), byte(r >> 8), byte(a >> 8)}
		got := bitmap.Pix[i*4 : i*4+4]
		for j := range want {
			if got[j] != want[j] {
				t.Errorf("pixel %d channel %d = %d, want %d (got %v want %v)", i, j, got[j], want[j], got, want)
			}
		}
	}
	loaded, err := capi.LoadImage(path)
	if err != nil {
		t.Fatalf("LoadImage: %v", err)
	}
	loadedBitmap := loaded.Bitmap()
	if loadedBitmap.Width != bitmap.Width || loadedBitmap.Height != bitmap.Height ||
		!bytes.Equal(loadedBitmap.Pix, bitmap.Pix) {
		t.Errorf("LoadImage bitmap differs from NewImage")
	}
	decoded.Release()
	if len(decoded.Bitmap().Pix) != 0 {
		t.Error("Release kept pixels")
	}
	if _, err := capi.NewImage(nil); err == nil {
		t.Error("NewImage accepted empty data")
	}
	if _, err := capi.NewImage([]byte("not an image")); err == nil {
		t.Error("NewImage accepted undecodable data")
	}
	if _, err := capi.LoadImage(""); err == nil {
		t.Error("LoadImage accepted an empty path")
	}
	if _, err := capi.LoadImage(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Error("LoadImage accepted a missing path")
	}
}

func goImageScene(bitmap gfx.Bitmap) func() {
	return func() {
		ui.Column().Width(180).Height(160).Gap(8).PadSides(8, 8, 8, 8).Children(func() {
			ui.Image(bitmap).Width(64).Height(48).Radius(8)
			ui.Image(bitmap).Width(32).Height(32)
		})
	}
}

// TestImageMatchesGoReference registers the same picture from bytes and from a
// path in C, compares the layout with a Go reference, and checks the painted
// bitmap labels.
func TestImageMatchesGoReference(t *testing.T) {
	data := contentImagePNG(t)
	path := writeContentImage(t, data)
	reference, err := capi.NewImage(data)
	if err != nil {
		t.Fatalf("NewImage: %v", err)
	}
	slot := mountContent(t, 4)
	inst := slot.InstancePointer()
	if st := int32(callContentString(contentSym(t, "viva_content_set_image_path"), inst, path)); st != 0 {
		t.Fatalf("set image path: status %s", capi.Status(st))
	}
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	goDriver := openPageView(t, goImageScene(reference.Bitmap()))
	cSnap, goSnap := cDriver.Snapshot(), goDriver.Snapshot()
	compareStyleSnapshots(t, cSnap, goSnap)

	bytesHandle := uint64(callContent(contentSym(t, "viva_content_image_handle"), inst, 0))
	pathHandle := uint64(callContent(contentSym(t, "viva_content_image_handle"), inst, 1))
	if bytesHandle == 0 || pathHandle == 0 || bytesHandle == pathHandle {
		t.Fatalf("image handles: bytes=%d path=%d", bytesHandle, pathHandle)
	}
	var images []app.Label
	for _, label := range cSnap.Labels {
		if label.BitmapWidth > 0 {
			images = append(images, label)
		}
	}
	if len(images) != 2 {
		t.Fatalf("painted bitmap labels = %d, want 2", len(images))
	}
	for i, label := range images {
		if label.BitmapWidth != 2 || label.BitmapHeight != 2 || label.BitmapID == 0 {
			t.Errorf("image %d: %dx%d id %d", i, label.BitmapWidth, label.BitmapHeight, label.BitmapID)
		}
	}
	if !approx(images[0].Bounds.Width, 64) || !approx(images[0].Bounds.Height, 48) ||
		!approx(images[1].Bounds.Width, 32) || !approx(images[1].Bounds.Height, 32) {
		t.Errorf("image bounds: first=%v second=%v", images[0].Bounds, images[1].Bounds)
	}
	if !approx(images[0].ImageRadius, 8) {
		t.Errorf("first image radius = %v, want 8", images[0].ImageRadius)
	}
	if images[0].BitmapID == images[1].BitmapID {
		t.Errorf("both resources share bitmap id %d", images[0].BitmapID)
	}
}

// TestImageHandleGenerationInvalidation disables and re-enables the slot and
// checks that a handle from the previous lifecycle generation is stale.
func TestImageHandleGenerationInvalidation(t *testing.T) {
	data := contentImagePNG(t)
	path := writeContentImage(t, data)
	slot := mountContent(t, 4)
	inst := slot.InstancePointer()
	if st := int32(callContentString(contentSym(t, "viva_content_set_image_path"), inst, path)); st != 0 {
		t.Fatalf("set image path: status %s", capi.Status(st))
	}
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	handle := uint64(callContent(contentSym(t, "viva_content_image_handle"), inst, 0))
	if handle == 0 {
		t.Fatal("image scene registered no handle")
	}
	generation := slot.Generation()
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if slot.Generation() != generation+1 {
		t.Fatalf("generation after Enable = %d, want %d", slot.Generation(), generation+1)
	}
	newInst := slot.InstancePointer()
	if newInst == 0 {
		t.Fatal("Enable left the slot without an instance")
	}
	if st := int32(callContent(contentSym(t, "viva_content_set_probe_previous_handle"), newInst, uintptr(handle))); st != 0 {
		t.Fatalf("set previous handle: status %s", capi.Status(st))
	}
	if st := int32(callContent(contentSym(t, "viva_content_set_probe"), newInst, 1)); st != 0 {
		t.Fatalf("set probe: status %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint: %v", err)
	}
	got := int32(callContent(contentSym(t, "viva_content_probe_status"), newInst, 47))
	if got != int32(capi.StatusStaleCtx) {
		t.Fatalf("previous-generation handle status = %s, want STALE_CTX", capi.Status(got))
	}
}

// ---- container scene ----------------------------------------------------

func goContainerScene() {
	theme := ui.PageTheme()
	ui.Column().Width(240).Height(220).Gap(8).PadSides(10, 10, 10, 10).Children(func() {
		ui.Text("C: top")
		ui.Divider()
		ui.Spacer().Height(12)
		ui.Flow().Width(200).Gap(4).Children(func() {
			ui.Text("F: one")
			ui.Text("F: two")
			ui.Text("F: three")
		})
		ui.Stack().Width(120).Height(40).Children(func() {
			ui.Text("S: back")
			ui.Text("S: front")
		})
		ui.Slot().Width(80).Height(24).Background(theme.Card)
		ui.Divider()
	})
}

// TestContainersMatchGoReference declares Spacer, Divider, Flow, Stack and
// Slot in C and compares them with the same scene built in Go.
func TestContainersMatchGoReference(t *testing.T) {
	slot := mountContent(t, 5)
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	goDriver := openPageView(t, goContainerScene)
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
}

// BenchmarkIconDraw measures repeated frame paints of the C icon scene to
// confirm steady-state icon cache reuse across frames.
func BenchmarkIconDraw(b *testing.B) {
	lib := loadContentLib(b)
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		b.Fatalf("Mount: %v", err)
	}
	b.Cleanup(func() { _ = slot.Close() })
	if st := int32(callContent(contentSym(b, "viva_content_set_scene"), slot.InstancePointer(), 1)); st != 0 {
		b.Fatalf("set scene: %s", capi.Status(st))
	}
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}})
	cfg := app.Config{Width: 400, Height: 300, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		b.Fatalf("NewDriver: %v", err)
	}
	b.Cleanup(driver.Close)
	for i := 0; i < 3; i++ {
		if err := driver.Paint(); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := driver.Paint(); err != nil {
			b.Fatal(err)
		}
	}
}
