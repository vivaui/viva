package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/result"
)

var resultComponent = Component{
	ID: "result", Title: "Result", Category: "Feedback", Summary: "任务结果页：大状态图标、标题、说明与后续操作。",
	Source: "ui/result/result.go", paint: (*State).paintResult,
	Examples: []Example{
		{ID: "default", Title: "成功", Description: "状态决定图标与颜色；操作区放下一步按钮。", Snippet: `result.View(result.Spec{
    Status:      ui.StatusSuccess,
    Title:       "Key imported",
    Description: "The key is now in your vault.",
}, func() {
    ui.Button("Done")
}).Fill()`, PageSnippet: `result.View(result.Spec{
    Status:      ui.StatusSuccess,
    Title:       "Key imported",
    Description: "The key is now in your vault.",
}, func() {
    ui.Button("Done")
}).Fill()`, PageSnippetZh: `result.View(result.Spec{
    Status:      ui.StatusSuccess,
    Title:       "Key imported",
    Description: "The key is now in your vault.",
}, func() {
    ui.Button("Done")
}).Fill()`},
		{ID: "failure", Title: "失败与警告", Description: "危险与警告沿用同一套 ui.Status。", Snippet: `result.View(result.Spec{
    Status:      ui.StatusDanger,
    Title:       "Import failed",
    Description: "The file is not a private key.",
}, func() {
    ui.Button("Try again")
}).Fill()`, PageSnippet: `result.View(result.Spec{
    Status:      ui.StatusDanger,
    Title:       "Import failed",
    Description: "The file is not a private key.",
}, func() {
    ui.Button("Try again")
}).Fill()`, PageSnippetZh: `result.View(result.Spec{
    Status:      ui.StatusDanger,
    Title:       "Import failed",
    Description: "The file is not a private key.",
}, func() {
    ui.Button("Try again")
}).Fill()`},
		{ID: "overview", Title: "总览", Description: "成功与失败结果页在一个窗口里。", Height: 520},
	},
}

// resultDemo keeps the closure the result calls for its actions, made once.
type resultDemo struct {
	label   string
	actions func()
}

func resultDemoFor(state *State) *resultDemo {
	if demo := state.models().result; demo != nil {
		return demo
	}
	demo := &resultDemo{}
	demo.actions = func() { ui.Button(demo.label) }
	state.models().result = demo
	return demo
}

func (state *State) paintResult(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := resultDemoFor(state)
	if state.exampleID == "overview" {
		state.paintResultOverview(canvas, theme, size, demo)
		return
	}
	spec := result.Spec{
		Status: ui.StatusSuccess, Title: state.Text("密钥已导入", "Key imported"),
		Description: state.Text("密钥已保存在你的保险库中。", "The key is now in your vault."),
	}
	demo.label = state.Text("完成", "Done")
	if state.exampleID == "failure" {
		spec.Status = ui.StatusDanger
		spec.Title, spec.Description = state.Text("导入失败", "Import failed"), state.Text("该文件不是私钥。", "The file is not a private key.")
		demo.label = state.Text("重试", "Try again")
	}
	state.drawStage(canvas, theme, size, func() {
		result.View(spec, demo.actions).Fill()
	})
}

// paintResultOverview draws the success and the failure result page in one
// window.
func (state *State) paintResultOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, demo *resultDemo) {
	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}
	state.drawPage(canvas, theme, size, 560, state.Text("Result · 任务结果", "Result · Task result"), func() {
		section(state.Text("成功", "Success"))
		demo.label = state.Text("完成", "Done")
		result.View(result.Spec{
			Status: ui.StatusSuccess, Title: state.Text("密钥已导入", "Key imported"),
			Description: state.Text("密钥已保存在你的保险库中。", "The key is now in your vault."),
		}, demo.actions).FillWidth()

		section(state.Text("失败", "Failure"))
		demo.label = state.Text("重试", "Try again")
		result.View(result.Spec{
			Status: ui.StatusDanger, Title: state.Text("导入失败", "Import failed"),
			Description: state.Text("该文件不是私钥。", "The file is not a private key."),
		}, demo.actions).FillWidth()
	})
}
