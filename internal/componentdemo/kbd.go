package componentdemo

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var kbdComponent = Component{
	ID: "kbd", Title: "Kbd", Category: "Basic", Summary: "按内容测量的键帽与快捷键组合。",
	paint: (*State).paintKbd,
	Examples: []Example{
		{ID: "default", Title: "快捷键", Description: "使用生产 KbdGroup 组合平台快捷键。", Snippet: `group := components.BeginKbdGroup(canvas, theme, bounds)
group.Add("⌘")
group.Add("⇧")
group.Add("P")`, PageSnippet: `ui.Text("Open the command palette").Muted()
ui.Kbd("⌘", "⇧", "P")`, PageSnippetZh: `ui.Text("打开命令面板").Muted()
ui.Kbd("⌘", "⇧", "P")`},
		{ID: "keys", Title: "常用按键", Description: "单键和长标签均按内容自然伸展。", Snippet: `x := bounds.X
for _, key := range []string{"Esc", "Enter", "Space", "⌥ Option"} {
    rect := gfx.Rect{X: x, Y: bounds.Y, Height: bounds.Height}
    keycap := components.Kbd(canvas, theme, rect, key)
    x += keycap.Width + 10
}`, PageSnippet: `ui.Row().Gap(10).Children(func() {
    ui.Kbd("Esc")
    ui.Kbd("Enter")
    ui.Kbd("Space")
    ui.Kbd("⌥ Option")
})`, PageSnippetZh: `ui.Row().Gap(10).Children(func() {
    ui.Kbd("Esc")
    ui.Kbd("Enter")
    ui.Kbd("Space")
    ui.Kbd("⌥ Option")
})`},
		{ID: "overview", Title: "总览", Description: "快捷键组合与常用按键在一个窗口里。", Height: 168},
	},
}

func (state *State) paintKbd(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintKbdOverview(canvas, theme, size)
		return
	}
	var row ui.Box
	state.drawPage(canvas, theme, size, 560, state.Text("Kbd · 系统快捷键", "Kbd · System shortcuts"), func() {
		if state.exampleID == "default" {
			row = ui.Slot().FillWidth().Height(theme.Metrics.FontSizeS + 9)
			ui.Text(state.Text("打开命令面板", "Open the command palette")).FontSize(theme.Metrics.FontSizeS).Muted()
			return
		}
		row = ui.Slot().FillWidth().Height(theme.Metrics.FontSizeS + 9)
	})
	bounds := row.Rect()
	if state.exampleID == "default" {
		group := components.BeginKbdGroup(canvas, theme, gfx.Rect{X: bounds.X, Y: bounds.Y, Height: bounds.Height})
		group.Add("⌘")
		group.Add("⇧")
		group.Add("P")
		return
	}
	x := bounds.X
	for _, key := range [...]string{"Esc", "Enter", "Space", "⌥ Option"} {
		keycap := components.Kbd(canvas, theme, gfx.Rect{X: x, Y: bounds.Y, Height: bounds.Height}, key)
		x += keycap.Width + 10
	}
}

// paintKbdOverview draws the shortcut combination and the common keys in one
// window.
func (state *State) paintKbdOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}
	state.drawPage(canvas, theme, size, 560, state.Text("Kbd · 系统快捷键", "Kbd · System shortcuts"), func() {
		section(state.Text("快捷键", "Shortcut"))
		ui.Row().Gap(10).Items(ui.Center).Children(func() {
			ui.Text(state.Text("打开命令面板", "Open the command palette")).FontSize(theme.Metrics.FontSizeS).Muted()
			ui.Kbd("⌘", "⇧", "P")
		})

		section(state.Text("常用按键", "Common keys"))
		ui.Flow().Gap(10).Children(func() {
			ui.Kbd("Esc")
			ui.Kbd("Enter")
			ui.Kbd("Space")
			ui.Kbd("⌥ Option")
		})
	})
}
