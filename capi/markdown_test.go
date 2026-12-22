//go:build darwin || linux || windows

package capi_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMarkdownClient(t *testing.T) {
	path, err := compileClient(".", t.TempDir(), "viva_markdown_client.c", "markdown"+filepath.Ext(clientPath))
	if err != nil {
		t.Fatal(err)
	}
	lib, err := openLibrary(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lib.close)
	probe, err := lib.symbol("markdown_probe")
	if err != nil {
		t.Fatal(err)
	}
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	driver := openPage(t, func() { ui.Column().Fill().Children(slot.View) })
	check := func(err error) {
		t.Helper()
		if err != nil || !slot.Active() {
			t.Fatalf("client active=%v: %v", slot.Active(), err)
		}
	}
	check(nil)
	body := hitOf(t, driver.Snapshot(), "C document")
	if body.Cursor != gfx.PointerCursorText || body.Hint != "Read" || body.Bounds.Height <= 0 {
		t.Fatalf("body: %+v", body)
	}
	check(driver.Click(body.Bounds.X+8, body.Bounds.Y+8))
	if !accessNodeByLabel(t, driver.Accessibility(), body.Label).Focused {
		t.Fatal("press did not focus document")
	}
	check(driver.Chord(ui.Primary, "a"))
	if got := callPlugin(probe, slot.InstancePointer(), 0, 0); got != 1 {
		t.Fatalf("C selection flag = %d", got)
	}
	check(driver.Chord(ui.Primary, "c"))
	if got := strings.TrimSpace(driver.Clipboard()); got != "Hello world Safe Bad File Mail Empty HTTP" {
		t.Fatalf("copied %q", got)
	}
	// The parser removes javascript: and file: hits, but passes mailto:
	// and hostless https: through for the ABI policy to reject.
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "Bad" || hit.Label == "File" {
			t.Fatalf("unsafe target %q", hit.Label)
		}
	}
	for _, tc := range []struct {
		label  string
		clicks int32
	}{{"Safe", 1}, {"Mail", 1}, {"Empty", 1}, {"HTTP", 2}} {
		clickLabel(t, driver, tc.label)
		check(driver.Paint())
		if got := callPlugin(probe, slot.InstancePointer(), 1, 0); got != tc.clicks {
			t.Fatalf("after %s: C received %d links, want %d", tc.label, got, tc.clicks)
		}
	}
	phase := func(n uint64) {
		t.Helper()
		callPlugin(probe, slot.InstancePointer(), 2, n)
		slot.Invalidate()
		check(driver.Paint())
	}
	phase(4)
	clickLabel(t, driver, "HTTP")
	check(driver.Paint())
	phase(0)
	if got := callPlugin(probe, slot.InstancePointer(), 1, 0); got != 2 {
		t.Fatalf("NULL output left a stale click: %d", got)
	}
	phase(1)
	phase(2) // fill all 256 entries; the next key must be refused
	phase(1) // prune them at draw end, even without a new declaration
	phase(3) // a new key fits and takes the pending focus
	if !accessNodeByLabel(t, driver.Accessibility(), body.Label).Focused {
		t.Fatal("pending focus did not reach document")
	}
}
