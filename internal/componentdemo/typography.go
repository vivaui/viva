package componentdemo

import (
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var typographyComponent = Component{
	ID: "typography", Title: "Typography", Category: "Basic", Summary: "主题驱动的文档文字角色。",
	paint: (*State).paintTypography,
	Examples: []Example{
		{ID: "hierarchy", Title: "标题层级", Description: "H1 至 H4 的尺寸与字重层级。", Snippet: `h1 := ui.Slot().Height(40)
h2 := ui.Slot().Height(36)
h3 := ui.Slot().Height(32)
h4 := ui.Slot().Height(30)
components.Typography(canvas, theme, h1.Rect(), components.TypographyH1, "Heading 1")
components.Typography(canvas, theme, h2.Rect(), components.TypographyH2, "Heading 2")
components.Typography(canvas, theme, h3.Rect(), components.TypographyH3, "Heading 3")
components.Typography(canvas, theme, h4.Rect(), components.TypographyH4, "Heading 4")`, PageSnippet: `ui.Column().Gap(6).Children(func() {
    ui.Text("Heading 1").FontSize(ui.PageTheme().Metrics.FontSizeL * 1.5).Weight(gfx.WeightBold)
    ui.Text("Heading 2").FontSize(ui.PageTheme().Metrics.FontSizeL + 6).Weight(gfx.WeightSemibold)
    ui.Text("Heading 3").FontSize(ui.PageTheme().Metrics.FontSizeL).Weight(gfx.WeightSemibold)
    ui.Text("Heading 4").FontSize(ui.PageTheme().Metrics.FontSizeM + 7).Weight(gfx.WeightSemibold)
})`, PageSnippetZh: `ui.Column().Gap(6).Children(func() {
    ui.Text("一级标题").FontSize(ui.PageTheme().Metrics.FontSizeL * 1.5).Weight(gfx.WeightBold)
    ui.Text("二级标题").FontSize(ui.PageTheme().Metrics.FontSizeL + 6).Weight(gfx.WeightSemibold)
    ui.Text("三级标题").FontSize(ui.PageTheme().Metrics.FontSizeL).Weight(gfx.WeightSemibold)
    ui.Text("四级标题").FontSize(ui.PageTheme().Metrics.FontSizeM + 7).Weight(gfx.WeightSemibold)
})`},
		{ID: "content", Title: "正文角色", Description: "段落、引导、大号与小号正文。", Snippet: `lead := ui.Slot().Height(32)
body := ui.Slot().Height(28)
large := ui.Slot().Height(28)
small := ui.Slot().Height(24)
components.Typography(canvas, theme, lead.Rect(),
    components.TypographyLead, "A complete type system for native desktop interfaces")
components.Typography(canvas, theme, body.Rect(),
    components.TypographyParagraph, "Paragraph text uses the theme's font size and foreground color.")
components.Typography(canvas, theme, large.Rect(),
    components.TypographyLarge, "Large · Key note")
components.Typography(canvas, theme, small.Rect(),
    components.TypographySmall, "Small · Compact labels and supporting copy")`, PageSnippet: `ui.Column().Gap(6).Children(func() {
    ui.Paragraph("A complete type system for native desktop interfaces", 0).
        FontSize(ui.PageTheme().Metrics.FontSizeM + 7).Muted()
    ui.Paragraph("Paragraph text uses the theme's font size and foreground color.", 0).
        FontSize(ui.PageTheme().Metrics.FontSizeM + 3)
    ui.Text("Large · Key note").
        FontSize(ui.PageTheme().Metrics.FontSizeM + 5).Weight(gfx.WeightSemibold)
    ui.Text("Small · Compact labels and supporting copy").
        FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium)
})`, PageSnippetZh: `ui.Column().Gap(6).Children(func() {
    ui.Paragraph("原生桌面界面的完整文字系统", 0).
        FontSize(ui.PageTheme().Metrics.FontSizeM + 7).Muted()
    ui.Paragraph("段落文字使用主题字号与前景色。", 0).
        FontSize(ui.PageTheme().Metrics.FontSizeM + 3)
    ui.Text("Large · 关键说明").
        FontSize(ui.PageTheme().Metrics.FontSizeM + 5).Weight(gfx.WeightSemibold)
    ui.Text("Small · 紧凑标签与辅助内容").
        FontSize(ui.PageTheme().Metrics.FontSizeM).Weight(gfx.WeightMedium)
})`},
		{ID: "muted", Title: "强调与弱化", Description: "正文、强调文字与弱化说明。", Snippet: `body := ui.Slot().Height(32)
strong := ui.Slot().Height(30)
note := ui.Slot().Height(26)
components.Typography(canvas, theme, body.Rect(),
    components.TypographyParagraph, "Body copy stays clear, stable, and readable.")
components.Typography(canvas, theme, strong.Rect(),
    components.TypographyLarge, "Key results use a heavier weight.")
components.Typography(canvas, theme, note.Rect(),
    components.TypographyMuted, "Secondary notes use the theme's muted foreground.")`, PageSnippet: `ui.Column().Gap(6).Children(func() {
    ui.Paragraph("Body copy stays clear, stable, and readable.", 0).
        FontSize(ui.PageTheme().Metrics.FontSizeM + 3)
    ui.Text("Key results use a heavier weight.").
        FontSize(ui.PageTheme().Metrics.FontSizeM + 5).Weight(gfx.WeightSemibold)
    ui.Text("Secondary notes use the theme's muted foreground.").
        FontSize(ui.PageTheme().Metrics.FontSizeM).Muted()
})`, PageSnippetZh: `ui.Column().Gap(6).Children(func() {
    ui.Paragraph("正文保持清晰、稳定且可读。", 0).
        FontSize(ui.PageTheme().Metrics.FontSizeM + 3)
    ui.Text("关键结果使用更高字重。").
        FontSize(ui.PageTheme().Metrics.FontSizeM + 5).Weight(gfx.WeightSemibold)
    ui.Text("次要说明使用主题的弱化前景色。").
        FontSize(ui.PageTheme().Metrics.FontSizeM).Muted()
})`},
		{ID: "overview", Title: "总览", Description: "标题层级、正文角色与强调弱化在一个窗口里。", Height: 494},
	},
}

// typographyLine is one line of the specimen: the role the component paints it in,
// the copy in both preview languages, and the room it needs.
type typographyLine struct {
	role    components.TypographyVariant
	text    string
	english string
	height  float32
}

var (
	typographyHierarchy = [...]typographyLine{
		{components.TypographyH1, "一级标题", "Heading 1", 40},
		{components.TypographyH2, "二级标题", "Heading 2", 36},
		{components.TypographyH3, "三级标题", "Heading 3", 32},
		{components.TypographyH4, "四级标题", "Heading 4", 30},
	}
	typographyContent = [...]typographyLine{
		{components.TypographyLead, "原生桌面界面的完整文字系统", "A complete type system for native desktop interfaces", 32},
		{components.TypographyParagraph, "段落文字使用主题字号与前景色。", "Paragraph text uses the theme's font size and foreground color.", 28},
		{components.TypographyLarge, "Large · 关键说明", "Large · Key note", 28},
		{components.TypographySmall, "Small · 紧凑标签与辅助内容", "Small · Compact labels and supporting copy", 24},
	}
	typographyMuted = [...]typographyLine{
		{components.TypographyParagraph, "正文保持清晰、稳定且可读。", "Body copy stays clear, stable, and readable.", 32},
		{components.TypographyLarge, "关键结果使用更高字重。", "Key results use a heavier weight.", 30},
		{components.TypographyMuted, "次要说明使用主题的弱化前景色。", "Secondary notes use the theme's muted foreground.", 26},
	}
)

// The specimens are the component's roles, declared with the page's text calls:
// Paragraph wraps, Text does not, and the role decides size, weight and color.
func (state *State) paintTypography(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintTypographyOverview(canvas, theme, size)
		return
	}
	lines := typographyHierarchy[:]
	switch state.exampleID {
	case "content":
		lines = typographyContent[:]
	case "muted":
		lines = typographyMuted[:]
	}
	state.drawPage(canvas, theme, size, 600, state.Text("Typography · 文字角色", "Typography · Text roles"), func() {
		state.paintTypographyLines(theme, lines)
	})
}

// paintTypographyLines draws one group of role specimens.
func (state *State) paintTypographyLines(theme gfx.Theme, lines []typographyLine) {
	ui.Column().Gap(6).Children(func() {
		for _, line := range lines {
			text := state.Text(line.text, line.english)
			switch line.role {
			case components.TypographyH1:
				ui.Text(text).FontSize(theme.Metrics.FontSizeL * 1.5).Weight(gfx.WeightBold)
			case components.TypographyH2:
				ui.Text(text).FontSize(theme.Metrics.FontSizeL + 6).Weight(gfx.WeightSemibold)
			case components.TypographyH3:
				ui.Text(text).FontSize(theme.Metrics.FontSizeL).Weight(gfx.WeightSemibold)
			case components.TypographyH4:
				ui.Text(text).FontSize(theme.Metrics.FontSizeM + 7).Weight(gfx.WeightSemibold)
			case components.TypographyLead:
				ui.Paragraph(text, 0).FontSize(theme.Metrics.FontSizeM + 7).Muted()
			case components.TypographyParagraph:
				ui.Paragraph(text, 0).FontSize(theme.Metrics.FontSizeM + 3)
			case components.TypographyLarge:
				ui.Text(text).FontSize(theme.Metrics.FontSizeM + 5).Weight(gfx.WeightSemibold)
			case components.TypographySmall:
				ui.Text(text).FontSize(theme.Metrics.FontSizeM).Weight(gfx.WeightMedium)
			default:
				ui.Text(text).FontSize(theme.Metrics.FontSizeM).Muted()
			}
		}
	})
}

// paintTypographyOverview draws the three specimen groups in one window.
func (state *State) paintTypographyOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}
	state.drawPage(canvas, theme, size, 600, state.Text("Typography · 文字角色", "Typography · Text roles"), func() {
		section(state.Text("标题层级", "Hierarchy"))
		state.paintTypographyLines(theme, typographyHierarchy[:])
		section(state.Text("正文角色", "Content roles"))
		state.paintTypographyLines(theme, typographyContent[:])
		section(state.Text("强调与弱化", "Emphasis and muted"))
		state.paintTypographyLines(theme, typographyMuted[:])
	})
}
