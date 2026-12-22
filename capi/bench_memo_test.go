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

// The content-version benchmark is the same 333-row scene as bench_test.go,
// but every row is its own VIVA_OP_MEMO subtree with a plugin content version.
// In partial mode only row 0's version moves each frame; in full mode every
// row's version moves. The same scene is declared through the C ABI and as
// plain Go with ui.MemoOn per row.
//
//   go test -run '^$' -bench '^BenchmarkPartialInvalidation$' -benchmem ./capi/
//   go test -run '^$' -bench '^BenchmarkPartialInvalidation$' -benchmem -tags capi_cgo ./capi/

type benchMemoLibrary struct {
	lib   library
	syms  map[string]uintptr
	entry uintptr
}

var (
	benchMemoOnce sync.Once
	benchMemoLib  *benchMemoLibrary
	benchMemoErr  error
)

func buildBenchMemoClient() (path, dir string, err error) {
	root, err := filepath.Abs(".")
	if err != nil {
		return "", "", err
	}
	dir, err = os.MkdirTemp("", "viva-capi-bench-memo-")
	if err != nil {
		return "", "", err
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	args := []string{"-O2", "-Wall", "-Wextra", "-Werror", "-std=c11", "-I", root}
	name := "libviva_bench_memo.dylib"
	if runtime.GOOS == "darwin" {
		args = append(args, "-dynamiclib")
	} else {
		args = append(args, "-shared", "-fPIC")
		name = "libviva_bench_memo.so"
	}
	path = filepath.Join(dir, name)
	args = append(args, filepath.Join(root, "testdata", "viva_bench_memo.c"), "-o", path)
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		os.RemoveAll(dir)
		return "", "", fmt.Errorf("build bench memo client: %v\n%s", err, out)
	}
	return path, dir, nil
}

func loadBenchMemoLibrary() (*benchMemoLibrary, error) {
	benchMemoOnce.Do(func() {
		path, dir, err := buildBenchMemoClient()
		if err != nil {
			benchMemoErr = err
			return
		}
		_ = dir
		lib, err := openLibrary(path)
		if err != nil {
			benchMemoErr = err
			return
		}
		bl := &benchMemoLibrary{lib: lib, syms: map[string]uintptr{}, entry: lib.entry}
		for _, name := range []string{
			"viva_bench_memo_configure",
			"viva_bench_memo_set_row",
			"viva_bench_memo_set_all",
			"viva_bench_memo_row_runs",
			"viva_bench_memo_total_runs",
		} {
			sym, err := lib.symbol(name)
			if err != nil {
				benchMemoErr = err
				return
			}
			bl.syms[name] = sym
		}
		benchMemoLib = bl
	})
	return benchMemoLib, benchMemoErr
}

type benchMemoRunner struct {
	kind     string // "go" or the active C ABI backend name
	mode     string // "partial" or "full"
	rows     int
	versions []uint64

	slot   *capi.Instance
	driver *app.Driver

	frameNo int

	goRuns       int
	goRowRuns    []int32
	rowLabels    []string
	actionLabels []string
}

func newBenchMemoRunner(tb testing.TB, kind, mode string, rows int) *benchMemoRunner {
	tb.Helper()
	r := &benchMemoRunner{
		kind:         kind,
		mode:         mode,
		rows:         rows,
		versions:     make([]uint64, rows),
		goRowRuns:    make([]int32, rows),
		rowLabels:    make([]string, rows),
		actionLabels: make([]string, rows),
		frameNo:      1,
	}
	for i := 0; i < rows; i++ {
		r.rowLabels[i] = fmt.Sprintf("Row %d: item", i+1)
		r.actionLabels[i] = fmt.Sprintf("Mark done %d", i+1)
	}
	var lib *benchMemoLibrary
	if kind != "go" {
		var err error
		lib, err = loadBenchMemoLibrary()
		if err != nil {
			tb.Fatalf("bench memo library: %v", err)
		}
		slot, err := capi.Mount(lib.entry)
		if err != nil {
			tb.Fatalf("Mount: %v", err)
		}
		r.slot = slot
		tb.Cleanup(func() { _ = slot.Close() })
		if st := callPlugin(lib.syms["viva_bench_memo_configure"], slot.InstancePointer(), uint64(rows), 0); st != 0 {
			tb.Fatalf("configure: status %s", capi.Status(st))
		}
	}
	view := func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() {
			ui.Text(fmt.Sprintf("Go tick: %d", r.frameNo))
			if r.kind == "go" {
				for i := 0; i < rows; i++ {
					i := i
					ui.KeyInt(10 + i)
					ui.MemoOn(r.versions[i], func() {
						r.goRuns++
						r.goRowRuns[i]++
						ui.Row().Grow(0).Gap(6).Children(func() {
							ui.Text(r.rowLabels[i])
							ui.Text(fmt.Sprintf("Detail %d: tick %d", i+1, r.versions[i]))
							ui.KeyInt(3)
							ui.Button(r.actionLabels[i]).Clicked()
						})
					}).Grow(0).Gap(6)
				}
				return
			}
			r.slot.View()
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

// frame moves the selected rows' content versions and paints one frame. The
// host slot revision is bumped so the plugin draw runs; per-row MemoOn decides
// which row subtrees declare again.
func (r *benchMemoRunner) frame() error {
	if r.mode != "" {
		if r.slot != nil {
			inst := r.slot.InstancePointer()
			switch r.mode {
			case "partial":
				if st := callPlugin(benchMemoLib.syms["viva_bench_memo_set_row"], inst, 0, uint64(r.frameNo)); st != 0 {
					return fmt.Errorf("set row: status %s", capi.Status(st))
				}
			case "full":
				if st := callPlugin(benchMemoLib.syms["viva_bench_memo_set_all"], inst, uint64(r.frameNo), 0); st != 0 {
					return fmt.Errorf("set all: status %s", capi.Status(st))
				}
			}
			r.slot.Invalidate()
		}
		version := uint64(r.frameNo)
		switch r.mode {
		case "partial":
			r.versions[0] = version
		case "full":
			for i := range r.versions {
				r.versions[i] = version
			}
		}
	}
	err := r.driver.Paint()
	r.frameNo++
	return err
}

func (r *benchMemoRunner) totalRuns() int32 {
	if r.slot == nil {
		return int32(r.goRuns)
	}
	return callPlugin(benchMemoLib.syms["viva_bench_memo_total_runs"], r.slot.InstancePointer(), 0, 0)
}

func (r *benchMemoRunner) rowRuns(row uint32) int32 {
	if r.slot == nil {
		if int(row) >= len(r.goRowRuns) {
			return -1
		}
		return r.goRowRuns[row]
	}
	return callPlugin(benchMemoLib.syms["viva_bench_memo_row_runs"], r.slot.InstancePointer(), uint64(row), 0)
}

// TestBenchMemoSceneParity proves the C and Go memo scenes produce the same
// labels before any version moves.
func TestBenchMemoSceneParity(t *testing.T) {
	backend := capi.BackendName()
	goRunner := newBenchMemoRunner(t, "go", "", benchRows)
	hostRunner := newBenchMemoRunner(t, backend, "", benchRows)
	got := [2][]string{}
	for i, r := range []*benchMemoRunner{goRunner, hostRunner} {
		for _, l := range r.driver.Snapshot().Labels {
			if strings.HasPrefix(l.Value, "Go tick:") {
				continue
			}
			got[i] = append(got[i], l.Value)
		}
		sort.Strings(got[i])
	}
	if want := benchRows * 3; len(got[0]) != want {
		t.Fatalf("go memo scene has %d labels, want %d", len(got[0]), want)
	}
	if strings.Join(got[0], "\x00") != strings.Join(got[1], "\x00") {
		t.Fatalf("memo scene mismatch between go and %s", backend)
	}
	if total := hostRunner.totalRuns(); total != int32(benchRows) {
		t.Fatalf("initial memo scene ran %d row children, want %d", total, benchRows)
	}
}

// TestBenchMemoPartialInvalidationCounts checks the cache-miss frame and the
// cache-hit frames separately: bumping one row's version calls that row's
// children callback once, keeps the other rows' callbacks uncalled, and a
// later full bump still updates every row.
func TestBenchMemoPartialInvalidationCounts(t *testing.T) {
	backend := capi.BackendName()
	for _, tc := range []struct {
		kind string
		mode string
	}{
		{"go", "partial"},
		{backend, "partial"},
		{"go", "full"},
		{backend, "full"},
	} {
		t.Run(tc.mode+"/"+tc.kind, func(t *testing.T) {
			r := newBenchMemoRunner(t, tc.kind, tc.mode, benchRows)
			if total := r.totalRuns(); total != int32(benchRows) {
				t.Fatalf("initial runs = %d, want %d", total, benchRows)
			}
			if err := r.frame(); err != nil {
				t.Fatal(err)
			}
			want := int32(benchRows)
			if tc.mode == "partial" {
				want = benchRows + 1
			} else {
				want = benchRows * 2
			}
			if total := r.totalRuns(); total != want {
				t.Fatalf("%s frame total runs = %d, want %d", tc.mode, total, want)
			}
			if tc.mode == "partial" {
				if got := r.rowRuns(0); got != 2 {
					t.Fatalf("row 0 runs = %d, want 2", got)
				}
				if got := r.rowRuns(5); got != 1 {
					t.Fatalf("untouched row 5 runs = %d, want 1", got)
				}
			} else {
				if got := r.rowRuns(5); got != 2 {
					t.Fatalf("bumped row 5 runs = %d, want 2", got)
				}
			}
		})
	}
}

// BenchmarkPartialInvalidation measures one painted frame of the 333-row
// memo scene in partial (one row's version moves) and full (every row's
// version moves) modes, for the Go reference and the active C ABI backend.
func BenchmarkPartialInvalidation(b *testing.B) {
	backend := capi.BackendName()
	for _, mode := range []string{"partial", "full"} {
		for _, kind := range []string{"go", backend} {
			b.Run(mode+"/"+kind, func(b *testing.B) {
				r := newBenchMemoRunner(b, kind, mode, benchRows)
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
