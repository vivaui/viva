package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var progressRingComponent = Component{
	ID: "progress-ring", Title: "Progress Ring", Category: "Feedback", Summary: "环形进度：按比例顺时针填充，可着状态色，也可无限转动。",
	Source: "ui/leaves_paint.go", paint: (*State).paintProgressRing,
	Examples: []Example{
		{ID: "default", Title: "环形与状态色", Description: "Segments 把进度条分成几段，前几段按比例填满；Circle 把进度条画成圆环，Status 用成功、警告、危险色填充；Indeterminate 的环不断转动，系统要求减少动效时静止。", Snippet: `ui.Progress(c, m.done/m.total).Circle().Size(80, 80)
ui.Progress(c, 1).Circle().Status(ui.StatusSuccess)
ui.Progress(c, 0).Circle().Indeterminate()
ui.Progress(c, 0.6).Segments(5)`, PageSnippet: `ui.Progress(c, m.done/m.total).Circle().Size(80, 80)
ui.Progress(c, 1).Circle().Status(ui.StatusSuccess)
ui.Progress(c, 0).Circle().Indeterminate()
ui.Progress(c, 0.6).Segments(5)`, PageSnippetZh: `ui.Progress(c, m.done/m.total).Circle().Size(80, 80)
ui.Progress(c, 1).Circle().Status(ui.StatusSuccess)
ui.Progress(c, 0).Circle().Indeterminate()
ui.Progress(c, 0.6).Segments(5)`},
	},
}

func (state *State) paintProgressRing(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	state.drawPage(canvas, theme, size, 640, state.Text("Progress · 环形", "Progress · Ring"), func(c ui.C) {
		ui.Column(c).Gap(14).Children(func() {
			ui.Progress(c, 0).Value("Waiting...")
			ui.Progress(c, 0.3).Value("30%")
			ui.Progress(c, 0.8).Status(ui.StatusDanger).Value("80%")
			ui.Progress(c, 1).Status(ui.StatusSuccess).Value("100%")
			ui.Progress(c, 0.6).Segments(5).Label(state.Text("阶段", "Stages"))
		})
		ui.Row(c).Gap(20).Items(ui.Center).Children(func() {
			ui.Progress(c, 0).Circle().Value("0%")
			ui.Progress(c, 0.3).Circle().Value("30%")
			ui.Progress(c, 1).Circle().Status(ui.StatusSuccess).Size(80, 80).Value("100%")
			ui.Progress(c, 0.8).Circle().Status(ui.StatusDanger).Size(48, 48).Value("80%")
		})
		ui.Row(c).Gap(20).Items(ui.Center).Children(func() {
			ui.Progress(c, 0.3).Circle().Size(16, 16).Label(state.Text("上传", "Upload"))
			ui.Progress(c, 0.8).Circle().Status(ui.StatusDanger).Size(16, 16).Label(state.Text("失败", "Failed"))
			ui.Progress(c, 1).Circle().Status(ui.StatusSuccess).Size(16, 16).Label(state.Text("完成", "Done"))
			ui.Progress(c, 0.3).Pie().Size(16, 16).Label(state.Text("饼", "Pie"))
			ui.Progress(c, 0.6).Pie().Status(ui.StatusDanger).Size(16, 16).Label(state.Text("饼", "Pie"))
			ui.Progress(c, 1).Pie().Status(ui.StatusSuccess).Size(16, 16).Label(state.Text("饼", "Pie"))
		})
	})
}
