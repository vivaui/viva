package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/pagination"
)

var paginationComponent = Component{
	ID: "pagination", Title: "Pagination", Category: "Navigation", Summary: "调用方持有当前页的紧凑分页控件。",
	paint: (*State).paintPagination, initialize: (*State).initializePagination,
	editable: func(exampleID string) (editableField, bool) {
		return editableField{ID: pagerField}, exampleID == "pager"
	},
	Examples: []Example{
		{ID: "default", Title: "分页导航", Description: "上一页、页码与下一页共同更新当前页。", Snippet: `pages := tree.Sub(page, tree.Name("page"))
pagination := components.BeginPagination(canvas, theme, bounds)
pagination.AddPrevious(tree.ID(page, "previous"), "Previous", current == 1)
pagination.AddPage(pages.At(0), "1", current == 1)
pagination.AddPage(pages.At(1), "2", current == 2)
pagination.AddPage(pages.At(2), "3", current == 3)
pagination.AddEllipsis()
pagination.AddPage(pages.At(4), "8", current == 8)
pagination.AddNext(tree.ID(page, "next"), "Next", current == 8)
if index, ok := canvas.ClickedIn(pages); ok {
    current = int32(index + 1)
    if index == 4 {
        current = 8
    }
}`, PageSnippet: `page := 3
ui.Pagination([]ui.PaginationItem{
    {ID: ui.ID(), Label: "Previous", Kind: ui.PaginationPrevious, Disabled: page == 1},
    {ID: ui.ID(), Label: "1", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "2", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "3", Kind: ui.PaginationPage, Current: true},
    {Kind: ui.PaginationEllipsis},
    {ID: ui.ID(), Label: "8", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "Next", Kind: ui.PaginationNext, Disabled: page == 8},
})`, PageSnippetZh: `page := 3
ui.Pagination([]ui.PaginationItem{
    {ID: ui.ID(), Label: "Previous", Kind: ui.PaginationPrevious, Disabled: page == 1},
    {ID: ui.ID(), Label: "1", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "2", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "3", Kind: ui.PaginationPage, Current: true},
    {Kind: ui.PaginationEllipsis},
    {ID: ui.ID(), Label: "8", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "Next", Kind: ui.PaginationNext, Disabled: page == 8},
})`},
		{ID: "pager", Title: "总数与跳页", Description: "由 Total 自动排出页码窗口，并保持页码在范围内；输入页码后回车跳转。", Snippet: `m.pager = pagination.State{PageSize: 20}
// in the page:
pagination.View("Pages", &m.pager, pagination.Spec{
    Total:     len(m.rows),
    ShowTotal: true,
    Jumper:    true,
})
if m.pager.Changed() {
    // m.pager.Page or m.pager.PageSize moved: load the rows
}`, PageSnippet: `m.pager = pagination.State{PageSize: 20}
// in the page:
pagination.View("Pages", &m.pager, pagination.Spec{
    Total:     len(m.rows),
    ShowTotal: true,
    Jumper:    true,
})
if m.pager.Changed() {
    // m.pager.Page or m.pager.PageSize moved: load the rows
}`, PageSnippetZh: `m.pager = pagination.State{PageSize: 20}
// in the page:
pagination.View("Pages", &m.pager, pagination.Spec{
    Total:     len(m.rows),
    ShowTotal: true,
    Jumper:    true,
})
if m.pager.Changed() {
    // m.pager.Page or m.pager.PageSize moved: load the rows
}`},
		{ID: "sizes", Title: "每页条数", Description: "改变每页条数时保持当前首行可见。", Snippet: `pagination.View("Pages", &m.pager, pagination.Spec{
    Total:       len(m.rows),
    SizeOptions: []int{10, 20, 50},
})`, PageSnippet: `pagination.View("Pages", &m.pager, pagination.Spec{
    Total:       len(m.rows),
    SizeOptions: []int{10, 20, 50},
})`, PageSnippetZh: `pagination.View("Pages", &m.pager, pagination.Spec{
    Total:       len(m.rows),
    SizeOptions: []int{10, 20, 50},
})`},
		{ID: "boundaries", Title: "边界状态", Description: "第一页禁用上一页，并保留省略号。", Snippet: `pages := tree.Sub(page, tree.Name("page"))
current := int32(1)
pagination := components.BeginPagination(canvas, theme, bounds)
pagination.AddPrevious(tree.ID(page, "previous"), "Previous", current == 1)
pagination.AddPage(pages.At(0), "1", current == 1)
pagination.AddPage(pages.At(1), "2", current == 2)
pagination.AddPage(pages.At(2), "3", current == 3)
pagination.AddEllipsis()
pagination.AddPage(pages.At(4), "8", current == 8)
pagination.AddNext(tree.ID(page, "next"), "Next", current == 8)`, PageSnippet: `page := 1
ui.Pagination([]ui.PaginationItem{
    {ID: ui.ID(), Label: "Previous", Kind: ui.PaginationPrevious, Disabled: page == 1},
    {ID: ui.ID(), Label: "1", Kind: ui.PaginationPage, Current: true},
    {ID: ui.ID(), Label: "2", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "3", Kind: ui.PaginationPage},
    {Kind: ui.PaginationEllipsis},
    {ID: ui.ID(), Label: "8", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "Next", Kind: ui.PaginationNext, Disabled: page == 8},
})`, PageSnippetZh: `page := 1
ui.Pagination([]ui.PaginationItem{
    {ID: ui.ID(), Label: "Previous", Kind: ui.PaginationPrevious, Disabled: page == 1},
    {ID: ui.ID(), Label: "1", Kind: ui.PaginationPage, Current: true},
    {ID: ui.ID(), Label: "2", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "3", Kind: ui.PaginationPage},
    {Kind: ui.PaginationEllipsis},
    {ID: ui.ID(), Label: "8", Kind: ui.PaginationPage},
    {ID: ui.ID(), Label: "Next", Kind: ui.PaginationNext, Disabled: page == 8},
})`},
		{ID: "overview", Title: "总览", Description: "分页导航、总数跳页、每页条数与边界切换查看。", Height: 168},
	},
}

var (
	paginationUI       = tree.Feature("pagination")
	paginationPrevious = tree.ID(paginationUI, "previous")
	paginationNext     = tree.ID(paginationUI, "next")
	// paginationCurrent is the lone page button of the compact bar; the current
	// page is not interactive, so a click on it changes nothing.
	paginationCurrent = tree.ID(paginationUI, "current")
	// paginationPage's item i is the i-th visible page button.
	paginationPage = tree.Sub(paginationUI, tree.Name("page"))
)

func (state *State) initializePagination() {
	if state.exampleID == "boundaries" {
		state.values[0] = 1
		return
	}
	state.values[0] = 3
}

// pagerSizes are the page sizes the example offers, made once: a slice made in
// each paint allocates in each paint.
var pagerSizes = []int{10, 20, 50}

var pagerField = tree.ID(paginationUI, "jump")

var paginationMode = tree.Sub(tree.Feature("pagination"), tree.Name("mode"))

var paginationModes = [4]string{"default", "pager", "sizes", "boundaries"}

func paginationModeAt(value int32) string {
	index := int(value)
	if index < 0 || index >= len(paginationModes) {
		return paginationModes[0]
	}
	return paginationModes[index]
}

func (state *State) paintPaginationControls() {
	labels := [4][2]string{{"分页导航", "Pages"}, {"总数与跳页", "Total and jump"}, {"每页条数", "Per page"}, {"边界", "Boundaries"}}
	ui.Flow().Gap(6).Children(func() {
		for index, mode := range paginationModes {
			label := state.Text(labels[index][0], labels[index][1])
			button := ui.Button(label).Small().Hit(paginationMode.At(index), label)
			if paginationModeAt(state.values[1]) == mode {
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

func (state *State) paintPager(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	pager := state.models().pager
	if pager == nil {
		pager = &pagination.State{PageSize: 20, Page: 6}
		state.models().pager = pager
	}
	if state.editing && state.editor != nil && !state.models().pagerBound {
		// The platform edits the jump field; the pager reads what is typed from the same editor.
		state.models().pagerBound = true
		pager.Jumper().Bind(state.editor)
	}
	labels := pagination.Labels{
		Previous: state.Text("上一页", "Previous"), Next: state.Text("下一页", "Next"), Total: state.Text("共", "Total"),
		GoTo: state.Text("跳至页", "Go to page"), PerPage: state.Text("每页条数", "Rows per page"),
	}
	state.drawPage(canvas, theme, size, 760, state.Text("Pagination · 分页", "Pagination"), func() {
		if state.exampleID == "overview" {
			state.paintPaginationControls()
		}
		mode := state.exampleID
		if mode == "overview" {
			mode = paginationModeAt(state.values[1])
		}
		spec := pagination.Spec{Total: 235, ShowTotal: true, Labels: labels}
		if mode == "sizes" {
			spec.SizeOptions = pagerSizes
		} else {
			spec.Jumper, spec.JumperID = true, pagerField
		}
		pagination.View(state.Text("页码", "Pages"), pager, spec)
	})
}

func (state *State) paintPagination(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	overview := state.exampleID == "overview"
	mode := state.exampleID
	if overview {
		mode = paginationModeAt(state.values[1])
	}
	if mode == "pager" || mode == "sizes" {
		state.paintPager(canvas, theme, size)
		return
	}
	page := state.values[0]
	compact := size.Width-48 < 430
	state.drawPage(canvas, theme, size, 620, "Results", func() {
		if overview {
			state.paintPaginationControls()
		}
		ui.Text(paginationPageStatus(page)).FontSize(theme.Metrics.FontSizeS).Muted()
		var items [7]ui.PaginationItem
		count := 0
		items[count] = ui.PaginationItem{ID: paginationPrevious, Label: "Previous", Kind: ui.PaginationPrevious, Disabled: page == 1}
		count++
		if compact {
			items[count] = ui.PaginationItem{ID: paginationCurrent, Label: paginationPageLabel(page), Kind: ui.PaginationPage, Current: true}
			count++
		} else {
			for visiblePage := int32(1); visiblePage <= 3; visiblePage++ {
				items[count] = ui.PaginationItem{
					ID: paginationPage.At(int(visiblePage - 1)), Label: paginationPageLabel(visiblePage),
					Kind: ui.PaginationPage, Current: page == visiblePage,
				}
				count++
			}
			items[count] = ui.PaginationItem{Kind: ui.PaginationEllipsis}
			count++
			items[count] = ui.PaginationItem{ID: paginationPage.At(4), Label: "8", Kind: ui.PaginationPage, Current: page == 8}
			count++
		}
		items[count] = ui.PaginationItem{ID: paginationNext, Label: "Next", Kind: ui.PaginationNext, Disabled: page == 8}
		count++
		bar := ui.Pagination(items[:count])
		caption(state.Text("窄视口自动减少页码；当前页保持非交互。", "Narrow viewports show fewer pages; the current page stays non-interactive."))
		if id, ok := bar.Chosen(); ok {
			switch id {
			case paginationPrevious:
				if page > 1 {
					state.values[0]--
				}
			case paginationNext:
				if page < 8 {
					state.values[0]++
				}
			default:
				if index, ok := id.In(paginationPage); ok {
					state.values[0] = int32(index) + 1
					if index == 4 {
						state.values[0] = 8
					}
				}
			}
		}
	})
}

func paginationPageLabel(page int32) string {
	switch page {
	case 1:
		return "1"
	case 2:
		return "2"
	case 3:
		return "3"
	case 4:
		return "4"
	case 5:
		return "5"
	case 6:
		return "6"
	case 7:
		return "7"
	default:
		return "8"
	}
}

func paginationPageStatus(page int32) string {
	switch page {
	case 1:
		return "Page 1 of 8"
	case 2:
		return "Page 2 of 8"
	case 3:
		return "Page 3 of 8"
	case 4:
		return "Page 4 of 8"
	case 5:
		return "Page 5 of 8"
	case 6:
		return "Page 6 of 8"
	case 7:
		return "Page 7 of 8"
	default:
		return "Page 8 of 8"
	}
}
