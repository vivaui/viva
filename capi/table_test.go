//go:build darwin || linux

package capi_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

var (
	tableOnce sync.Once
	tableLib  library
	tableErr  error
	tableSyms = map[string]uintptr{}
)

// buildTableClient compiles testdata/viva_table_client.c into its own shared
// library. When VIVA_CAPI_TABLE_LIB names a prebuilt library (capi/test.sh),
// that binary is loaded instead so both backends share one file.
func buildTableClient() (library, error) {
	if prebuilt := os.Getenv("VIVA_CAPI_TABLE_LIB"); prebuilt != "" {
		return openLibrary(prebuilt)
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return library{}, fmt.Errorf("no shared library form implemented for %s", runtime.GOOS)
	}
	root, err := filepath.Abs(".")
	if err != nil {
		return library{}, err
	}
	dir, err := os.MkdirTemp("", "viva-capi-table-")
	if err != nil {
		return library{}, err
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	args := []string{"-O2", "-Wall", "-Wextra", "-Werror", "-std=c11", "-I", root}
	name := "libviva_table_client.dylib"
	if runtime.GOOS == "darwin" {
		args = append(args, "-dynamiclib")
	} else {
		args = append(args, "-shared", "-fPIC")
		name = "libviva_table_client.so"
	}
	path := filepath.Join(dir, name)
	args = append(args, filepath.Join(root, "testdata", "viva_table_client.c"), "-o", path)
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		os.RemoveAll(dir)
		return library{}, fmt.Errorf("build table client: %v\n%s", err, out)
	}
	lib, err := openLibrary(path)
	os.RemoveAll(dir)
	if err != nil {
		return library{}, err
	}
	return lib, nil
}

func loadTableLib(t *testing.T) library {
	t.Helper()
	tableOnce.Do(func() {
		tableLib, tableErr = buildTableClient()
	})
	if tableErr != nil {
		t.Fatalf("table client: %v", tableErr)
	}
	return tableLib
}

func tableSym(t *testing.T, name string) uintptr {
	t.Helper()
	if sym, ok := tableSyms[name]; ok {
		return sym
	}
	lib := loadTableLib(t)
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("resolve %s: %v", name, err)
	}
	tableSyms[name] = sym
	return sym
}

func callTable(fn, instance uintptr, args ...uintptr) uintptr {
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, instance)
	all = append(all, args...)
	r1, _, _ := purego.SyscallN(fn, all...)
	return r1
}

func mountTable(t *testing.T, scene uint32) *capi.Instance {
	t.Helper()
	lib := loadTableLib(t)
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := int32(callTable(tableSym(t, "viva_table_set_scene"), slot.InstancePointer(), uintptr(scene))); st != 0 {
		t.Fatalf("set scene: status %s", capi.Status(st))
	}
	return slot
}

func tableSetScene(t *testing.T, slot *capi.Instance, scene uint32) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_set_scene"), slot.InstancePointer(), uintptr(scene))); st != 0 {
		t.Fatalf("set scene: status %s", capi.Status(st))
	}
}

func tableSetProbe(t *testing.T, slot *capi.Instance, probe uint32) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_set_probe"), slot.InstancePointer(), uintptr(probe))); st != 0 {
		t.Fatalf("set probe: status %s", capi.Status(st))
	}
}

func tableSetReverse(t *testing.T, slot *capi.Instance, reverse uint32) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_set_reverse"), slot.InstancePointer(), uintptr(reverse))); st != 0 {
		t.Fatalf("set reverse: status %s", capi.Status(st))
	}
}

func tableSetTick(t *testing.T, slot *capi.Instance, tick uint32) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_set_tick"), slot.InstancePointer(), uintptr(tick))); st != 0 {
		t.Fatalf("set tick: status %s", capi.Status(st))
	}
}

func tableRequestRedraw(t *testing.T, slot *capi.Instance) int32 {
	t.Helper()
	return int32(callTable(tableSym(t, "viva_table_request_redraw"), slot.InstancePointer()))
}

func tableRawSym(name string) uintptr {
	if sym, ok := tableSyms[name]; ok {
		return sym
	}
	sym, err := tableLib.symbol(name)
	if err != nil {
		panic(fmt.Sprintf("resolve %s: %v", name, err))
	}
	tableSyms[name] = sym
	return sym
}

func tableOut(slot *capi.Instance, which uintptr) uint64 {
	return uint64(callTable(tableRawSym("viva_table_out"), slot.InstancePointer(), which))
}

func tableOutI(slot *capi.Instance, which uintptr) int32 {
	return int32(int64(tableOut(slot, which)))
}

func tableOutU(slot *capi.Instance, which uintptr) uint64 {
	return tableOut(slot, which)
}

const (
	tableFieldFlags = iota
	tableFieldSelectedCount
	tableFieldSelectedRow
	tableFieldSelectedKey
	tableFieldFocusedRow
	tableFieldFocusedKey
	tableFieldSortColumn
	tableFieldSortColumnKey
	tableFieldSortDirection
	tableFieldClickedRow
	tableFieldClickedRowKey
	tableFieldClickedColumn
	tableFieldClickedColumnKey
	tableFieldClickedFilter
	tableFieldClickedFilterKey
)

func tableQueueSelect(t *testing.T, slot *capi.Instance, mode uint32, rowKey uint64, rowIndex int32) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_queue_select"), slot.InstancePointer(),
		uintptr(mode), uintptr(rowKey), uintptr(uint32(rowIndex)))); st != 0 {
		t.Fatalf("queue select: status %s", capi.Status(st))
	}
}

func tableQueueSort(t *testing.T, slot *capi.Instance, direction uint32, columnKey uint64, columnIndex int32) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_queue_sort"), slot.InstancePointer(),
		uintptr(direction), uintptr(columnKey), uintptr(uint32(columnIndex)))); st != 0 {
		t.Fatalf("queue sort: status %s", capi.Status(st))
	}
}

func tableQueueFocus(t *testing.T, slot *capi.Instance, mode uint32, rowKey uint64, rowIndex int32) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_queue_focus"), slot.InstancePointer(),
		uintptr(mode), uintptr(rowKey), uintptr(uint32(rowIndex)))); st != 0 {
		t.Fatalf("queue focus: status %s", capi.Status(st))
	}
}

func tablePendingStatus(t *testing.T, slot *capi.Instance) int32 {
	t.Helper()
	return int32(callTable(tableSym(t, "viva_table_pending_status"), slot.InstancePointer()))
}

func tableSetQuery(t *testing.T, slot *capi.Instance, rowKey uint64, rowIndex int32) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_set_query"), slot.InstancePointer(),
		uintptr(rowKey), uintptr(uint32(rowIndex)))); st != 0 {
		t.Fatalf("set query: status %s", capi.Status(st))
	}
}

func tableClearQuery(t *testing.T, slot *capi.Instance) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_clear_query"), slot.InstancePointer())); st != 0 {
		t.Fatalf("clear query: status %s", capi.Status(st))
	}
}

func tableQueryStatus(t *testing.T, slot *capi.Instance) int32 {
	t.Helper()
	return int32(callTable(tableSym(t, "viva_table_query_status"), slot.InstancePointer()))
}

func tableQueryChosen(t *testing.T, slot *capi.Instance) uint32 {
	t.Helper()
	return uint32(callTable(tableSym(t, "viva_table_query_chosen"), slot.InstancePointer()))
}

func tableSeen(t *testing.T, slot *capi.Instance, which uint32) uint64 {
	t.Helper()
	return uint64(callTable(tableSym(t, "viva_table_seen"), slot.InstancePointer(), uintptr(which)))
}

func tableResetSeen(t *testing.T, slot *capi.Instance) {
	t.Helper()
	if st := int32(callTable(tableSym(t, "viva_table_reset_seen"), slot.InstancePointer())); st != 0 {
		t.Fatalf("reset seen: status %s", capi.Status(st))
	}
}

func tableStaleOp(t *testing.T, slot *capi.Instance, which uint32) int32 {
	t.Helper()
	return int32(callTable(tableSym(t, "viva_table_stale_op"), slot.InstancePointer(), uintptr(which)))
}

// ---- Go reference table scene -------------------------------------------

type tableRefRow struct {
	key   uint64
	cells [3]string
}

var tableRefBaseRows = []tableRefRow{
	{101, [3]string{"Ada", "Founder", "98"}},
	{102, [3]string{"Ben", "Builder", "85"}},
	{103, [3]string{"Cara", "Designer", "91"}},
	{104, [3]string{"Dan", "Driver", "77"}},
	{105, [3]string{"Eva", "Editor", "88"}},
	{106, [3]string{"Fay", "Analyst", "64"}},
}

type tableRefSource struct{ rows []tableRefRow }

func (s *tableRefSource) Len() int { return len(s.rows) }

func (s *tableRefSource) Cell(row, column int) string {
	if row < 0 || row >= len(s.rows) || column < 0 || column >= len(s.rows[row].cells) {
		return ""
	}
	return s.rows[row].cells[column]
}

type tableRefScene struct {
	state   ui.TableState
	source  tableRefSource
	sortKey uint64
	desc    bool
}

func newTableRefScene() (*tableRefScene, func()) {
	m := &tableRefScene{}
	m.orderRows()
	return m, m.view
}

func (m *tableRefScene) orderRows() {
	rows := append([]tableRefRow(nil), tableRefBaseRows...)
	if m.sortKey != 0 {
		col := 0
		for i, k := range []uint64{11, 12, 13} {
			if k == m.sortKey {
				col = i
			}
		}
		for i := 1; i < len(rows); i++ {
			cur := rows[i]
			j := i - 1
			for j >= 0 {
				prev := rows[j]
				cmp := strings.Compare(prev.cells[col], cur.cells[col])
				after := cmp > 0
				if m.desc {
					after = cmp < 0
				}
				if cmp == 0 {
					after = prev.key > cur.key
				}
				if after {
					rows[j+1] = rows[j]
					j--
				} else {
					break
				}
			}
			rows[j+1] = cur
		}
	}
	m.source.rows = rows
}

func (m *tableRefScene) reorder() {
	prev := m.source.rows
	selKey := uint64(0)
	if sel := m.state.Selected(); sel >= 0 && sel < len(prev) {
		selKey = prev[sel].key
	}
	m.orderRows()
	if selKey != 0 {
		for i, r := range m.source.rows {
			if r.key == selKey {
				m.state.Select(i)
				break
			}
		}
	}
}

func (m *tableRefScene) view() {
	ui.Column().Width(440).Height(340).Gap(8).PadSides(10, 10, 10, 10).Children(func() {
		cols := []ui.TableColumn{
			{Title: "Name", Width: 120, Alignment: ui.TableAlignLeft, Sortable: true},
			{Title: "Role", Width: 100, Alignment: ui.TableAlignLeft, Sortable: true, Filterable: true},
			{Title: "Score", Width: 0, Alignment: ui.TableAlignRight, Sortable: true},
		}
		m.reorder()
		src := &m.source
		b := ui.Table(&m.state, ui.TableSpec{
			Columns:     cols,
			Source:      src,
			RowHeight:   30,
			FontSize:    14,
			CellPadding: 8,
			Striped:     true,
		}).Width(420).Height(260)
		if col, ok := b.HeaderClicked(); ok && col >= 0 && col < len(cols) && cols[col].Sortable {
			m.state.SortBy(col)
		}
		if col, desc, sorted := m.state.Sort(); sorted && col >= 0 && col < len(cols) {
			m.sortKey = tableColumnKey(cols[col])
			m.desc = desc
		} else {
			m.sortKey = 0
			m.desc = false
		}
		m.reorder()
		ui.Text("Tick: 0")
	})
}

func tableColumnKey(c ui.TableColumn) uint64 {
	switch c.Title {
	case "Name":
		return 11
	case "Role":
		return 12
	case "Score":
		return 13
	}
	return 0
}

func tableClickText(t *testing.T, driver *app.Driver, text string) {
	t.Helper()
	txt, ok := textMap(t, driver.Snapshot())[text]
	if !ok {
		t.Fatalf("no text %q", text)
	}
	if err := driver.Click(txt.Bounds.X+txt.Bounds.Width/2, txt.Bounds.Y+txt.Bounds.Height/2); err != nil {
		t.Fatalf("click %q: %v", text, err)
	}
}

func TestTableMatchesGoReference(t *testing.T) {
	slot := mountTable(t, 1)
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	_, goView := newTableRefScene()
	goDriver := openPageView(t, goView)
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())

	if got := tableOutI(slot, tableFieldSelectedRow); got != -1 {
		t.Fatalf("initial selected_row = %d, want -1", got)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 0 {
		t.Fatalf("initial selected_key = %d, want 0", got)
	}
	if got := tableOutI(slot, tableFieldSortColumn); got != -1 {
		t.Fatalf("initial sort_column = %d, want -1", got)
	}

	// Clicking a row selects it and reports the stable row key.
	tableResetSeen(t, slot)
	tableClickText(t, cDriver, "Cara")
	tableClickText(t, goDriver, "Cara")
	if err := cDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := goDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
	if got := tableOutI(slot, tableFieldSelectedRow); got != 2 {
		t.Fatalf("clicked selected_row = %d, want 2", got)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 103 {
		t.Fatalf("clicked selected_key = %d, want 103", got)
	}
	if got := tableSeen(t, slot, 0); got != 103 {
		t.Fatalf("seen clicked row key = %d, want 103", got)
	}
	if got := tableSeen(t, slot, 4); got != 1 {
		t.Fatalf("seen changed flag = %d, want 1", got)
	}

	// Header click sorts through the native SortBy cycle; the client sorts
	// its own rows from the reported stable column key on the next paint.
	tableResetSeen(t, slot)
	header := hitOf(t, cDriver.Snapshot(), "Role")
	hx, hy := header.Bounds.X+header.Bounds.Width/4, header.Bounds.Y+header.Bounds.Height/2
	if err := cDriver.Click(hx, hy); err != nil {
		t.Fatalf("click Role header: %v", err)
	}
	if err := goDriver.Click(hx, hy); err != nil {
		t.Fatalf("click Role header in Go: %v", err)
	}
	if err := cDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := goDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
	if got := tableOutU(slot, tableFieldSortColumnKey); got != 12 {
		t.Fatalf("sorted column key = %d, want 12", got)
	}
	if got := tableOutU(slot, tableFieldSortDirection); got != 1 {
		t.Fatalf("sort direction = %d, want ascending", got)
	}
	if got := tableSeen(t, slot, 1); got != 12 {
		t.Fatalf("seen clicked column key = %d, want 12", got)
	}
	if got := tableSeen(t, slot, 3); got != 1 {
		t.Fatalf("seen sort_changed flag = %d, want 1", got)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 103 {
		t.Fatalf("selected key after sort = %d, want 103", got)
	}
	cTexts := textMap(t, cDriver.Snapshot())
	if !(cTexts["Analyst"].Bounds.Y < cTexts["Builder"].Bounds.Y) {
		t.Fatalf("ascending Role order wrong: Analyst.Y=%v Builder.Y=%v", cTexts["Analyst"].Bounds.Y, cTexts["Builder"].Bounds.Y)
	}

	// Click again: descending.
	header = hitOf(t, cDriver.Snapshot(), "Role")
	hx, hy = header.Bounds.X+header.Bounds.Width/4, header.Bounds.Y+header.Bounds.Height/2
	if err := cDriver.Click(hx, hy); err != nil {
		t.Fatalf("click Role header again: %v", err)
	}
	if err := goDriver.Click(hx, hy); err != nil {
		t.Fatalf("click Role header again in Go: %v", err)
	}
	if err := cDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := goDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
	if got := tableOutU(slot, tableFieldSortDirection); got != 2 {
		t.Fatalf("sort direction = %d, want descending", got)
	}
	cTexts = textMap(t, cDriver.Snapshot())
	if !(cTexts["Founder"].Bounds.Y < cTexts["Builder"].Bounds.Y) {
		t.Fatalf("descending Role order wrong: Founder.Y=%v Builder.Y=%v", cTexts["Founder"].Bounds.Y, cTexts["Builder"].Bounds.Y)
	}

	// Click a third time: sort cleared, source order restored.
	header = hitOf(t, cDriver.Snapshot(), "Role")
	hx, hy = header.Bounds.X+header.Bounds.Width/4, header.Bounds.Y+header.Bounds.Height/2
	if err := cDriver.Click(hx, hy); err != nil {
		t.Fatalf("click Role header third time: %v", err)
	}
	if err := goDriver.Click(hx, hy); err != nil {
		t.Fatalf("click Role header third time in Go: %v", err)
	}
	if err := cDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := goDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
	if got := tableOutU(slot, tableFieldSortDirection); got != 0 {
		t.Fatalf("sort direction after clear = %d, want none", got)
	}

	// Filter button click reports the stable column key without changing rows.
	tableResetSeen(t, slot)
	tableClickText(t, cDriver, "Ada")
	tableClickText(t, goDriver, "Ada")
	filter := hitOf(t, cDriver.Snapshot(), "Filter")
	fx, fy := filter.Bounds.X+filter.Bounds.Width/2, filter.Bounds.Y+filter.Bounds.Height/2
	if err := cDriver.Click(fx, fy); err != nil {
		t.Fatalf("click Filter: %v", err)
	}
	if err := goDriver.Click(fx, fy); err != nil {
		t.Fatalf("click Filter in Go: %v", err)
	}
	if err := cDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := goDriver.Paint(); err != nil {
		t.Fatal(err)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
	if got := tableSeen(t, slot, 2); got != 12 {
		t.Fatalf("seen clicked filter key = %d, want 12", got)
	}
}

// TestTablePixelsMatchGoReference compares the rendered frame with the Go
// reference when the headless renderer is available (-tags vivahead).
func TestTablePixelsMatchGoReference(t *testing.T) {
	slot := mountTable(t, 1)
	warmHeadless(t)
	cSession := openHeadlessView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}, ui.PageConfig{}, headless.Options{Scale: 1, ReferenceText: true})
	_, goView := newTableRefScene()
	goSession := openHeadlessView(t, func() {
		ui.Column().Fill().Children(goView)
	}, ui.PageConfig{}, headless.Options{Scale: 1, ReferenceText: true})
	compareStyleSnapshots(t, cSession.Snapshot(), goSession.Snapshot())
	cImage, err := cSession.Image()
	if err != nil {
		if errors.Is(err, headless.ErrNoRenderer) {
			t.Skip("headless renderer unavailable (macOS needs -tags vivahead for pixel screenshots)")
		}
		t.Fatalf("C Image: %v", err)
	}
	goImage, err := goSession.Image()
	if err != nil {
		t.Fatalf("Go Image: %v", err)
	}
	compareImages(t, cImage, goImage)
}

// TestTableStableKeysAcrossReorder selects a row and a column, reverses the
// declaration order the client supplies, and checks that both keys survive.
func TestTableStableKeysAcrossReorder(t *testing.T) {
	slot := mountTable(t, 1)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.View() })
	})
	tableClickText(t, driver, "Cara")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 103 {
		t.Fatalf("selected key = %d, want 103", got)
	}
	tableSetReverse(t, slot, 1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 103 {
		t.Fatalf("selected key after reverse = %d, want 103", got)
	}
	if got := tableOutI(slot, tableFieldSelectedRow); got != 3 {
		t.Fatalf("selected row after reverse = %d, want 3", got)
	}
	tableQueueSort(t, slot, 1, 11, -1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutI(slot, tableFieldSortColumn); got != 2 {
		t.Fatalf("sort column after reversed columns = %d, want 2", got)
	}
	if got := tableOutU(slot, tableFieldSortColumnKey); got != 11 {
		t.Fatalf("sort column key = %d, want 11", got)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 103 {
		t.Fatalf("selected key after sort = %d, want 103", got)
	}
	if got := tableOutI(slot, tableFieldSelectedRow); got != 2 {
		t.Fatalf("selected row after sorted reverse = %d, want 2", got)
	}
}

// TestTableMultiSelectionAndChosen exercises programmatic selection modes and
// the chosen query on a checkbox table.
func TestTableMultiSelectionAndChosen(t *testing.T) {
	slot := mountTable(t, 2)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.View() })
	})
	tableSetQuery(t, slot, 101, -1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if st := tableQueryStatus(t, slot); st != 0 {
		t.Fatalf("initial chosen status: %s", capi.Status(st))
	}
	if got := tableQueryChosen(t, slot); got != 0 {
		t.Fatalf("initial chosen(101) = %d, want 0", got)
	}
	tableQueueSelect(t, slot, 2, 101, -1) // ADD
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if st := tablePendingStatus(t, slot); st != 0 {
		t.Fatalf("select ADD status: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableQueryChosen(t, slot); got != 1 {
		t.Fatalf("chosen(101) after ADD = %d, want 1", got)
	}
	if got := tableOutU(slot, tableFieldSelectedCount); got != 1 {
		t.Fatalf("selected count after ADD = %d, want 1", got)
	}
	tableQueueSelect(t, slot, 2, 103, -1) // ADD
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if st := tablePendingStatus(t, slot); st != 0 {
		t.Fatalf("second select ADD status: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedCount); got != 2 {
		t.Fatalf("selected count after second ADD = %d, want 2", got)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 103 {
		t.Fatalf("anchor selected key = %d, want 103", got)
	}
	// Query the other chosen key by stable key.
	tableSetQuery(t, slot, 101, -1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableQueryChosen(t, slot); got != 1 {
		t.Fatalf("chosen(101) = %d, want 1", got)
	}
	tableSetQuery(t, slot, 0, 2)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableQueryChosen(t, slot); got != 1 {
		t.Fatalf("chosen(row_index=2) = %d, want 1", got)
	}
	tableQueueSelect(t, slot, 1, 101, -1) // TOGGLE off
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedCount); got != 1 {
		t.Fatalf("selected count after TOGGLE off = %d, want 1", got)
	}
	tableSetQuery(t, slot, 101, -1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableQueryChosen(t, slot); got != 0 {
		t.Fatalf("chosen(101) after TOGGLE off = %d, want 0", got)
	}
	tableQueueSelect(t, slot, 3, 0, -1) // CLEAR
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedCount); got != 0 {
		t.Fatalf("selected count after CLEAR = %d, want 0", got)
	}
	tableClearQuery(t, slot)
}

// TestTableFocusAndKeyboard focuses a row through the host call and moves the
// selection with the native table's arrow-key handling.
func TestTableFocusAndKeyboard(t *testing.T) {
	slot := mountTable(t, 1)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.View() })
	})
	tableQueueFocus(t, slot, 0, 104, -1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if st := tablePendingStatus(t, slot); st != 0 {
		t.Fatalf("focus status: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldFocusedKey); got != 104 {
		t.Fatalf("focused key = %d, want 104", got)
	}
	if got := tableOutI(slot, tableFieldFocusedRow); got != 3 {
		t.Fatalf("focused row = %d, want 3", got)
	}
	if got := tableOutU(slot, tableFieldFlags); got&16 == 0 {
		t.Fatalf("flags = %d, want focused bit", got)
	}
	if err := driver.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 105 {
		t.Fatalf("selected key after Down = %d, want 105", got)
	}
	if got := tableOutU(slot, tableFieldFocusedKey); got != 105 {
		t.Fatalf("focused key after Down = %d, want 105", got)
	}
	// Clear focus through the host call.
	tableQueueFocus(t, slot, 1, 0, -1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutI(slot, tableFieldFocusedRow); got != -1 {
		t.Fatalf("focused row after clear = %d, want -1", got)
	}
}

// TestTableRedrawAndLifecycle checks request_redraw, disable draining and
// reclaiming left-over table states, and a fresh state after Enable.
func TestTableRedrawAndLifecycle(t *testing.T) {
	before := capi.Stats().TableStates
	slot := mountTable(t, 1)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.View() })
	})
	if !hasLabel(driver.Snapshot(), "Ada") {
		t.Fatal("table rows not declared")
	}
	if capi.Stats().TableStates <= before {
		t.Fatalf("TableStates = %d after draw, want > %d", capi.Stats().TableStates, before)
	}
	tableClickText(t, driver, "Ben")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 102 {
		t.Fatalf("selected key = %d, want 102", got)
	}

	tableSetTick(t, slot, 1)
	rev := slot.Revision()
	if st := tableRequestRedraw(t, slot); st != 0 {
		t.Fatalf("request redraw: %s", capi.Status(st))
	}
	if slot.Revision() != rev+1 {
		t.Fatalf("revision = %d, want %d", slot.Revision(), rev+1)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasLabel(driver.Snapshot(), "Tick: 1") {
		t.Fatal("redraw did not declare the updated tick text")
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 102 {
		t.Fatalf("selected key after redraw = %d, want 102", got)
	}

	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if got := capi.Stats().TableStates; got != before {
		t.Fatalf("TableStates after Disable = %d, want %d", got, before)
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	tableSetScene(t, slot, 1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 0 {
		t.Fatalf("selected key after Enable = %d, want fresh 0", got)
	}
	if got := tableOutI(slot, tableFieldSelectedRow); got != -1 {
		t.Fatalf("selected row after Enable = %d, want fresh -1", got)
	}
	if got := tableOutU(slot, tableFieldSortColumnKey); got != 0 {
		t.Fatalf("sort key after Enable = %d, want fresh 0", got)
	}
}

// TestTableStaleContext rejects state calls with a context from an earlier draw.
func TestTableStaleContext(t *testing.T) {
	slot := mountTable(t, 1)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	for which := uint32(0); which < 4; which++ {
		if st := tableStaleOp(t, slot, which); st != int32(capi.StatusStaleCtx) {
			t.Fatalf("stale op %d = %s, want STALE_CTX", which, capi.Status(st))
		}
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := tableOutU(slot, tableFieldSelectedKey); got != 0 {
		t.Fatalf("stale ops changed selection: selected_key=%d", got)
	}
}

// TestTableErrorProbes runs a battery of malformed calls in C and checks each
// status, that failed ends leave out untouched, and that the live table and
// the pending builder are cleaned up.
func TestTableErrorProbes(t *testing.T) {
	slot := mountTable(t, 1)
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	tableSetProbe(t, slot, 1)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	count := int32(callTable(tableSym(t, "viva_table_probe_count"), slot.InstancePointer()))
	got := make([]int32, count)
	for i := int32(0); i < count; i++ {
		got[i] = int32(callTable(tableSym(t, "viva_table_probe_status"), slot.InstancePointer(), uintptr(i)))
	}
	if ok := uint32(callTable(tableSym(t, "viva_table_probe_out_ok"), slot.InstancePointer())); ok != 1 {
		t.Fatal("failed table end modified the out sentinel")
	}
	want1 := []int32{
		1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 4, 4, 4, 1, 1,
		0, 1, 1, 0, 1, 0, 1, 0, 1, 0, 0, 1, 1, 1,
		0, 0, 1, 1, 0, 0, 1, 0, 0, 1, 0, 0, 4, 0, 1,
		0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1,
		1, 1, 1, 1, 1, 1, 1, 1, 1,
	}
	if count != int32(len(want1)) {
		t.Fatalf("probe status count = %d, want %d: %v", count, len(want1), got)
	}
	for i := range want1 {
		if got[i] != want1[i] {
			t.Fatalf("probe[%d] = %d (%s), want %d (%s)\nall: %v", i, got[i], capi.Status(got[i]), want1[i], capi.Status(want1[i]), got)
		}
	}
	if !slot.Active() {
		t.Fatal("slot became inactive after error probes")
	}
	if !hasLabel(driver.Snapshot(), "Ada") {
		t.Fatal("live table disappeared after error probes")
	}

	tableSetProbe(t, slot, 2)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	count = int32(callTable(tableSym(t, "viva_table_probe_count"), slot.InstancePointer()))
	got2 := make([]int32, count)
	for i := int32(0); i < count; i++ {
		got2[i] = int32(callTable(tableSym(t, "viva_table_probe_status"), slot.InstancePointer(), uintptr(i)))
	}
	want2 := []int32{
		0, 0, 1, 1, 1, 1, 0, 1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 0, 1,
	}
	if count != int32(len(want2)) {
		t.Fatalf("cleanup probe status count = %d, want %d: %v", count, len(want2), got2)
	}
	for i := range want2 {
		if got2[i] != want2[i] {
			t.Fatalf("cleanup probe[%d] = %d (%s), want %d (%s)\nall: %v", i, got2[i], capi.Status(got2[i]), want2[i], capi.Status(want2[i]), got2)
		}
	}
	if ok := uint32(callTable(tableSym(t, "viva_table_probe_out_ok"), slot.InstancePointer())); ok != 1 {
		t.Fatal("cleanup probe recorded a bad sentinel")
	}
	tableSetProbe(t, slot, 0)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasLabel(driver.Snapshot(), "Ada") {
		t.Fatal("live table disappeared after cleanup probe")
	}
}

// TestTablePendingFailsDraw ensures a table left pending when draw returns is
// a draw error and releases its pending builder.
func TestTablePendingFailsDraw(t *testing.T) {
	slot := mountTable(t, 4)
	_ = openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	if slot.Active() {
		t.Fatal("slot stayed active after draw left a table pending")
	}
	if err := capi.LastError(); err == nil || !strings.Contains(err.Error(), "pending") {
		t.Fatalf("LastError = %v, want pending table error", err)
	}
}
