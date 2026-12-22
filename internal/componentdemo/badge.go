package componentdemo

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var badgeComponent = Component{
	ID: "badge", Title: "Badge", Category: "Data Display", Summary: "随文本自然伸展的状态标签。",
	paint: (*State).paintBadge,
	Examples: []Example{
		{ID: "default", Title: "自然宽度", Description: "短标签按内容测量宽度，而不是平分容器。", Snippet: `labels := []string{"New", "99+", "Published"}
variants := []components.BadgeVariant{
    components.BadgeDefault, components.BadgeSecondary, components.BadgeOutline,
}
cell := float32(0)
for _, label := range labels {
    width, _ := components.BadgeExtent(canvas, theme, label)
    cell = max(cell, width)
}
var slots [6]ui.Box
ui.Grid(cell).Gap(12).Children(func() {
    for index, label := range labels {
        width, height := components.BadgeExtent(canvas, theme, label)
        slots[index] = ui.Slot().Size(width, height).Self(ui.Start)
    }
})
for index, label := range labels {
    bounds := slots[index].Rect()
    components.PaintBadge(canvas, theme, gfx.Rect{X: bounds.X, Y: bounds.Y}, label, variants[index])
}`, PageSnippet: `ui.Flow().Gap(12).Children(func() {
    ui.Badge("New")
    ui.Badge("99+").Secondary()
    ui.Badge("Published").Outline()
})
ui.Text("Display only; no click target is declared.").Muted()`, PageSnippetZh: `ui.Flow().Gap(12).Children(func() {
    ui.Badge("New")
    ui.Badge("99+").Secondary()
    ui.Badge("已发布").Outline()
})
ui.Text("仅展示状态，不声明点击区域。").Muted()`},
		{ID: "variants", Title: "六种变体", Description: "默认、次要、危险、描边、幽灵与链接外观；均为展示标签。", Snippet: `labels := []string{"Default", "Secondary", "Destructive", "Outline", "Ghost", "Link"}
variants := []components.BadgeVariant{
    components.BadgeDefault, components.BadgeSecondary, components.BadgeDestructive,
    components.BadgeOutline, components.BadgeGhost, components.BadgeLink,
}
cell := float32(0)
for _, label := range labels {
    width, _ := components.BadgeExtent(canvas, theme, label)
    cell = max(cell, width)
}
var slots [6]ui.Box
ui.Grid(cell).Gap(12).Children(func() {
    for index, label := range labels {
        width, height := components.BadgeExtent(canvas, theme, label)
        slots[index] = ui.Slot().Size(width, height).Self(ui.Start)
    }
})
for index, label := range labels {
    bounds := slots[index].Rect()
    components.PaintBadge(canvas, theme, gfx.Rect{X: bounds.X, Y: bounds.Y}, label, variants[index])
}`, PageSnippet: `ui.Flow().Gap(12).Children(func() {
    ui.Badge("Default")
    ui.Badge("Secondary").Secondary()
    ui.Badge("Destructive").Danger()
    ui.Badge("Outline").Outline()
    ui.Badge("Ghost").Ghost()
    ui.Badge("Link").Link()
})`, PageSnippetZh: `ui.Flow().Gap(12).Children(func() {
    ui.Badge("Default")
    ui.Badge("Secondary").Secondary()
    ui.Badge("Destructive").Danger()
    ui.Badge("Outline").Outline()
    ui.Badge("Ghost").Ghost()
    ui.Badge("Link").Link()
})`},
		{ID: "long-text", Title: "长中文", Description: "完整展示长中文及中英混排标签，空间不足时另起一行。", Snippet: `labels := []string{"In review", "This is a long status label", "Viva native component · Published"}
variants := []components.BadgeVariant{
    components.BadgeSecondary, components.BadgeOutline, components.BadgeDefault,
}
cell := float32(0)
for _, label := range labels {
    width, _ := components.BadgeExtent(canvas, theme, label)
    cell = max(cell, width)
}
var slots [6]ui.Box
ui.Grid(cell).Gap(12).Children(func() {
    for index, label := range labels {
        width, height := components.BadgeExtent(canvas, theme, label)
        slots[index] = ui.Slot().Size(width, height).Self(ui.Start)
    }
})
for index, label := range labels {
    bounds := slots[index].Rect()
    components.PaintBadge(canvas, theme, gfx.Rect{X: bounds.X, Y: bounds.Y}, label, variants[index])
}`, PageSnippet: `ui.Flow().Gap(12).Children(func() {
    ui.Badge("In review").Secondary()
    ui.Badge("This is a long status label").Outline()
    ui.Badge("Viva native component · Published")
})`, PageSnippetZh: `ui.Flow().Gap(12).Children(func() {
    ui.Badge("审核中").Secondary()
    ui.Badge("这是一条长中文状态标签").Outline()
    ui.Badge("Viva 原生组件 · 已发布")
})`},
		{ID: "overview", Title: "总览", Description: "自然宽度、全部变体与长标签在一个窗口里。", Height: 224},
	},
}

func (state *State) paintBadge(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintBadgeOverview(canvas, theme, size)
		return
	}
	labels := []string{"New", "99+", state.Text("已发布", "Published")}
	variants := []components.BadgeVariant{components.BadgeDefault, components.BadgeSecondary, components.BadgeOutline}
	switch state.exampleID {
	case "variants":
		labels = []string{"Default", "Secondary", "Destructive", "Outline", "Ghost", "Link"}
		variants = []components.BadgeVariant{
			components.BadgeDefault, components.BadgeSecondary, components.BadgeDestructive,
			components.BadgeOutline, components.BadgeGhost, components.BadgeLink,
		}
	case "long-text":
		labels = []string{
			state.Text("审核中", "In review"),
			state.Text("这是一条长中文状态标签", "This is a long status label"),
			state.Text("Viva 原生组件 · 已发布", "Viva native component · Published"),
		}
		variants = []components.BadgeVariant{components.BadgeSecondary, components.BadgeOutline, components.BadgeDefault}
	}
	state.drawPage(canvas, theme, size, 560, state.Text("Badge · 内容决定宽度", "Badge · Width follows content"), func() {
		ui.Flow().Gap(12).Children(func() {
			for index, label := range labels {
				badge := ui.Badge(label)
				switch variants[index] {
				case components.BadgeSecondary:
					badge.Secondary()
				case components.BadgeDestructive:
					badge.Danger()
				case components.BadgeOutline:
					badge.Outline()
				case components.BadgeGhost:
					badge.Ghost()
				case components.BadgeLink:
					badge.Link()
				}
			}
		})
		if state.exampleID == "default" {
			ui.Text(state.Text("仅展示状态，不声明点击区域。", "Display only; no click target is declared.")).
				FontSize(theme.Metrics.FontSizeS).Muted()
		}
	})
}

// paintBadgeOverview draws the badge's three treatments in one window: the
// content-sized row, every variant, and the long mixed-language labels.
func (state *State) paintBadgeOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}
	state.drawPage(canvas, theme, size, 560, state.Text("Badge · 内容决定宽度", "Badge · Width follows content"), func() {
		section(state.Text("自然宽度", "Content width"))
		ui.Flow().Gap(12).Children(func() {
			ui.Badge("New")
			ui.Badge("99+").Secondary()
			ui.Badge(state.Text("已发布", "Published")).Outline()
		})

		section(state.Text("变体", "Variants"))
		ui.Flow().Gap(12).Children(func() {
			ui.Badge("Default")
			ui.Badge("Secondary").Secondary()
			ui.Badge("Danger").Danger()
			ui.Badge("Outline").Outline()
			ui.Badge("Ghost").Ghost()
			ui.Badge("Link").Link()
		})

		section(state.Text("长标签", "Long labels"))
		ui.Flow().Gap(12).Children(func() {
			ui.Badge(state.Text("审核中", "In review")).Secondary()
			ui.Badge(state.Text("这是一条长中文状态标签", "This is a long status label")).Outline()
			ui.Badge(state.Text("Viva 原生组件 · 已发布", "Viva native component · Published"))
		})
		ui.Text(state.Text("仅展示状态，不声明点击区域。", "Display only; no click target is declared.")).
			FontSize(theme.Metrics.FontSizeS).Muted()
	})
}
