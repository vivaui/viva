package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var resizableComponent = Component{
	ID: "resizable", Title: "Resizable", Category: "Layout", Summary: "返回精确面板几何的横向与纵向分隔器。",
	paint: (*State).paintResizable,
	Examples: []Example{
		{ID: "horizontal", Title: "横向分栏", Description: "捕获主指针拖动分隔器，激活仍可循环调用方持有的分栏比例。", Snippet: `bounds := stage.Rect()
handle := tree.ID(page, "split")
resizable := components.BeginResizable(canvas, theme, handle, bounds, fraction).
    Limits(0.2, 0.8).HandleSize(12).WithHandle().ValueText(valueText)
layout := resizable.Paint("Resize editor panels")
canvas.Rounded(layout.First.Inset(gfx.All(8)), 6, theme.Muted)
canvas.Rounded(layout.Second.Inset(gfx.All(8)), 6, theme.CardElevated)`, PageSnippet: `split := ui.SplitterState{Pos: 260}
ui.Row().Height(200).Children(func() {
    ui.Column().Width(split.Pos).Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("Navigator")
    })
    ui.Splitter(&split).Mins(120, 200).Label("Resize editor panels")
    ui.Column().Grow(1).Basis(0).Background(ui.PageTheme().CardElevated).Children(func() {
        ui.Text("Preview")
    })
})`, PageSnippetZh: `split := ui.SplitterState{Pos: 260}
ui.Row().Height(200).Children(func() {
    ui.Column().Width(split.Pos).Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("Navigator")
    })
    ui.Splitter(&split).Mins(120, 200).Label("Resize editor panels")
    ui.Column().Grow(1).Basis(0).Background(ui.PageTheme().CardElevated).Children(func() {
        ui.Text("Preview")
    })
})`},
		{ID: "vertical", Title: "纵向分栏", Description: "同一生产组件切换为上下堆叠布局。", Snippet: `bounds := stage.Rect()
handle := tree.ID(page, "split")
layout := components.BeginResizable(canvas, theme, handle, bounds, fraction).
    Vertical().Limits(0.2, 0.8).HandleSize(12).WithHandle().
    Paint("Resize editor rows")
canvas.Rounded(layout.First.Inset(gfx.All(8)), 6, theme.Muted)
canvas.Rounded(layout.Second.Inset(gfx.All(8)), 6, theme.CardElevated)`, PageSnippet: `split := ui.SplitterState{Pos: 100}
ui.Column().Height(200).Children(func() {
    ui.Row().Height(split.Pos).Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("Navigator")
    })
    ui.Splitter(&split).Mins(40, 40).Label("Resize editor rows")
    ui.Row().Grow(1).Basis(0).Background(ui.PageTheme().CardElevated).Children(func() {
        ui.Text("Preview")
    })
})`, PageSnippetZh: `split := ui.SplitterState{Pos: 100}
ui.Column().Height(200).Children(func() {
    ui.Row().Height(split.Pos).Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("Navigator")
    })
    ui.Splitter(&split).Mins(40, 40).Label("Resize editor rows")
    ui.Row().Grow(1).Basis(0).Background(ui.PageTheme().CardElevated).Children(func() {
        ui.Text("Preview")
    })
})`},
		{ID: "disabled", Title: "禁用分隔器", Description: "保留布局与抓手，但不允许交互。", Snippet: `bounds := stage.Rect()
handle := tree.ID(page, "split")
layout := components.BeginResizable(canvas, theme, handle, bounds, fraction).
    Limits(0.2, 0.8).HandleSize(12).WithHandle().Disabled().
    Paint("Resize editor panels")
canvas.Rounded(layout.First.Inset(gfx.All(8)), 6, theme.Muted)
canvas.Rounded(layout.Second.Inset(gfx.All(8)), 6, theme.CardElevated)`, PageSnippet: `split := ui.SplitterState{Pos: 260}
ui.Row().Height(200).Children(func() {
    ui.Column().Width(split.Pos).Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("Navigator")
    })
    ui.Splitter(&split).Mins(120, 200).Label("Resize editor panels").Disabled(true)
    ui.Column().Grow(1).Basis(0).Background(ui.PageTheme().CardElevated).Children(func() {
        ui.Text("Preview")
    })
})`, PageSnippetZh: `split := ui.SplitterState{Pos: 260}
ui.Row().Height(200).Children(func() {
    ui.Column().Width(split.Pos).Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("Navigator")
    })
    ui.Splitter(&split).Mins(120, 200).Label("Resize editor panels").Disabled(true)
    ui.Column().Grow(1).Basis(0).Background(ui.PageTheme().CardElevated).Children(func() {
        ui.Text("Preview")
    })
})`},
		{ID: "overview", Title: "总览", Description: "横向、纵向与禁用分隔器切换查看。", Height: 300},
	},
}

var (
	resizableUI     = tree.Feature("resizable")
	resizableHandle = tree.ID(resizableUI, "handle")
)

type resizableDemo struct {
	state ui.SplitterState
}

func resizableDemoFor(state *State) *resizableDemo {
	if demo := state.models().resizable; demo != nil {
		return demo
	}
	demo := &resizableDemo{}
	if state.exampleID == "vertical" {
		demo.state.Pos = 100
	} else {
		demo.state.Pos = 260
	}
	state.models().resizable = demo
	return demo
}

var resizableMode = tree.Sub(tree.Feature("resizable"), tree.Name("mode"))

var resizableModes = [3]string{"horizontal", "vertical", "disabled"}

func resizableModeAt(value int32) string {
	index := int(value)
	if index < 0 || index >= len(resizableModes) {
		return resizableModes[0]
	}
	return resizableModes[index]
}

func (state *State) paintResizableControls() {
	labels := [3][2]string{{"横向", "Horizontal"}, {"纵向", "Vertical"}, {"禁用", "Disabled"}}
	ui.Flow().Gap(6).Children(func() {
		for index, mode := range resizableModes {
			label := state.Text(labels[index][0], labels[index][1])
			button := ui.Button(label).Small().Hit(resizableMode.At(index), label)
			if resizableModeAt(state.values[1]) == mode {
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

func (state *State) paintResizable(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintResizableMode(canvas, theme, size, resizableModeAt(state.values[1]), true)
		return
	}
	state.paintResizableMode(canvas, theme, size, state.exampleID, false)
}

func (state *State) paintResizableMode(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, mode string, withControls bool) {
	demo := resizableDemoFor(state)
	if mode == "vertical" && demo.state.Pos == 0 {
		demo.state.Pos = 100
	}
	vertical := mode == "vertical"
	disabled := mode == "disabled"
	label := state.Text("调整编辑器面板", "Resize editor panels")
	state.drawPage(canvas, theme, size, 600, "Editor layout", func() {
		if withControls {
			state.paintResizableControls()
			mode = resizableModeAt(state.values[1])
			vertical, disabled = mode == "vertical", mode == "disabled"
		}
		splitter := func(minsFirst, minsSecond float32) ui.Box {
			box := ui.Splitter(&demo.state).Mins(minsFirst, minsSecond).Hit(resizableHandle, label)
			if disabled {
				box = box.Disabled(true)
			}
			return box
		}
		if vertical {
			ui.Column().Height(200).Children(func() {
				ui.Row().Height(demo.state.Pos).Background(theme.Muted).Children(func() {
					ui.Text("Navigator")
				})
				splitter(40, 40)
				ui.Row().Grow(1).Basis(0).Background(theme.CardElevated).Children(func() {
					ui.Text("Preview")
				})
			})
			return
		}
		ui.Row().Height(200).Children(func() {
			ui.Column().Width(demo.state.Pos).Background(theme.Muted).Children(func() {
				ui.Text("Navigator")
			})
			splitter(120, 200)
			ui.Column().Grow(1).Basis(0).Background(theme.CardElevated).Children(func() {
				ui.Text("Preview")
			})
		})
	})
}
