package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var scrollAreaComponent = Component{
	ID: "scroll-area", Title: "Scroll Area", Category: "Layout", Summary: "调用方提供偏移量的裁剪内容与原生滚动条几何。",
	paint: (*State).paintScrollArea,
	Examples: []Example{
		{ID: "vertical", Title: "纵向内容", Description: "目标区域滚动更新调用方偏移，点击滚动条仍可循环。", Snippet: `contentSize := gfx.Size{Width: viewport.Width, Height: 420}
area := components.BeginScrollArea(canvas, theme, viewport, contentSize).
    Offset(0, offset).
    VerticalScrollbar(tree.ID(page, "vertical"), "Scroll activity", "Scrolled")
geometry := area.BeginContent()
canvas.Label("Window created", geometry.Content,
    gfx.TextStyle{Size: theme.Metrics.FontSizeM, Color: theme.Foreground})
area.EndContent()`, PageSnippet: `ui.Scroll().Height(220).Scrollbars().Label("Scrollable activity").Children(func() {
    for _, label := range [...]string{
        "Window created", "Scene retained", "Layout cache hit", "Text shaped",
        "Input routed", "Frame submitted", "GPU idle", "Resources released",
    } {
        ui.Row().Height(50).PadX(12).Items(ui.Center).Children(func() {
            ui.Text(label)
        })
    }
})`, PageSnippetZh: `ui.Scroll().Height(220).Scrollbars().Label("Scrollable activity").Children(func() {
    for _, label := range [...]string{
        "Window created", "Scene retained", "Layout cache hit", "Text shaped",
        "Input routed", "Frame submitted", "GPU idle", "Resources released",
    } {
        ui.Row().Height(50).PadX(12).Items(ui.Center).Children(func() {
            ui.Text(label)
        })
    }
})`},
		{ID: "both-axes", Title: "双轴内容", Description: "typed 滚动同时更新水平、垂直偏移和角落几何。", Snippet: `contentSize := gfx.Size{Width: viewport.Width + 180, Height: 420}
area := components.BeginScrollArea(canvas, theme, viewport, contentSize).
    Offset(offsetX, offsetY).
    VerticalScrollbar(tree.ID(page, "vertical"), "Scroll activity", "Scrolled").
    HorizontalScrollbar(tree.ID(page, "horizontal"), "Scroll columns", "Scrolled")
geometry := area.BeginContent()
canvas.Label("Window created", geometry.Content,
    gfx.TextStyle{Size: theme.Metrics.FontSizeM, Color: theme.Foreground})
area.EndContent()`, PageSnippet: `ui.Scroll().Height(220).Sideways().Scrollbars().Label("Scrollable activity").Children(func() {
    for _, label := range [...]string{
        "Window created", "Scene retained", "Layout cache hit", "Text shaped",
        "Input routed", "Frame submitted", "GPU idle", "Resources released",
    } {
        ui.Row().Width(ui.PageBounds().Width + 180).Height(50).PadX(12).Items(ui.Center).Children(func() {
            ui.Text(label)
        })
    }
})`, PageSnippetZh: `ui.Scroll().Height(220).Sideways().Scrollbars().Label("Scrollable activity").Children(func() {
    for _, label := range [...]string{
        "Window created", "Scene retained", "Layout cache hit", "Text shaped",
        "Input routed", "Frame submitted", "GPU idle", "Resources released",
    } {
        ui.Row().Width(ui.PageBounds().Width + 180).Height(50).PadX(12).Items(ui.Center).Children(func() {
            ui.Text(label)
        })
    }
})`},
		{ID: "overview", Title: "总览", Description: "纵向与双轴滚动切换查看。", Height: 320},
	},
}

var (
	scrollAreaUI         = tree.Feature("scroll-area")
	scrollAreaVertical   = tree.ID(scrollAreaUI, "vertical")
	scrollAreaHorizontal = tree.ID(scrollAreaUI, "horizontal")
	scrollAreaViewport   = tree.ID(scrollAreaUI, "viewport")
)

// scrollAreaDemo remembers the page scroll area's state and its last bounds for
// the keyboard/wheel tests; the page owns the offsets themselves.
type scrollAreaDemo struct {
	scroller *ui.ScrollState
	bounds   gfx.Rect
}

func scrollAreaDemoFor(state *State) *scrollAreaDemo {
	if demo := state.models().scrollArea; demo != nil {
		return demo
	}
	demo := &scrollAreaDemo{}
	state.models().scrollArea = demo
	return demo
}

var scrollAreaMode = tree.Sub(tree.Feature("scroll-area"), tree.Name("mode"))

var scrollAreaModes = [2]string{"vertical", "both-axes"}

func scrollAreaModeAt(value int32) string {
	index := int(value)
	if index < 0 || index >= len(scrollAreaModes) {
		return scrollAreaModes[0]
	}
	return scrollAreaModes[index]
}

// paintScrollAreaControls draws the mode buttons of the overview.
func (state *State) paintScrollAreaControls() {
	labels := [2][2]string{{"纵向", "Vertical"}, {"双轴", "Both axes"}}
	ui.Flow().Gap(6).Children(func() {
		for index, mode := range scrollAreaModes {
			label := state.Text(labels[index][0], labels[index][1])
			button := ui.Button(label).Small().Hit(scrollAreaMode.At(index), label)
			if scrollAreaModeAt(state.values[1]) == mode {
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

func (state *State) paintScrollArea(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintScrollAreaMode(canvas, theme, size, scrollAreaModeAt(state.values[1]), true)
		return
	}
	state.paintScrollAreaMode(canvas, theme, size, state.exampleID, false)
}

// paintScrollAreaMode paints one scroll example, and the mode buttons when
// withControls is set.
func (state *State) paintScrollAreaMode(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, mode string, withControls bool) {
	both := mode == "both-axes"
	labels := [8]string{
		"Window created", "Scene retained", "Layout cache hit", "Text shaped",
		"Input routed", "Frame submitted", "GPU idle", "Resources released",
	}
	demo := scrollAreaDemoFor(state)
	var area ui.Box
	state.drawPage(canvas, theme, size, 560, "Recent activity", func() {
		if withControls {
			state.paintScrollAreaControls()
			mode = scrollAreaModeAt(state.values[1])
			both = mode == "both-axes"
		}
		scroll := ui.Scroll().Height(220).Scrollbars().Hit(scrollAreaViewport, "Scrollable activity").ScrollbarIDs(scrollAreaVertical, scrollAreaHorizontal)
		if both {
			scroll = scroll.Sideways()
		}
		area = scroll
		demo.scroller = scroll.ScrollState()
		scroll.Children(func() {
			for _, label := range labels {
				row := ui.Row().Height(50).PadX(12).Items(ui.Center)
				if both {
					row = row.Width(ui.PageBounds().Width + 180)
				}
				row.Children(func() {
					ui.Text(label)
				})
			}
		})
	})
	demo.bounds = area.Rect()
	if demo.scroller != nil {
		state.values[0] = int32(demo.scroller.Offset)
		state.values[1] = int32(demo.scroller.OffsetX)
	}
}
