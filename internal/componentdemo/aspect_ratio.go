package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/aspectratio"
)

var aspectRatioComponent = Component{
	ID: "aspect-ratio", Title: "Aspect Ratio", Category: "Layout", Summary: "在不同容器宽度下保持稳定内容比例。",
	paint: (*State).paintAspectRatio,
	Examples: []Example{
		{ID: "default", Title: "16:9 预览", Description: "页面盒子按调用方给出的宽度推导高度，内容仍是应用的页面子节点。", Snippet: `ratio := float32(16.0 / 9.0)
width := min(size.Width-48, float32(480))
height := components.AspectRatio(gfx.Rect{Width: width}, ratio).Height
media := ui.Slot().Size(width, height)
bounds := components.AspectRatio(media.Rect(), ratio)
canvas.Rounded(bounds, theme.Metrics.RadiusSurface, theme.Muted)`, PageSnippet: `m.media.Ratio(16, 9)
aspectratio.View("16:9 release preview", m.media, func() {
    ui.Column().Center().Radius(ui.PageTheme().Metrics.RadiusSurface).
        Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("16:9 release preview").Muted()
    })
}).FillWidth().MaxWidth(480)`, PageSnippetZh: `m.media.Ratio(16, 9)
aspectratio.View("16:9 发布预览", m.media, func() {
    ui.Column().Center().Radius(ui.PageTheme().Metrics.RadiusSurface).
        Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("16:9 发布预览").Muted()
    })
}).FillWidth().MaxWidth(480)`},
		{ID: "square", Title: "方形封面", Description: "同一 API 改用 1:1 比例；没有为某种比例单独设构造函数。", Snippet: `width := min(size.Width-48, float32(240))
height := components.AspectRatio(gfx.Rect{Width: width}, 1).Height
media := ui.Slot().Size(width, height)
bounds := components.AspectRatio(media.Rect(), 1)
canvas.Rounded(bounds, theme.Metrics.RadiusSurface, theme.Muted)`, PageSnippet: `m.media.Ratio(1, 1)
aspectratio.View("1:1 cover", m.media, func() {
    ui.Column().Center().Radius(ui.PageTheme().Metrics.RadiusSurface).
        Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("1:1 cover").Muted()
    })
}).FillWidth().MaxWidth(240)`, PageSnippetZh: `m.media.Ratio(1, 1)
aspectratio.View("1:1 封面", m.media, func() {
    ui.Column().Center().Radius(ui.PageTheme().Metrics.RadiusSurface).
        Background(ui.PageTheme().Muted).Children(func() {
        ui.Text("1:1 封面").Muted()
    })
}).FillWidth().MaxWidth(240)`},
		{ID: "overview", Title: "总览", Description: "16:9 预览与 1:1 封面在一个窗口里。", Height: 612},
	},
}

// aspectRatioDemo is one example's ratio box. It is kept beside the State
// rather than rebuilt in each paint, so the layout is reused and a warm paint
// allocates nothing.
type aspectRatioDemo struct {
	box  aspectratio.Box
	box2 aspectratio.Box
}

func aspectRatioDemoFor(state *State) *aspectRatioDemo {
	if demo := state.models().aspectRatio; demo != nil {
		return demo
	}
	demo := &aspectRatioDemo{box: *aspectratio.New()}
	state.models().aspectRatio = demo
	return demo
}

func (state *State) paintAspectRatio(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := aspectRatioDemoFor(state)
	if state.exampleID == "overview" {
		state.paintAspectRatioOverview(canvas, theme, size, demo)
		return
	}
	ratioWidth, ratioHeight, maxWidth := float32(16), float32(9), float32(480)
	title := state.Text("16:9 发布预览", "16:9 release preview")
	if state.exampleID == "square" {
		ratioWidth, ratioHeight, maxWidth = 1, 1, 240
		title = state.Text("1:1 封面", "1:1 cover")
	}
	demo.box.Ratio(ratioWidth, ratioHeight)
	state.drawPage(canvas, theme, size, 520, title, func() {
		aspectratio.View(title, &demo.box, func() {
			ui.Column().Center().
				Radius(theme.Metrics.RadiusSurface).
				Background(theme.Muted).
				Children(func() {
					ui.Text(title).Muted()
				})
		}).FillWidth().MaxWidth(maxWidth)
	})
}

// paintAspectRatioOverview draws the 16:9 preview and the 1:1 cover in one
// window; each keeps its own box.
func (state *State) paintAspectRatioOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, demo *aspectRatioDemo) {
	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}
	preview := state.Text("16:9 发布预览", "16:9 release preview")
	cover := state.Text("1:1 封面", "1:1 cover")
	demo.box.Ratio(16, 9)
	demo.box2.Ratio(1, 1)
	state.drawPage(canvas, theme, size, 520, state.Text("Aspect Ratio · 稳定比例", "Aspect Ratio · Stable content"), func() {
		section(preview)
		aspectratio.View(preview, &demo.box, func() {
			ui.Column().Center().Radius(theme.Metrics.RadiusSurface).Background(theme.Muted).Children(func() {
				ui.Text(preview).Muted()
			})
		}).FillWidth().MaxWidth(480)
		section(cover)
		aspectratio.View(cover, &demo.box2, func() {
			ui.Column().Center().Radius(theme.Metrics.RadiusSurface).Background(theme.Muted).Children(func() {
				ui.Text(cover).Muted()
			})
		}).FillWidth().MaxWidth(240)
	})
}
