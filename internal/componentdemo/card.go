package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/card"
)

var cardComponent = Component{
	ID: "card", Title: "Card", Category: "Layout", Summary: "调用方布局内容、生产组件提供统一表面与间距。",
	PageSource: "ui/card/card.go", paint: (*State).paintCard,
	Examples: []Example{
		{ID: "default", Title: "项目摘要", Description: "默认卡片承载标题、指标和页脚。", Snippet: `size := components.CardSizeMedium
ring := theme.Foreground
ring.Alpha *= 0.10
ui.Column().FillWidth().Pad(components.CardSpacing(theme, size)).Gap(8).
    Background(theme.Card).Border(1, ring).
    Radius(theme.Metrics.RadiusSurface + 4).Shadow(gfx.ShadowXS).Children(func() {
        ui.Text("Native preview").FontSize(theme.Metrics.FontSizeM + 2).
            Weight(gfx.WeightSemibold)
        ui.Text("0").FontSize(28).Bold()
        ui.Divider()
        ui.Text("Measured locally").FontSize(theme.Metrics.FontSizeS).Muted()
    })`, PageSnippet: `card.View(card.Spec{
    Title:       "Native preview",
    Description: "Keeps scene nodes and repaints only when content changes.",
    FooterBorder: true,
    Footer:      func() { ui.Text("Measured locally").Muted() },
}, func() {
    ui.Text("0").FontSize(28).Bold()
    ui.Text("idle GPU submissions").Muted()
}).FillWidth()`, PageSnippetZh: `card.View(card.Spec{
    Title:       "Native preview",
    Description: "Keeps scene nodes and repaints only when content changes.",
    FooterBorder: true,
    Footer:      func() { ui.Text("Measured locally").Muted() },
}, func() {
    ui.Text("0").FontSize(28).Bold()
    ui.Text("idle GPU submissions").Muted()
}).FillWidth()`},
		{ID: "compact", Title: "紧凑卡片", Description: "Size: Small 缩减内边距与间距。", Snippet: `size := components.CardSizeSmall
ring := theme.Foreground
ring.Alpha *= 0.10
ui.Column().FillWidth().Pad(components.CardSpacing(theme, size)).Gap(8).
    Background(theme.Card).Border(1, ring).
    Radius(theme.Metrics.RadiusSurface + 4).Shadow(gfx.ShadowXS).Children(func() {
        ui.Text("Native preview").FontSize(theme.Metrics.FontSizeM).
            Weight(gfx.WeightSemibold)
        ui.Text("Measured locally").FontSize(theme.Metrics.FontSizeS).Muted()
    })`, PageSnippet: `card.View(card.Spec{
    Title:       "Native preview",
    Description: "Keeps scene nodes and repaints only when content changes.",
    Size:        card.Small,
    FooterBorder: true,
    Footer:      func() { ui.Text("Measured locally").Muted() },
}, func() {
    ui.Text("0").FontSize(28).Bold()
    ui.Text("idle GPU submissions").Muted()
}).FillWidth()`, PageSnippetZh: `card.View(card.Spec{
    Title:       "Native preview",
    Description: "Keeps scene nodes and repaints only when content changes.",
    Size:        card.Small,
    FooterBorder: true,
    Footer:      func() { ui.Text("Measured locally").Muted() },
}, func() {
    ui.Text("0").FontSize(28).Bold()
    ui.Text("idle GPU submissions").Muted()
}).FillWidth()`},
		{ID: "overview", Title: "总览", Description: "默认卡片与紧凑卡片在一个窗口里。", Height: 478},
	},
}

// cardDemo keeps the closures the card calls, made once: a closure made in each
// paint allocates in each paint.
type cardDemo struct {
	theme  *gfx.Theme
	footer func()
	body   func()
}

func cardDemoFor(state *State) *cardDemo {
	if demo := state.models().card; demo != nil {
		return demo
	}
	demo := &cardDemo{}
	demo.footer = func() { ui.Text("Measured locally").FontSize(demo.theme.Metrics.FontSizeS).Muted() }
	demo.body = func() {
		ui.Text("0").FontSize(28).Bold()
		ui.Text("idle GPU submissions").FontSize(demo.theme.Metrics.FontSizeS).Muted()
	}
	state.models().card = demo
	return demo
}

func (state *State) paintCard(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := cardDemoFor(state)
	if state.exampleID == "overview" {
		state.paintCardOverview(canvas, theme, size, demo)
		return
	}
	spec := card.Spec{
		Title:        "Native preview",
		Description:  state.Text("保留场景节点，只在内容变化时重绘。", "Keeps scene nodes and repaints only when content changes."),
		FooterBorder: true, Footer: demo.footer,
	}
	if state.exampleID == "compact" {
		spec.Size = card.Small
	}
	state.drawPage(canvas, theme, size, 520, state.Text("Card · 项目摘要", "Card · Project summary"), func() {
		demo.theme = ui.PageTheme()
		card.View(spec, demo.body).FillWidth()
	})
}

// paintCardOverview draws the medium and the compact card in one window; the
// titles differ so the two cards keep separate hit scopes.
func (state *State) paintCardOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, demo *cardDemo) {
	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}
	state.drawPage(canvas, theme, size, 520, state.Text("Card · 项目摘要", "Card · Project summary"), func() {
		demo.theme = ui.PageTheme()
		section(state.Text("默认", "Medium"))
		card.View(card.Spec{
			Title:        state.Text("原生预览", "Native preview"),
			Description:  state.Text("保留场景节点，只在内容变化时重绘。", "Keeps scene nodes and repaints only when content changes."),
			FooterBorder: true, Footer: demo.footer,
		}, demo.body).FillWidth()
		section(state.Text("紧凑", "Compact"))
		card.View(card.Spec{
			Title:        state.Text("紧凑预览", "Compact preview"),
			Description:  state.Text("小尺寸缩减内边距与间距。", "The small size tightens padding and spacing."),
			Size:         card.Small,
			FooterBorder: true, Footer: demo.footer,
		}, demo.body).FillWidth()
	})
}
