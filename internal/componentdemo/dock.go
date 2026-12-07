package componentdemo

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

var dockComponent = Component{
	ID: "dock", Title: "Dock", Category: "Layout", Summary: "在内容区域周围布置侧边与底部面板。",
	paint: (*State).paintDock,
	Examples: []Example{{
		ID: "default", Title: "工作区", Description: "侧边栏、属性面板和底部输出区围绕主内容排列。",
		Snippet: `panels := [...]components.DockPanel{
    {Edge: components.DockLeft, Extent: 72, Min: 56},
    {Edge: components.DockRight, Extent: 72, Min: 56, Rank: 1},
    {Edge: components.DockBottom, Extent: 56, Span: 80},
}
var placed [len(panels)]components.DockPlacement
content := components.Dock(bounds, gfx.Size{Width: 96, Height: 72}, theme.Metrics.GapItem, panels[:], placed[:])
for _, panel := range placed {
    if panel.Docked {
        canvas.RoundedBorder(panel.Panel, 6, 1, theme.Border, theme.Card)
    }
}
canvas.RoundedBorder(content, 6, 1, theme.Border, theme.CardElevated)`,
		PageSnippet: `ui.Column(c).Height(200).Gap(8).Children(func() {
    ui.Row(c).Grow(1).Gap(8).Children(func() {
        ui.Column(c).Width(64).Background(c.Theme().Muted).Children(func() {
            ui.Text(c, "Navigator")
        })
        ui.Column(c).Grow(1).Basis(0).Gap(8).Children(func() {
            ui.Row(c).Grow(1).Gap(8).Children(func() {
                ui.Column(c).Grow(1).Basis(0).Background(c.Theme().CardElevated).Children(func() {
                    ui.Text(c, "Content")
                })
                ui.Column(c).Width(64).Background(c.Theme().Muted).Children(func() {
                    ui.Text(c, "Properties")
                })
            })
            ui.Row(c).Height(52).Background(c.Theme().Muted).Children(func() {
                ui.Text(c, "Output")
            })
        })
    })
})`,
		PageSnippetZh: `ui.Column(c).Height(200).Gap(8).Children(func() {
    ui.Row(c).Grow(1).Gap(8).Children(func() {
        ui.Column(c).Width(64).Background(c.Theme().Muted).Children(func() {
            ui.Text(c, "导航")
        })
        ui.Column(c).Grow(1).Basis(0).Gap(8).Children(func() {
            ui.Row(c).Grow(1).Gap(8).Children(func() {
                ui.Column(c).Grow(1).Basis(0).Background(c.Theme().CardElevated).Children(func() {
                    ui.Text(c, "内容")
                })
                ui.Column(c).Width(64).Background(c.Theme().Muted).Children(func() {
                    ui.Text(c, "属性")
                })
            })
            ui.Row(c).Height(52).Background(c.Theme().Muted).Children(func() {
                ui.Text(c, "输出")
            })
        })
    })
})`,
	}},
}

func (state *State) paintDock(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	bounds := gfx.Rect{X: 16, Y: 16, Width: size.Width - 32, Height: size.Height - 32}
	panels := [...]components.DockPanel{
		{Edge: components.DockLeft, Extent: 64, Min: 48},
		{Edge: components.DockRight, Extent: 64, Min: 48, Rank: 1},
		{Edge: components.DockBottom, Extent: 52, Span: 80},
	}
	var placed [len(panels)]components.DockPlacement
	content := components.Dock(bounds, gfx.Size{Width: 88, Height: 72}, theme.Metrics.GapItem, panels[:], placed[:])
	labels := [...]string{
		state.Text("导航", "Navigator"),
		state.Text("属性", "Properties"),
		state.Text("输出", "Output"),
	}
	for index, placement := range placed {
		if !placement.Docked {
			continue
		}
		canvas.RoundedBorder(placement.Panel, 6, 1, theme.Border, theme.Card)
		canvas.LabelCenter(labels[index], placement.Panel, gfx.TextStyle{
			Size: theme.Metrics.FontSizeS, Weight: gfx.WeightMedium, Color: theme.Foreground,
		})
	}
	canvas.RoundedBorder(content, 6, 1, theme.Border, theme.CardElevated)
	canvas.LabelCenter(state.Text("内容", "Content"), content, gfx.TextStyle{
		Size: theme.Metrics.FontSizeM, Weight: gfx.WeightMedium, Color: theme.Foreground,
	})
}
