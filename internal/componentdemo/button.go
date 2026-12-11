package componentdemo

import (
	"strconv"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var buttonComponent = Component{
	ID: "button", Title: "Button", Category: "Actions", Summary: "按钮变体、禁用状态与点击计数。",
	paint: (*State).paintButton, initialize: (*State).initializeButton,
	Examples: []Example{
		{ID: "default", Title: "点击计数", Description: "点击或键盘激活按钮，更新调用方持有的计数。", Snippet: `if ui.Button("Click me").Self(ui.Start).Clicked() {
    state.clicks++
}`, PageSnippet: `ui.Textf("Clicks: %d", m.clicks)
if ui.Button("Click me").Self(ui.Start).Clicked() {
    m.clicks++
}
ui.Text("Click the button, or use Tab / Enter.").Muted()`, PageSnippetZh: `ui.Textf("点击：%d", m.clicks)
if ui.Button("Click me").Self(ui.Start).Clicked() {
    m.clicks++
}
ui.Text("点击按钮，或用 Tab / Enter 操作。").Muted()`, Height: 180},
		{ID: "variants", Title: "六种变体", Description: "六种生产按钮外观共享同一个点击计数。", Snippet: `ui.Grid(128).Gap(12).Children(func() {
    ui.Button("Default").Clicked()
    ui.Button("Destructive").Destructive().Clicked()
    ui.Button("Outline").Outline().Clicked()
    ui.Button("Secondary").Secondary().Clicked()
    ui.Button("Ghost").Ghost().Clicked()
    ui.Button("Link").Link().Clicked()
})`, PageSnippet: `ui.Textf("Clicks: %d", m.clicks)
ui.Grid(128).Gap(12).Children(func() {
    if ui.Button("Default").Clicked() {
        m.clicks++
    }
    if ui.Button("Destructive").Destructive().Clicked() {
        m.clicks++
    }
    if ui.Button("Outline").Outline().Clicked() {
        m.clicks++
    }
    if ui.Button("Secondary").Secondary().Clicked() {
        m.clicks++
    }
    if ui.Button("Ghost").Ghost().Clicked() {
        m.clicks++
    }
    if ui.Button("Link").Link().Clicked() {
        m.clicks++
    }
})
ui.Text("Six appearances; every activation counts.").Muted()`, PageSnippetZh: `ui.Textf("点击：%d", m.clicks)
ui.Grid(128).Gap(12).Children(func() {
    if ui.Button("Default").Clicked() {
        m.clicks++
    }
    if ui.Button("Destructive").Destructive().Clicked() {
        m.clicks++
    }
    if ui.Button("Outline").Outline().Clicked() {
        m.clicks++
    }
    if ui.Button("Secondary").Secondary().Clicked() {
        m.clicks++
    }
    if ui.Button("Ghost").Ghost().Clicked() {
        m.clicks++
    }
    if ui.Button("Link").Link().Clicked() {
        m.clicks++
    }
})
ui.Text("六种外观；每次激活都会计数。").Muted()`, Height: 230},
		{ID: "disabled", Title: "禁用变体", Description: "六种变体保留禁用语义，不响应点击。", Snippet: `ui.Grid(128).Gap(12).Children(func() {
    ui.Button("Default").Disabled(true).Clicked()
    ui.Button("Destructive").Destructive().Disabled(true).Clicked()
    ui.Button("Outline").Outline().Disabled(true).Clicked()
    ui.Button("Secondary").Secondary().Disabled(true).Clicked()
    ui.Button("Ghost").Ghost().Disabled(true).Clicked()
    ui.Button("Link").Link().Disabled(true).Clicked()
})`, PageSnippet: `ui.Textf("Clicks: %d", m.clicks)
ui.Grid(128).Gap(12).Children(func() {
    ui.Button("Default").Disabled(true).Clicked()
    ui.Button("Destructive").Destructive().Disabled(true).Clicked()
    ui.Button("Outline").Outline().Disabled(true).Clicked()
    ui.Button("Secondary").Secondary().Disabled(true).Clicked()
    ui.Button("Ghost").Ghost().Disabled(true).Clicked()
    ui.Button("Link").Link().Disabled(true).Clicked()
})
ui.Text("All disabled; they neither count nor take focus.").Muted()`, PageSnippetZh: `ui.Textf("点击：%d", m.clicks)
ui.Grid(128).Gap(12).Children(func() {
    ui.Button("Default").Disabled(true).Clicked()
    ui.Button("Destructive").Destructive().Disabled(true).Clicked()
    ui.Button("Outline").Outline().Disabled(true).Clicked()
    ui.Button("Secondary").Secondary().Disabled(true).Clicked()
    ui.Button("Ghost").Ghost().Disabled(true).Clicked()
    ui.Button("Link").Link().Disabled(true).Clicked()
})
ui.Text("全部禁用；不会计数或获得焦点。").Muted()`, Height: 230},
	},
}

var (
	buttonUI = tree.Feature("button")
	// buttonPress's item i is the i-th button of the example.
	buttonPress = tree.Sub(buttonUI, tree.Name("press"))
)

type buttonState struct {
	count uint64
	label string
}

func (state *State) initializeButton() {
	state.button.label = state.buttonLabel()
}

func (state *State) buttonLabel() string {
	return state.Text("点击：", "Clicks: ") + strconv.FormatUint(state.button.count, 10)
}

func (state *State) countButtonClick() {
	state.button.count++
	state.button.label = state.buttonLabel()
}

func (state *State) paintButton(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	countLabel := state.button.label
	if countLabel == "" {
		countLabel = state.buttonLabel()
	}
	state.drawPage(canvas, theme, size, 480, "", func() {
		ui.Text(countLabel).FontSize(theme.Metrics.FontSizeM).Weight(gfx.WeightSemibold)
		if state.exampleID == "default" {
			if ui.Button("Click me").Hit(buttonPress.At(0), "Click me").Self(ui.Start).Clicked() {
				state.countButtonClick()
			}
			ui.Text(state.Text("点击按钮，或用 Tab / Enter 操作。", "Click the button, or use Tab / Enter.")).FontSize(theme.Metrics.FontSizeS).Muted()
			return
		}
		disabled := state.exampleID == "disabled"
		ui.Grid(128).Gap(12).Children(func() {
			for index, label := range [...]string{"Default", "Destructive", "Outline", "Secondary", "Ghost", "Link"} {
				button := ui.Button(label).Hit(buttonPress.At(index), label).Disabled(disabled)
				switch index {
				case 1:
					button.Destructive()
				case 2:
					button.Outline()
				case 3:
					button.Secondary()
				case 4:
					button.Ghost()
				case 5:
					button.Link()
				}
				if button.Clicked() {
					state.countButtonClick()
				}
			}
		})
		caption := state.Text("六种外观；每次激活都会计数。", "Six appearances; every activation counts.")
		if disabled {
			caption = state.Text("全部禁用；不会计数或获得焦点。", "All disabled; they neither count nor take focus.")
		}
		ui.Text(caption).FontSize(theme.Metrics.FontSizeS).Muted()
	})
}
