//go:build darwin || linux

package capi_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// The benchmark scene is one 333-row list. Every row declares two texts and a
// button, once through the C ABI and once as plain Go controls. The same scene
// runs with and without ui.MemoOn, and in two modes: static (the scene does not
// change) and update (its tick changes every frame, so a memo misses).
//
//   go test -run '^$' -bench '^BenchmarkFrame$' -benchmem ./capi/
//   go test -run '^$' -bench '^BenchmarkFrame$' -benchmem -tags capi_cgo ./capi/
//
// Both builds run the go and <backend> variants; -count=5 and the median give
// stable numbers on a busy machine (see capi/BENCHMARKS.md).

const benchRows = 333

type benchLibrary struct {
	lib   library
	syms  map[string]uintptr
	entry uintptr
}

var (
	benchOnce sync.Once
	benchLib  *benchLibrary
	benchErr  error
)

func buildBenchClient() (path, dir string, err error) {
	root, err := filepath.Abs(".")
	if err != nil {
		return "", "", err
	}
	dir, err = os.MkdirTemp("", "viva-capi-bench-")
	if err != nil {
		return "", "", err
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	args := []string{"-O2", "-Wall", "-Wextra", "-Werror", "-std=c11", "-I", root}
	name := "libviva_bench.dylib"
	if runtime.GOOS == "darwin" {
		args = append(args, "-dynamiclib")
	} else {
		args = append(args, "-shared", "-fPIC")
		name = "libviva_bench.so"
	}
	path = filepath.Join(dir, name)
	args = append(args, filepath.Join(root, "testdata", "viva_bench.c"), "-o", path)
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		os.RemoveAll(dir)
		return "", "", fmt.Errorf("build bench client: %v\n%s", err, out)
	}
	return path, dir, nil
}

func loadBenchLibrary() (*benchLibrary, error) {
	benchOnce.Do(func() {
		path, dir, err := buildBenchClient()
		if err != nil {
			benchErr = err
			return
		}
		// The directory is kept for the life of the test process: the plugin
		// stays mapped, as capi's lifecycle contract describes.
		_ = dir
		lib, err := openLibrary(path)
		if err != nil {
			benchErr = err
			return
		}
		bl := &benchLibrary{lib: lib, syms: map[string]uintptr{}, entry: lib.entry}
		for _, name := range []string{"viva_bench_configure", "viva_bench_set_tick", "viva_bench_draw_count"} {
			sym, err := lib.symbol(name)
			if err != nil {
				benchErr = err
				return
			}
			bl.syms[name] = sym
		}
		benchLib = bl
	})
	return benchLib, benchErr
}

type benchRunner struct {
	kind   string // "go" or the active C ABI backend name
	memo   bool
	update bool
	rows   int

	slot   *capi.Instance
	driver *app.Driver

	frameNo int

	// Prebuilt static labels avoid counting per-frame Go fmt.Sprintf heap
	// allocations against Go when comparing with C's stack snprintf buffers.
	rowLabels    []string
	detailStatic []string
	actionLabels []string

	// goDeclared counts declarations of the Go list body, so a memo hit can
	// be told from a redeclaration.
	goDeclared int
}

func (r *benchRunner) declareGoRows(tick int) {
	for i := 0; i < r.rows; i++ {
		i := i
		ui.KeyInt(100 + i)
		ui.Row().Grow(0).Gap(6).Children(func() {
			ui.Text(r.rowLabels[i])
			if r.update {
				ui.Text(fmt.Sprintf("Detail %d: tick %d", i+1, tick))
			} else {
				ui.Text(r.detailStatic[i])
			}
			ui.KeyInt(3)
			ui.Button(r.actionLabels[i]).Clicked()
		})
	}
}

func newBenchRunner(tb testing.TB, kind string, memo, update bool, rows int) *benchRunner {
	tb.Helper()
	r := &benchRunner{
		kind:         kind,
		memo:         memo,
		update:       update,
		rows:         rows,
		rowLabels:    make([]string, rows),
		detailStatic: make([]string, rows),
		actionLabels: make([]string, rows),
	}
	for i := 0; i < rows; i++ {
		r.rowLabels[i] = fmt.Sprintf("Row %d: item", i+1)
		r.detailStatic[i] = fmt.Sprintf("Detail %d: tick 0", i+1)
		r.actionLabels[i] = fmt.Sprintf("Mark done %d", i+1)
	}
	var lib *benchLibrary
	if kind != "go" {
		var err error
		lib, err = loadBenchLibrary()
		if err != nil {
			tb.Fatalf("bench library: %v", err)
		}
		slot, err := capi.Mount(lib.entry)
		if err != nil {
			tb.Fatalf("Mount: %v", err)
		}
		r.slot = slot
		tb.Cleanup(func() { _ = slot.Close() })
		if st := callPlugin(lib.syms["viva_bench_configure"], slot.InstancePointer(), uint64(rows), 0); st != 0 {
			tb.Fatalf("configure: status %s", capi.Status(st))
		}
	}
	r.frameNo = 1
	view := func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			ui.Text(fmt.Sprintf("Go tick: %d", r.frameNo))
			if r.kind == "go" {
				tick := 0
				if r.update {
					tick = r.frameNo
				}
				if r.memo {
					version := uint64(1)
					if r.update {
						version = uint64(r.frameNo)
					}
					ui.MemoOn(version, func() {
						r.goDeclared++
						r.declareGoRows(tick)
					})
				} else {
					r.goDeclared++
					r.declareGoRows(tick)
				}
				return
			}
			if r.memo {
				r.slot.View()
			} else {
				r.slot.Draw()
			}
		})
	}
	page := ui.NewPage(ui.PageConfig{View: view})
	cfg := app.Config{Width: 520, Height: 420, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		tb.Fatalf("NewDriver: %v", err)
	}
	r.driver = driver
	tb.Cleanup(driver.Close)
	return r
}

// frame paints one frame. In update mode the plugin's tick moves first and
// the slot's revision is bumped, so both the Go list and the plugin redeclare
// their changed content even when Memo is on.
func (r *benchRunner) frame() error {
	if r.update && r.slot != nil {
		inst := r.slot.InstancePointer()
		if st := callPlugin(benchLib.syms["viva_bench_set_tick"], inst, uint64(r.frameNo), 0); st != 0 {
			return fmt.Errorf("set_tick: status %s", capi.Status(st))
		}
		r.slot.Invalidate()
	}
	err := r.driver.Paint()
	r.frameNo++
	return err
}

func (r *benchRunner) drawCount() int32 {
	if r.slot == nil {
		return -1
	}
	return callPlugin(benchLib.syms["viva_bench_draw_count"], r.slot.InstancePointer(), 0, 0)
}

// TestBenchSceneParity proves both declarations produce the same labels, so
// the benchmark compares two ways of declaring one scene, not two scenes.
func TestBenchSceneParity(t *testing.T) {
	backend := capi.BackendName()
	goRunner := newBenchRunner(t, "go", false, false, benchRows)
	hostRunner := newBenchRunner(t, backend, false, false, benchRows)
	if err := goRunner.frame(); err != nil {
		t.Fatal(err)
	}
	if err := hostRunner.frame(); err != nil {
		t.Fatal(err)
	}
	got := [2][]string{}
	for i, r := range []*benchRunner{goRunner, hostRunner} {
		for _, l := range r.driver.Snapshot().Labels {
			if strings.HasPrefix(l.Value, "Go tick:") {
				continue
			}
			got[i] = append(got[i], l.Value)
		}
		sort.Strings(got[i])
	}
	if want := benchRows * 3; len(got[0]) != want {
		t.Fatalf("go scene has %d labels, want %d", len(got[0]), want)
	}
	if strings.Join(got[0], "\x00") != strings.Join(got[1], "\x00") {
		t.Fatalf("scene mismatch between go and %s:\n%v\n%v", backend, got[0][:min(10, len(got[0]))], got[1][:min(10, len(got[1]))])
	}
	t.Logf("scene parity labels=%d backend=%s", len(got[0]), backend)
}

// TestBenchMemoSkipsStaticScene proves the memo variant actually hits: a
// static scene declared through MemoOn is not declared again.
func TestBenchMemoSkipsStaticScene(t *testing.T) {
	backend := capi.BackendName()
	goRunner := newBenchRunner(t, "go", true, false, benchRows)
	hostRunner := newBenchRunner(t, backend, true, false, benchRows)
	for i := 0; i < 2; i++ {
		if err := goRunner.frame(); err != nil {
			t.Fatal(err)
		}
		if err := hostRunner.frame(); err != nil {
			t.Fatal(err)
		}
	}
	if goRunner.goDeclared != 1 {
		t.Fatalf("go memo declared %d times over 2 frames, want 1", goRunner.goDeclared)
	}
	draws := hostRunner.drawCount()
	if draws != 1 {
		t.Fatalf("plugin memo drew %d times over 2 frames, want 1", draws)
	}
	for i := 0; i < 3; i++ {
		if err := goRunner.frame(); err != nil {
			t.Fatal(err)
		}
		if err := hostRunner.frame(); err != nil {
			t.Fatal(err)
		}
	}
	if goRunner.goDeclared != 1 || hostRunner.drawCount() != 1 {
		t.Fatalf("memo declared again with nothing changed: go=%d plugin=%d", goRunner.goDeclared, hostRunner.drawCount())
	}
}

// BenchmarkFrame measures one painted frame of the 333-row scene, with Go
// allocations reported per frame (op = frame).
func BenchmarkFrame(b *testing.B) {
	backend := capi.BackendName()
	kinds := []string{"go", backend}
	for _, mode := range []string{"static", "update"} {
		for _, memo := range []bool{false, true} {
			for _, kind := range kinds {
				name := kind
				if memo {
					name += "-memo"
				}
				b.Run(mode+"/"+name, func(b *testing.B) {
					r := newBenchRunner(b, kind, memo, mode == "update", benchRows)
					for i := 0; i < 5; i++ {
						if err := r.frame(); err != nil {
							b.Fatal(err)
						}
					}
					b.ReportAllocs()
					b.ResetTimer()
					for b.Loop() {
						if err := r.frame(); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		}
	}
}

// BenchmarkListFrame measures one painted frame of a virtualized List with a
// fixed 520x420 viewport: Go's ui.List and the same List declared by the C
// list client, at 1,000 and 1,000,000 rows. The plugin is drawn every frame
// (slot.Draw, no Memo wrapper) so each frame pays for declaring the visible
// rows and prefetch rows the host asks for; the host retains the ListState.
//
//   go test -run '^$' -bench '^BenchmarkListFrame$' -benchmem ./capi/
//   go test -run '^$' -bench '^BenchmarkListFrame$' -benchmem -tags capi_cgo ./capi/

const benchListHeight = 32

type benchListRunner struct {
	kind      string
	rows      int
	slot      *capi.Instance
	instance  uintptr
	driver    *app.Driver
	state     ui.ListState
	lib       library
	frame     int
	rowLabels []string
}

func newBenchListRunner(tb testing.TB, kind string, rows int) *benchListRunner {
	tb.Helper()
	r := &benchListRunner{kind: kind, rows: rows, rowLabels: make([]string, min(rows, 64))}
	for i := range r.rowLabels {
		r.rowLabels[i] = fmt.Sprintf("Row %d", i)
	}
	if kind != "go" {
		r.lib = openListLibrary(tb)
		r.slot = listMount(tb, r.lib)
		r.instance = r.slot.InstancePointer()
		listConfigure(tb, r.lib, r.instance, uint32(rows), benchListHeight, listNoFail, 0)
	}
	view := func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			ui.Text(fmt.Sprintf("Go tick: %d", r.frame))
			if r.kind == "go" {
				ui.List(&r.state, rows, func(row ui.ListRow) {
					row.Element.MinHeight(benchListHeight)
					label := ""
					if row.Index < len(r.rowLabels) {
						label = r.rowLabels[row.Index]
					} else {
						label = fmt.Sprintf("Row %d", row.Index)
					}
					ui.Button(label).Width(320).Height(benchListHeight)
				}).Grow(1)
				return
			}
			r.slot.Draw()
		})
	}
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 520, Height: 420, Invalidator: new(app.Invalidator)}), nil)
	if err != nil {
		tb.Fatalf("NewDriver: %v", err)
	}
	r.driver = driver
	tb.Cleanup(driver.Close)
	return r
}

func (r *benchListRunner) paint() error {
	if err := r.driver.Paint(); err != nil {
		return err
	}
	r.frame++
	return nil
}

func benchListLabels(snap app.Snapshot) []string {
	var out []string
	for _, h := range snap.Hits {
		if strings.HasPrefix(h.Label, "Row ") {
			out = append(out, h.Label)
		}
	}
	sort.Strings(out)
	return out
}

// TestBenchListParity checks Go and C List declarations paint the same visible
// row labels, so BenchmarkListFrame compares declarations of one scene.
func TestBenchListParity(t *testing.T) {
	backend := capi.BackendName()
	goRunner := newBenchListRunner(t, "go", 1_000_000)
	hostRunner := newBenchListRunner(t, backend, 1_000_000)
	if err := goRunner.paint(); err != nil {
		t.Fatal(err)
	}
	if err := hostRunner.paint(); err != nil {
		t.Fatal(err)
	}
	gotGo, gotHost := benchListLabels(goRunner.driver.Snapshot()), benchListLabels(hostRunner.driver.Snapshot())
	if len(gotGo) == 0 || len(gotHost) == 0 {
		t.Fatalf("empty list labels: go=%d host=%d", len(gotGo), len(gotHost))
	}
	if strings.Join(gotGo, "\x00") != strings.Join(gotHost, "\x00") {
		t.Fatalf("list scene mismatch between go and %s:\n%v\n%v", backend, gotGo, gotHost)
	}
}

func BenchmarkListFrame(b *testing.B) {
	backend := capi.BackendName()
	for _, rows := range []int{1000, 1000000} {
		for _, kind := range []string{"go", backend} {
			b.Run(fmt.Sprintf("rows=%d/%s", rows, kind), func(b *testing.B) {
				r := newBenchListRunner(b, kind, rows)
				for i := 0; i < 3; i++ {
					if err := r.paint(); err != nil {
						b.Fatal(err)
					}
				}
				if kind != "go" {
					if !r.slot.Active() {
						b.Fatal("list slot disabled during warmup")
					}
					if r.instance == 0 {
						b.Fatal("list instance is null")
					}
				}
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					if err := r.paint(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
