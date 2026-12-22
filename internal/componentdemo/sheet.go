package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var sheetComponent = Component{
	ID: "sheet", Title: "Sheet", Category: "Overlays", Summary: "从桌面边缘进入、带焦点陷阱与关闭语义的模态面板。",
	paint: (*State).paintSheet,
	Examples: []Example{
		{ID: "right", Title: "右侧面板", Description: "从右侧打开生产 Sheet 并使用标准关闭按钮。", Snippet: `sheet := components.BeginSheet(canvas, theme, viewport, components.SheetOptions{
    Layer: 5, Scope: scope, DismissID: dismissID, CloseID: closeID,
    Side: components.SheetRight, ContentExtent: min(size.Width*0.78, 360),
})
layout := sheet.Begin("Project settings", "Changes remain caller-owned until Save.")
canvas.Label("Rendering backend", layout.Body, labelStyle)
sheet.Actions(layout, components.ButtonAction{ID: saveID, Label: "Save"})
sheet.End()
if canvas.Clicked(saveID) || canvas.Clicked(closeID) || canvas.Clicked(dismissID) { open = false }`, PageSnippet: `m.backend = "Native GPU"
open := false
if !open {
    if ui.Button("Open settings").Clicked() {
        open = true
    }
}
ui.Drawer(&open, "Project settings", ui.DrawerSpec{
    Side: ui.DrawerRight, Size: 360,
    Description: "Changes remain caller-owned until Save.",
}, func() {
    ui.TextField(&m.backend, "Rendering backend", "")
}, func() {
    if ui.Button("Save changes").Clicked() {
        open = false
    }
})`, PageSnippetZh: `m.backend = "原生 GPU"
open := false
if !open {
    if ui.Button("打开设置").Clicked() {
        open = true
    }
}
ui.Drawer(&open, "项目设置", ui.DrawerSpec{
    Side: ui.DrawerRight, Size: 360,
    Description: "保存前更改由调用方持有。",
}, func() {
    ui.TextField(&m.backend, "渲染后端", "")
}, func() {
    if ui.Button("保存更改").Clicked() {
        open = false
    }
})`},
		{ID: "bottom", Title: "底部面板", Description: "复用同一 API 展示底部边缘布局。", Snippet: `sheet := components.BeginSheet(canvas, theme, viewport, components.SheetOptions{
    Layer: 5, Scope: scope, DismissID: dismissID, CloseID: closeID,
    Side: components.SheetBottom, ContentExtent: min(size.Height*0.62, 230),
})
layout := sheet.Begin("Project settings", "Same API, bottom edge.")
canvas.Label("Native GPU", layout.Body, labelStyle)
sheet.Actions(layout, components.ButtonAction{ID: saveID, Label: "Save changes"})
sheet.End()
if canvas.Clicked(saveID) || canvas.Clicked(closeID) || canvas.Clicked(dismissID) { open = false }`, PageSnippet: `m.backend = "Native GPU"
open := false
if !open {
    if ui.Button("Open settings").Clicked() {
        open = true
    }
}
ui.Drawer(&open, "Project settings", ui.DrawerSpec{
    Side: ui.DrawerBottom, Size: 230,
    Description: "Same API, bottom edge.",
}, func() {
    ui.TextField(&m.backend, "Rendering backend", "")
}, func() {
    if ui.Button("Save changes").Clicked() {
        open = false
    }
})`, PageSnippetZh: `m.backend = "原生 GPU"
open := false
if !open {
    if ui.Button("打开设置").Clicked() {
        open = true
    }
}
ui.Drawer(&open, "项目设置", ui.DrawerSpec{
    Side: ui.DrawerBottom, Size: 230,
    Description: "同一 API，底部边缘。",
}, func() {
    ui.TextField(&m.backend, "渲染后端", "")
}, func() {
    if ui.Button("保存更改").Clicked() {
        open = false
    }
})`},
		{ID: "overview", Title: "总览", Description: "右侧与底部面板切换查看。", Height: 320},
	},
}

var (
	sheetUI      = tree.Feature("sheet")
	sheetTrigger = tree.ID(sheetUI, "trigger")
	sheetSave    = tree.ID(sheetUI, "save")
)

var sheetMode = tree.Sub(tree.Feature("sheet"), tree.Name("mode"))

var sheetModes = [2]string{"right", "bottom"}

func sheetModeAt(value int32) string {
	index := int(value)
	if index < 0 || index >= len(sheetModes) {
		return sheetModes[0]
	}
	return sheetModes[index]
}

func (state *State) paintSheetControls() {
	labels := [2][2]string{{"右侧", "Right"}, {"底部", "Bottom"}}
	ui.Flow().Gap(6).Children(func() {
		for index, mode := range sheetModes {
			label := state.Text(labels[index][0], labels[index][1])
			button := ui.Button(label).Small().Hit(sheetMode.At(index), label)
			if sheetModeAt(state.values[1]) == mode {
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

func (state *State) paintSheet(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintSheetMode(canvas, theme, size, sheetModeAt(state.values[1]), true)
		return
	}
	state.paintSheetMode(canvas, theme, size, state.exampleID, false)
}

func (state *State) paintSheetMode(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, mode string, withControls bool) {
	state.drawPage(canvas, theme, size, 560, "Project settings", func() {
		if withControls {
			state.paintSheetControls()
			mode = sheetModeAt(state.values[1])
		}
		ui.Text(state.Text("留在当前视图编辑。", "Edit without leaving this view.")).FontSize(theme.Metrics.FontSizeS).Muted()
		open := ui.State[bool]("open")
		seeded := ui.State[bool]("seeded")
		backend := ui.State[string]("backend")
		if !*seeded {
			*open = state.flags&1 != 0
			*backend = state.Text("原生 GPU", "Native GPU")
			*seeded = true
		}
		if !*open {
			label := state.Text("打开设置", "Open settings")
			if ui.Button(label).Self(ui.Start).Hit(sheetTrigger, label).Clicked() {
				*open = true
			}
		}
		spec := ui.DrawerSpec{
			Side: ui.DrawerRight, Size: 360,
			Description: state.Text("保存前更改由调用方持有。", "Changes remain caller-owned until Save."),
		}
		title := state.Text("项目设置", "Project settings")
		if mode == "bottom" {
			spec.Side, spec.Size = ui.DrawerBottom, 230
			spec.Description = state.Text("同一 API，底部边缘。", "Same API, bottom edge.")
		}
		keep := state.kept()
		if keep.sheetBody == nil {
			keep.sheetBody = func() {
				ui.TextField(backend, state.Text("渲染后端", "Rendering backend"), "")
			}
			keep.sheetFooter = func() {
				save := state.Text("保存更改", "Save changes")
				if ui.Button(save).Hit(sheetSave, save).Clicked() {
					*open = false
				}
			}
		}
		ui.Drawer(open, title, spec, keep.sheetBody, keep.sheetFooter)
		if *open {
			state.flags |= 1
		} else {
			state.flags &^= 1
		}
	})
}
