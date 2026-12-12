package componentdemo

import (
	"strconv"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var buttonComponent = Component{
	ID: "button", Title: "Button", Category: "Actions", Summary: "按钮变体、禁用状态与点击计数。",
	paint: (*State).paintButton, initialize: (*State).initializeButton,
	Examples: []Example{
		{ID: "overview", Title: "总览", Description: "一个窗口里看全部变体、修饰器、图标、尺寸、加载与禁用状态。", Height: 820},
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
		{ID: "variants", Title: "六种变体", Description: "六种生产按钮外观共享同一个点击计数。", Snippet: `ui.Flow().Gap(12).Children(func() {
    ui.Button("Default").Clicked()
    ui.Button("Destructive").Danger().Clicked()
    ui.Button("Outline").Outline().Clicked()
    ui.Button("Secondary").Secondary().Clicked()
    ui.Button("Ghost").Ghost().Clicked()
    ui.Button("Link").Link().Clicked()
})`, PageSnippet: `ui.Textf("Clicks: %d", m.clicks)
ui.Flow().Gap(12).Children(func() {
    if ui.Button("Default").Clicked() {
        m.clicks++
    }
    if ui.Button("Destructive").Danger().Clicked() {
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
ui.Flow().Gap(12).Children(func() {
    if ui.Button("Default").Clicked() {
        m.clicks++
    }
    if ui.Button("Destructive").Danger().Clicked() {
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
		{ID: "disabled", Title: "禁用变体", Description: "六种变体保留禁用语义，不响应点击。", Snippet: `ui.Flow().Gap(12).Children(func() {
    ui.Button("Default").Disabled(true).Clicked()
    ui.Button("Destructive").Danger().Disabled(true).Clicked()
    ui.Button("Outline").Outline().Disabled(true).Clicked()
    ui.Button("Secondary").Secondary().Disabled(true).Clicked()
    ui.Button("Ghost").Ghost().Disabled(true).Clicked()
    ui.Button("Link").Link().Disabled(true).Clicked()
})`, PageSnippet: `ui.Textf("Clicks: %d", m.clicks)
ui.Flow().Gap(12).Children(func() {
    ui.Button("Default").Disabled(true).Clicked()
    ui.Button("Destructive").Danger().Disabled(true).Clicked()
    ui.Button("Outline").Outline().Disabled(true).Clicked()
    ui.Button("Secondary").Secondary().Disabled(true).Clicked()
    ui.Button("Ghost").Ghost().Disabled(true).Clicked()
    ui.Button("Link").Link().Disabled(true).Clicked()
})
ui.Text("All disabled; they neither count nor take focus.").Muted()`, PageSnippetZh: `ui.Textf("点击：%d", m.clicks)
ui.Flow().Gap(12).Children(func() {
    ui.Button("Default").Disabled(true).Clicked()
    ui.Button("Destructive").Danger().Disabled(true).Clicked()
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
	state.drawPage(canvas, theme, size, 620, "", func() {
		ui.Text(countLabel).FontSize(theme.Metrics.FontSizeM).Weight(gfx.WeightSemibold)
		if state.exampleID == "overview" {
			state.paintButtonOverview(theme)
			return
		}
		if state.exampleID == "default" {
			if ui.Button("Click me").Hit(buttonPress.At(0), "Click me").Self(ui.Start).Clicked() {
				state.countButtonClick()
			}
			ui.Text(state.Text("点击按钮，或用 Tab / Enter 操作。", "Click the button, or use Tab / Enter.")).FontSize(theme.Metrics.FontSizeS).Muted()
			return
		}
		disabled := state.exampleID == "disabled"
		ui.Flow().Gap(12).Children(func() {
			for index, label := range [...]string{"Default", "Destructive", "Outline", "Secondary", "Ghost", "Link"} {
				button := ui.Button(label).Hit(buttonPress.At(index), label).Disabled(disabled)
				switch index {
				case 1:
					button.Danger()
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

// paintButtonOverview draws every Button treatment in one page: the counter,
// all ten variants, the outline and text modifiers, disabled, sizes and
// loading. It is the single-window story the site shows for the component, so
// every id in it is distinct (buttonPress.At with a section base).
func (state *State) paintButtonOverview(theme gfx.Theme) {
	knob := func(button ui.Box) ui.Box {
		if state.knobs.disabled {
			button = button.Disabled(true)
		}
		if state.knobs.loading {
			button = button.Loading(true)
		}
		return button
	}
	if ui.Button("Click me").Hit(buttonPress.At(0), "Click me").Self(ui.Start).Clicked() {
		state.countButtonClick()
	}
	ui.Text(state.Text("点击按钮，或用 Tab / Enter 操作。", "Click the button, or use Tab / Enter.")).FontSize(theme.Metrics.FontSizeS).Muted()

	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}

	section(state.Text("变体", "Variants"))
	ui.Flow().Gap(theme.Metrics.GapItem).Children(func() {
		for index, label := range [...]string{"Default", "Primary", "Secondary", "Danger", "Warning", "Success", "Info", "Ghost", "Link", "Text"} {
			button := knob(ui.Button(label)).Hit(buttonPress.At(10+index), label)
			switch index {
			case 1:
				button.Primary()
			case 2:
				button.Secondary()
			case 3:
				button.Danger()
			case 4:
				button.Variant(components.ButtonWarning)
			case 5:
				button.Variant(components.ButtonSuccess)
			case 6:
				button.Variant(components.ButtonInfo)
			case 7:
				button.Ghost()
			case 8:
				button.Link()
			case 9:
				button.Text()
			}
			if button.Clicked() {
				state.countButtonClick()
			}
		}
	})

	section(state.Text("修饰器", "Modifiers"))
	ui.Flow().Gap(theme.Metrics.GapItem).Children(func() {
		for index, spec := range [...]struct {
			label string
			apply func(ui.Box) ui.Box
		}{
			{"Primary outline", func(b ui.Box) ui.Box { return b.Primary().Outline() }},
			{"Danger outline", func(b ui.Box) ui.Box { return b.Danger().Outline() }},
			{"Text primary", func(b ui.Box) ui.Box { return b.Primary().Text() }},
		} {
			button := knob(spec.apply(ui.Button(spec.label))).Hit(buttonPress.At(30+index), spec.label)
			if button.Clicked() {
				state.countButtonClick()
			}
		}
	})

	section(state.Text("禁用", "Disabled"))
	ui.Flow().Gap(theme.Metrics.GapItem).Children(func() {
		for index, label := range [...]string{"Default", "Primary", "Danger", "Ghost"} {
			button := ui.Button(label).Hit(buttonPress.At(40+index), label).Disabled(true)
			switch index {
			case 1:
				button.Primary()
			case 2:
				button.Danger()
			case 3:
				button.Ghost()
			}
		}
	})

	section(state.Text("图标", "Icons"))
	ui.Row().Gap(theme.Metrics.GapItem).Items(ui.Center).Children(func() {
		knob(ui.Button("More").Icon(moreIcon)).Hit(buttonPress.At(70), "More")
		knob(ui.Button("Folder").Icon(folderIcon).Primary()).Hit(buttonPress.At(71), "Folder")
	})

	section(state.Text("仅图标", "Icon only"))
	ui.Row().Gap(theme.Metrics.GapItem).Items(ui.Center).Children(func() {
		knob(ui.Button("More").Icon(moreIcon).IconOnly()).Hit(buttonPress.At(72), "More")
		knob(ui.Button("Folder").Icon(folderIcon).IconOnly().Primary()).Hit(buttonPress.At(73), "Folder")
		knob(ui.Button("Info").Icon(infoIcon).IconOnly().Danger()).Hit(buttonPress.At(74), "Info")
	})

	section(state.Text("尺寸", "Sizes"))
	ui.Row().Gap(theme.Metrics.GapItem).Items(ui.Center).Children(func() {
		ui.Button("XSmall").XSmall().Hit(buttonPress.At(50), "XSmall")
		ui.Button("Small").Small().Hit(buttonPress.At(51), "Small")
		ui.Button("Default").Hit(buttonPress.At(52), "Default")
		ui.Button("Large").Large().Hit(buttonPress.At(53), "Large")
	})

	section(state.Text("加载", "Loading"))
	ui.Row().Gap(theme.Metrics.GapItem).Items(ui.Center).Children(func() {
		ui.Button("Installing…").Primary().Loading(true).Hit(buttonPress.At(60), "Installing…")
		ui.Button("Installing…").Loading(true).Hit(buttonPress.At(61), "Installing…")
	})
}
