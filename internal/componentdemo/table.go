package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/ui"
)

var (
	tableUI   = tree.Feature("table")
	tableMode = tree.Sub(tableUI, tree.Name("mode"))
)

var tableComponent = Component{
	ID: "table", Title: "Table", Category: "Data Display", Summary: "紧凑、可选择的原生数据表格。",
	paint: (*State).paintTable,
	Examples: []Example{
		{ID: "default", Title: "账单列表", Description: "表头、三行数据、页脚与说明文字。", Snippet: `rows := tree.Sub(page, tree.Name("row"))
table := components.BeginTable(canvas, theme, bounds, columns)
table.Header([]string{"Item", "Status", "Amount"})
for index, cells := range bills {
    table.Row(rows.At(index), cells[:], false)
}
table.Footer([]string{"Total", "3 items", "¥ 4,540"})
table.Caption("Click any data row to see its interactive feedback.")`, PageSnippet: `bills := ui.TableRows{
    {"Design system", "Paid", "¥ 2,400"},
    {"Desktop build", "Processing", "¥ 860"},
    {"Performance audit", "Unpaid", "¥ 1,280"},
}
columns := []style.TableColumn{
    {Title: "Item", Width: 112, Alignment: style.TableAlignLeft},
    {Title: "Status", Width: 88, Alignment: style.TableAlignCenter},
    {Title: "Amount", Width: 0, Alignment: style.TableAlignRight},
}
ui.Table(&m.table, ui.TableSpec{
    Columns: columns,
    Source:  &bills,
})
ui.Text("Total · 3 items · ¥ 4,540").Muted()
ui.Text("Click any data row to see its interactive feedback.").Muted()`, PageSnippetZh: `bills := ui.TableRows{
    {"设计系统", "已支付", "¥ 2,400"},
    {"桌面构建", "处理中", "¥ 860"},
    {"性能审计", "待付款", "¥ 1,280"},
}
columns := []style.TableColumn{
    {Title: "项目", Width: 112, Alignment: style.TableAlignLeft},
    {Title: "状态", Width: 88, Alignment: style.TableAlignCenter},
    {Title: "金额", Width: 0, Alignment: style.TableAlignRight},
}
ui.Table(&m.table, ui.TableSpec{
    Columns: columns,
    Source:  &bills,
})
ui.Text("合计 · 3 项 · ¥ 4,540").Muted()
ui.Text("点击任意数据行以查看交互反馈。").Muted()`},
		{ID: "selection", Title: "选择状态", Description: "点击稳定行 ID 切换调用方持有的选择位。", Snippet: `rows := tree.Sub(page, tree.Name("row"))
table := components.BeginTable(canvas, theme, bounds, columns)
table.Header([]string{"Item", "Status", "Amount"})
for index, cells := range bills {
    selected := flags&(1<<index) != 0
    if table.RowAt(rows, index, cells[:], selected) {
        flags ^= 1 << index
    }
}
table.Footer([]string{"Total", "3 items", "¥ 4,540"})`, PageSnippet: `bills := ui.TableRows{
    {"Design system", "Paid", "¥ 2,400"},
    {"Desktop build", "Processing", "¥ 860"},
    {"Performance audit", "Unpaid", "¥ 1,280"},
}
columns := []style.TableColumn{
    {Width: 112, Alignment: style.TableAlignLeft},
    {Width: 88, Alignment: style.TableAlignCenter},
    {Width: 0, Alignment: style.TableAlignRight},
}
table := ui.Table(&m.table, ui.TableSpec{
    Columns: columns,
    Headers: []string{"Item", "Status", "Amount"},
    Source:  &bills,
})
if row, ok := table.RowClicked(); ok {
    m.table.Select(row)
}
if row := m.table.Selected(); row >= 0 {
    ui.Text("Selected: "+bills[row][0]).Muted()
}
ui.Text("Total · 3 items · ¥ 4,540").Muted()`, PageSnippetZh: `bills := ui.TableRows{
    {"设计系统", "已支付", "¥ 2,400"},
    {"桌面构建", "处理中", "¥ 860"},
    {"性能审计", "待付款", "¥ 1,280"},
}
columns := []style.TableColumn{
    {Width: 112, Alignment: style.TableAlignLeft},
    {Width: 88, Alignment: style.TableAlignCenter},
    {Width: 0, Alignment: style.TableAlignRight},
}
table := ui.Table(&m.table, ui.TableSpec{
    Columns: columns,
    Headers: []string{"项目", "状态", "金额"},
    Source:  &bills,
})
if row, ok := table.RowClicked(); ok {
    m.table.Select(row)
}
if row := m.table.Selected(); row >= 0 {
    ui.Text("Selected: "+bills[row][0]).Muted()
}
ui.Text("合计 · 3 项 · ¥ 4,540").Muted()`},
		{ID: "alignment", Title: "列对齐", Description: "左、中、右三种列内文字对齐。", Snippet: `columns := []components.TableColumn{
    {Width: 112, Alignment: components.TableAlignLeft},
    {Width: 88, Alignment: components.TableAlignCenter},
    {Alignment: components.TableAlignRight},
}
table := components.BeginTable(canvas, theme, bounds, columns)
table.Header([]string{"Item", "Status", "Amount"})
for _, cells := range bills {
    table.Row(gfx.ID{}, cells[:], false)
}
table.Caption("Item is left-aligned, status centered, amount right-aligned.")`, PageSnippet: `bills := ui.TableRows{
    {"Design system", "Paid", "¥ 2,400"},
    {"Desktop build", "Processing", "¥ 860"},
    {"Performance audit", "Unpaid", "¥ 1,280"},
}
columns := []style.TableColumn{
    {Title: "Item", Width: 112, Alignment: style.TableAlignLeft},
    {Title: "Status", Width: 88, Alignment: style.TableAlignCenter},
    {Title: "Amount", Alignment: style.TableAlignRight},
}
ui.Table(&m.table, ui.TableSpec{
    Columns: columns,
    Source:  &bills,
})
ui.Text("Item is left-aligned, status centered, amount right-aligned.").Muted()`, PageSnippetZh: `bills := ui.TableRows{
    {"设计系统", "已支付", "¥ 2,400"},
    {"桌面构建", "处理中", "¥ 860"},
    {"性能审计", "待付款", "¥ 1,280"},
}
columns := []style.TableColumn{
    {Title: "项目", Width: 112, Alignment: style.TableAlignLeft},
    {Title: "状态", Width: 88, Alignment: style.TableAlignCenter},
    {Title: "金额", Alignment: style.TableAlignRight},
}
ui.Table(&m.table, ui.TableSpec{
    Columns: columns,
    Source:  &bills,
})
ui.Text("项目左对齐，状态居中，金额右对齐。").Muted()`},
		{ID: "checked", Title: "多选与勾选列", Description: "Selection 让用户选多行：Shift 加点击或方向键连选，Primary（macOS 为 Command）加点击增减，Primary+A 全选。Checkboxes 在最左加一列复选框，显示并修改同一个 Selection；表头复选框全选或清空，部分选中时为半选。列索引仍是 Columns 的。", Snippet: `// m.chosen is a ui.Selection kept in the model: the rows chosen.
m.table.Selection = &m.chosen
ui.Table(&m.table, ui.TableSpec{
    Columns:    m.columns,
    Source:     &m.bills,
    Checkboxes: true,
})
if m.table.Changed() {
    // the user chose rows: a click, Shift or Primary with a click, a checkbox, the keys
}
// m.chosen.Has(row) says whether a row is chosen; m.chosen.Len() how many.`, PageSnippet: `// m.chosen is a ui.Selection kept in the model: the rows chosen.
m.table.Selection = &m.chosen
ui.Table(&m.table, ui.TableSpec{
    Columns:    m.columns,
    Source:     &m.bills,
    Checkboxes: true,
})
if m.table.Changed() {
    // the user chose rows: a click, Shift or Primary with a click, a checkbox, the keys
}
// m.chosen.Has(row) says whether a row is chosen; m.chosen.Len() how many.`, PageSnippetZh: `// m.chosen is a ui.Selection kept in the model: the rows chosen.
m.table.Selection = &m.chosen
ui.Table(&m.table, ui.TableSpec{
    Columns:    m.columns,
    Source:     &m.bills,
    Checkboxes: true,
})
if m.table.Changed() {
    // the user chose rows: a click, Shift or Primary with a click, a checkbox, the keys
}
// m.chosen.Has(row) says whether a row is chosen; m.chosen.Len() how many.`},
		{ID: "filter", Title: "列过滤按钮", Description: "Filterable 在表头末尾加漏斗按钮，Filtered 表示该列已过滤；按钮被按下时 FilterClicked 报告列，用 HeaderRect 定位应用自己的筛选菜单。", Snippet: `// m.columns has Filterable set on the Status column, and Filtered while its filter is on.
table := ui.Table(&m.table, ui.TableSpec{Columns: m.columns, Source: &m.bills})
if column, ok := table.FilterClicked(); ok {
    // open a choice anchored at m.table.HeaderRect(column); the application filters its rows
}`, PageSnippet: `// m.columns has Filterable set on the Status column, and Filtered while its filter is on.
table := ui.Table(&m.table, ui.TableSpec{Columns: m.columns, Source: &m.bills})
if column, ok := table.FilterClicked(); ok {
    // open a choice anchored at m.table.HeaderRect(column); the application filters its rows
}`, PageSnippetZh: `// m.columns has Filterable set on the Status column, and Filtered while its filter is on.
table := ui.Table(&m.table, ui.TableSpec{Columns: m.columns, Source: &m.bills})
if column, ok := table.FilterClicked(); ok {
    // open a choice anchored at m.table.HeaderRect(column); the application filters its rows
}`},
		{ID: "overflow", Title: "溢出与表头", Description: "放不下的单元格以省略号结尾；FitTableHeadings 让定宽列至少放得下自己的表头。", Snippet: `columns := []components.TableColumn{{Width: 96}, {Width: 40}, {Alignment: components.TableAlignRight}}
headings := []string{"Item", "Status", "Amount"}
components.FitTableHeadings(canvas, theme, columns, headings)
table := components.BeginTable(canvas, theme, bounds, columns)
table.Header(headings)
for _, cells := range bills {
    table.Row(gfx.ID{}, cells[:], false)
}
table.Caption("Item is cut with an ellipsis; Status grew to hold its heading.")`, PageSnippet: `bills := ui.TableRows{
    {"Design system", "Paid", "¥ 2,400"},
    {"Desktop build", "Processing", "¥ 860"},
    {"Performance audit", "Unpaid", "¥ 1,280"},
}
columns := []style.TableColumn{{Width: 96}, {Width: 40}, {Alignment: style.TableAlignRight}}
ui.Table(&m.table, ui.TableSpec{
    Columns: columns,
    Headers: []string{"Item", "Status", "Amount"},
    FitHeadings: true,
    Source:  &bills,
})
ui.Text("Item is cut with an ellipsis; Status grew to hold its heading.").Muted()`, PageSnippetZh: `bills := ui.TableRows{
    {"设计系统", "已支付", "¥ 2,400"},
    {"桌面构建", "处理中", "¥ 860"},
    {"性能审计", "待付款", "¥ 1,280"},
}
columns := []style.TableColumn{{Width: 96}, {Width: 40}, {Alignment: style.TableAlignRight}}
ui.Table(&m.table, ui.TableSpec{
    Columns: columns,
    Headers: []string{"项目", "状态", "金额"},
    FitHeadings: true,
    Source:  &bills,
})
ui.Text("项目被省略号截断；状态列已长到放得下表头。").Muted()`},
		{ID: "overview", Title: "总览", Description: "默认、选择、对齐、多选、筛选与溢出在同一个窗口切换。", Height: 520},
	},
}

// tableDemo keeps the page Table's selection, row scope and the data the table
// reads each paint. The slices live here because the page retains the spec, so a
// warm paint allocates nothing.
type tableDemo struct {
	state   ui.TableState
	checked ui.Selection
	// filterColumns is the columns with the filter button set, kept so a warm paint allocates nothing.
	filterColumns []style.TableColumn
	rows          [3][3]string
	source        ui.TableRows
	columns       []style.TableColumn
	footer        string
	caption       string
}

var tableDemos = map[*State]map[string]*tableDemo{}

func tableDemoFor(state *State, mode string) *tableDemo {
	demos := tableDemos[state]
	if demos == nil {
		demos = map[string]*tableDemo{}
		tableDemos[state] = demos
	}
	if demo := demos[mode]; demo != nil {
		return demo
	}
	demo := &tableDemo{
		rows: [3][3]string{
			{state.Text("设计系统", "Design system"), state.Text("已支付", "Paid"), "¥ 2,400"},
			{state.Text("桌面构建", "Desktop build"), state.Text("处理中", "Processing"), "¥ 860"},
			{state.Text("性能审计", "Performance audit"), state.Text("待付款", "Unpaid"), "¥ 1,280"},
		},
		columns: []style.TableColumn{
			{Title: state.Text("项目", "Item"), Width: 112, Alignment: style.TableAlignLeft},
			{Title: state.Text("状态", "Status"), Width: 88, Alignment: style.TableAlignCenter},
			{Title: state.Text("金额", "Amount"), Width: 0, Alignment: style.TableAlignRight},
		},
		footer:  state.Text("合计 · 3 项 · ¥ 4,540", "Total · 3 items · ¥ 4,540"),
		caption: state.Text("点击任意数据行以查看交互反馈。", "Click any data row to see its interactive feedback."),
	}
	demo.source = ui.TableRows{demo.rows[0][:], demo.rows[1][:], demo.rows[2][:]}
	switch mode {
	case "alignment":
		demo.caption = state.Text("项目左对齐，状态居中，金额右对齐。", "Item is left-aligned, status centered, amount right-aligned.")
	case "overflow":
		// The narrow columns are what the heading fit widens: Status is 40
		// wide as declared and grows to hold its heading.
		demo.columns[0].Width, demo.columns[1].Width = 96, 40
		demo.columns[1].Alignment = style.TableAlignLeft
		demo.caption = state.Text("项目被省略号截断；状态列已长到放得下表头。", "Item is cut with an ellipsis; Status grew to hold its heading.")
	}
	demos[mode] = demo
	return demo
}

// paintTable paints the page Table with its footer, caption and the selection
// bit the caller owns. The overflow example asks the same table to fit its
// headings, so fixed columns grow to hold their localized titles.
func (state *State) paintTable(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintTableOverview(canvas, theme, size)
		return
	}
	state.paintTableMode(canvas, theme, size, state.exampleID, false)
}

// paintTableMode paints the table of one example, and controls (when given) in
// the same page above it.
func (state *State) paintTableMode(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, mode string, withControls bool) {
	state.drawPage(canvas, theme, size, 620, state.Text("Table · 账单", "Table · Bills"), func() {
		if withControls {
			state.paintTableControls()
			mode = tableModeAt(state.values[1])
		}
		demo := tableDemoFor(state, mode)
		spec := ui.TableSpec{
			Columns: demo.columns,
			Source:  &demo.source,
		}
		if mode == "overflow" {
			spec.FitHeadings = true
		}
		if mode == "filter" {
			// The status column's filter is on once its button is pressed.
			columns := append(demo.filterColumns[:0], demo.columns...)
			columns[1].Filterable, columns[1].Filtered = true, state.flags&1 != 0
			spec.Columns = columns
			demo.filterColumns = columns
		}
		demo.state.Selection = nil
		if mode == "checked" {
			demo.state.Selection, spec.Checkboxes = &demo.checked, true
			spec.SelectAllLabel, spec.SelectRowLabel = state.Text("全选", "Select all rows"), state.Text("选择此行", "Select row")
		}
		table := ui.Table(&demo.state, spec)
		if mode == "filter" {
			if _, ok := table.FilterClicked(); ok {
				state.flags ^= 1
			}
		}
		if mode == "selection" {
			if row, ok := table.RowClicked(); ok {
				demo.state.Select(row)
			}
			state.flags = 0
			if selected := demo.state.Selected(); selected >= 0 {
				state.flags = 1 << selected
				ui.Text("Selected: " + demo.rows[selected][0]).Muted()
			}
			ui.Text(demo.footer).Muted()
			return
		}
		ui.Text(demo.footer).Muted()
		ui.Text(demo.caption).Muted()
	})
}

var tableModes = [6]string{"default", "selection", "alignment", "checked", "filter", "overflow"}

// tableModeAt clamps the caller's mode index into the known examples.
func tableModeAt(value int32) string {
	index := int(value)
	if index < 0 || index >= len(tableModes) {
		return tableModes[0]
	}
	return tableModes[index]
}

// paintTableOverview draws one table plus a row of buttons that switches which
// example it shows.
func (state *State) paintTableOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	state.paintTableMode(canvas, theme, size, tableModeAt(state.values[1]), true)
}

// paintTableControls draws the mode buttons of the overview. The pressed button
// is the example the page is showing.
func (state *State) paintTableControls() {
	labels := [6][2]string{
		{"默认", "Default"},
		{"选择", "Selection"},
		{"对齐", "Alignment"},
		{"多选", "Checked"},
		{"筛选", "Filter"},
		{"溢出", "Overflow"},
	}
	ui.Flow().Gap(6).Children(func() {
		for index, mode := range tableModes {
			label := state.Text(labels[index][0], labels[index][1])
			button := ui.Button(label).Small().Hit(tableMode.At(index), label)
			if tableModeAt(state.values[1]) == mode {
				button = button.Secondary()
			} else {
				button = button.Ghost()
			}
			if button.Clicked() {
				state.values[1] = int32(index)
			}
		}
	})
}
