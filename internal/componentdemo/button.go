package componentdemo

import (
	"strconv"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/ui"
)

var buttonComponent = Component{
	ID: "button", Title: "Button", Category: "Actions", Summary: "按钮变体、修饰器、尺寸、图标与状态。",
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
		{ID: "variants", Title: "变体", Snippet: `ui.Button("Default").Clicked()
ui.Button("Primary").Primary().Clicked()
ui.Button("Secondary").Secondary().Clicked()
ui.Button("Danger").Danger().Clicked()
ui.Button("Warning").Variant(style.VariantWarning).Clicked()
ui.Button("Success").Success().Clicked()
ui.Button("Info").Info().Clicked()
ui.Button("Ghost").Ghost().Clicked()
ui.Button("Link").Link().Clicked()
ui.Button("Text").Text().Clicked()`, Description: "按动作的优先级选一个变体；语义色只在结果本身是重点时使用。", PageSnippet: `ui.Flow().Gap(12).Children(func() {
    ui.Button("Default").Clicked()
    ui.Button("Primary").Primary().Clicked()
    ui.Button("Secondary").Secondary().Clicked()
    ui.Button("Danger").Danger().Clicked()
    ui.Button("Warning").Variant(style.VariantWarning).Clicked()
    ui.Button("Success").Success().Clicked()
    ui.Button("Info").Info().Clicked()
    ui.Button("Ghost").Ghost().Clicked()
    ui.Button("Link").Link().Clicked()
    ui.Button("Text").Text().Clicked()
})`, PageSnippetZh: `ui.Flow().Gap(12).Children(func() {
    ui.Button("Default").Clicked()
    ui.Button("Primary").Primary().Clicked()
    ui.Button("Secondary").Secondary().Clicked()
    ui.Button("Danger").Danger().Clicked()
    ui.Button("Warning").Variant(style.VariantWarning).Clicked()
    ui.Button("Success").Success().Clicked()
    ui.Button("Info").Info().Clicked()
    ui.Button("Ghost").Ghost().Clicked()
    ui.Button("Link").Link().Clicked()
    ui.Button("Text").Text().Clicked()
})`, Height: 200},
		{ID: "modifiers", Title: "修饰器", Snippet: `ui.Button("Primary outline").Primary().Outline().Clicked()`, Description: "Outline 把填充换成描边，Text 去掉表面；两者都保留变体的颜色。", PageSnippet: `ui.Flow().Gap(12).Children(func() {
    ui.Button("Primary outline").Primary().Outline().Clicked()
    ui.Button("Danger outline").Danger().Outline().Clicked()
    ui.Button("Primary text").Primary().Text().Clicked()
})`, PageSnippetZh: `ui.Flow().Gap(12).Children(func() {
    ui.Button("Primary outline").Primary().Outline().Clicked()
    ui.Button("Danger outline").Danger().Outline().Clicked()
    ui.Button("Primary text").Primary().Text().Clicked()
})`, Height: 180},
		{ID: "sizes", Title: "尺寸", Snippet: `ui.Button("Medium").Clicked()`, Description: "四档尺寸：XSmall、Small、Medium、Large；不指定就是 Medium。", PageSnippet: `ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Button("XSmall").XSmall().Clicked()
    ui.Button("Small").Small().Clicked()
    ui.Button("Medium").Clicked()
    ui.Button("Large").Large().Clicked()
})`, PageSnippetZh: `ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Button("XSmall").XSmall().Clicked()
    ui.Button("Small").Small().Clicked()
    ui.Button("Medium").Clicked()
    ui.Button("Large").Large().Clicked()
})`, Height: 180},
		{ID: "icons", Title: "图标", Snippet: `ui.Button("More").Icon(m.moreIcon).IconOnly().Clicked()`, Description: "图标可以带文字，也可以用 IconOnly 单独成按钮。", PageSnippet: `ui.Flow().Gap(12).Items(ui.Center).Children(func() {
    ui.Button("More").Icon(m.moreIcon).Clicked()
    ui.Button("Folder").Icon(m.folderIcon).Primary().Clicked()
    ui.Button("More").Icon(m.moreIcon).IconOnly().Clicked()
    ui.Button("Folder").Icon(m.folderIcon).IconOnly().Primary().Clicked()
})`, PageSnippetZh: `ui.Flow().Gap(12).Items(ui.Center).Children(func() {
    ui.Button("更多").Icon(m.moreIcon).Clicked()
    ui.Button("文件夹").Icon(m.folderIcon).Primary().Clicked()
    ui.Button("更多").Icon(m.moreIcon).IconOnly().Clicked()
    ui.Button("文件夹").Icon(m.folderIcon).IconOnly().Primary().Clicked()
})`, Height: 200},
		{ID: "loading", Title: "加载", Snippet: `ui.Button("Installing…").Primary().Loading(true).Clicked()`, Description: "加载态用旋转指示器替换图标，按钮宽度与命中区域不变。", PageSnippet: `ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Button("Installing…").Primary().Loading(true).Clicked()
    ui.Button("Installing…").Loading(true).Clicked()
})`, PageSnippetZh: `ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Button("安装中…").Primary().Loading(true).Clicked()
    ui.Button("安装中…").Loading(true).Clicked()
})`, Height: 180},
		{ID: "disabled", Title: "禁用", Snippet: `ui.Button("Default").Disabled(true).Clicked()
ui.Button("Primary").Primary().Disabled(true).Clicked()
ui.Button("Secondary").Secondary().Disabled(true).Clicked()
ui.Button("Danger").Danger().Disabled(true).Clicked()
ui.Button("Warning").Variant(style.VariantWarning).Disabled(true).Clicked()
ui.Button("Success").Success().Disabled(true).Clicked()
ui.Button("Info").Info().Disabled(true).Clicked()
ui.Button("Ghost").Ghost().Disabled(true).Clicked()
ui.Button("Link").Link().Disabled(true).Clicked()
ui.Button("Text").Text().Disabled(true).Clicked()`, Description: "禁用后保留标签与无障碍语义，被 Tab 跳过，也不响应点击。", PageSnippet: `ui.Flow().Gap(12).Children(func() {
    ui.Button("Default").Disabled(true).Clicked()
    ui.Button("Primary").Primary().Disabled(true).Clicked()
    ui.Button("Danger").Danger().Disabled(true).Clicked()
    ui.Button("Ghost").Ghost().Disabled(true).Clicked()
})`, PageSnippetZh: `ui.Flow().Gap(12).Children(func() {
    ui.Button("Default").Disabled(true).Clicked()
    ui.Button("Primary").Primary().Disabled(true).Clicked()
    ui.Button("Danger").Danger().Disabled(true).Clicked()
    ui.Button("Ghost").Ghost().Disabled(true).Clicked()
})`, Height: 180},
		{ID: "overview", Title: "总览", Description: "一个窗口里看全部变体、修饰器、图标、尺寸、加载与禁用状态。", Height: 720},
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

func (state *State) countButtonClick() {
	state.button.count++
	state.button.label = state.buttonLabel()
}

func (state *State) buttonLabel() string {
	return state.Text("点击：", "Clicks: ") + strconv.FormatUint(state.button.count, 10)
}

func (state *State) paintButton(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	state.drawPage(canvas, theme, size, 620, "", func() {
		if state.exampleID == "default" {
			ui.Text(state.button.label).FontSize(theme.Metrics.FontSizeM).Weight(gfx.WeightSemibold)
			state.paintButtonCounter(theme)
		}
		if state.exampleID == "overview" {
			state.paintButtonVariants(theme)
			state.paintButtonModifiers(theme)
			state.paintButtonDisabled(theme)
			state.paintButtonIcons(theme)
			state.paintButtonSizes(theme)
			state.paintButtonLoading(theme)
			return
		}
		switch state.exampleID {
		case "variants":
			state.paintButtonVariants(theme)
		case "modifiers":
			state.paintButtonModifiers(theme)
		case "sizes":
			state.paintButtonSizes(theme)
		case "icons":
			state.paintButtonIcons(theme)
		case "loading":
			state.paintButtonLoading(theme)
		case "disabled":
			state.paintButtonDisabled(theme)
		}
	})
}

func (state *State) buttonSection(title string, theme gfx.Theme) {
	ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
}

// buttonKnob applies the preview's story controls to a button in an overview.
func (state *State) buttonKnob(button ui.Box) ui.Box {
	if state.knobs.disabled {
		button = button.Disabled(true)
	}
	if state.knobs.loading {
		button = button.Loading(true)
	}
	return button
}

func (state *State) paintButtonCounter(theme gfx.Theme) {
	if ui.Button("Click me").Hit(buttonPress.At(0), "Click me").Self(ui.Start).Clicked() {
		state.countButtonClick()
	}
	ui.Text(state.Text("点击按钮，或用 Tab / Enter 操作。", "Click the button, or use Tab / Enter.")).FontSize(theme.Metrics.FontSizeS).Muted()
}

func (state *State) paintButtonVariants(theme gfx.Theme) {
	state.buttonSection(state.Text("变体", "Variants"), theme)
	ui.Flow().Gap(theme.Metrics.GapItem).Children(func() {
		for index, label := range [...]string{"Default", "Primary", "Secondary", "Danger", "Warning", "Success", "Info", "Ghost", "Link", "Text"} {
			button := state.buttonKnob(ui.Button(label)).Hit(buttonPress.At(10+index), label)
			switch index {
			case 1:
				button.Primary()
			case 2:
				button.Secondary()
			case 3:
				button.Danger()
			case 4:
				button.Variant(style.VariantWarning)
			case 5:
				button.Success()
			case 6:
				button.Info()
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
}

func (state *State) paintButtonModifiers(theme gfx.Theme) {
	state.buttonSection(state.Text("修饰器", "Modifiers"), theme)
	ui.Flow().Gap(theme.Metrics.GapItem).Children(func() {
		for index, spec := range [...]struct {
			label string
			apply func(ui.Box) ui.Box
		}{
			{state.Text("Primary 描边", "Primary outline"), func(b ui.Box) ui.Box { return b.Primary().Outline() }},
			{state.Text("Danger 描边", "Danger outline"), func(b ui.Box) ui.Box { return b.Danger().Outline() }},
			{state.Text("Primary 文字", "Primary text"), func(b ui.Box) ui.Box { return b.Primary().Text() }},
		} {
			button := state.buttonKnob(spec.apply(ui.Button(spec.label))).Hit(buttonPress.At(30+index), spec.label)
			if button.Clicked() {
				state.countButtonClick()
			}
		}
	})
}

func (state *State) paintButtonDisabled(theme gfx.Theme) {
	state.buttonSection(state.Text("禁用", "Disabled"), theme)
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
}

func (state *State) paintButtonIcons(theme gfx.Theme) {
	state.buttonSection(state.Text("图标", "Icons"), theme)
	ui.Flow().Gap(theme.Metrics.GapItem).Children(func() {
		state.buttonKnob(ui.Button("More").Icon(moreIcon)).Hit(buttonPress.At(70), "More")
		state.buttonKnob(ui.Button("Folder").Icon(folderIcon).Primary()).Hit(buttonPress.At(71), "Folder")
	})
	state.buttonSection(state.Text("仅图标", "Icon only"), theme)
	ui.Flow().Gap(theme.Metrics.GapItem).Children(func() {
		state.buttonKnob(ui.Button("More").Icon(moreIcon).IconOnly()).Hit(buttonPress.At(72), "More")
		state.buttonKnob(ui.Button("Folder").Icon(folderIcon).IconOnly().Primary()).Hit(buttonPress.At(73), "Folder")
		state.buttonKnob(ui.Button("Info").Icon(infoIcon).IconOnly().Danger()).Hit(buttonPress.At(74), "Info")
	})
}

func (state *State) paintButtonSizes(theme gfx.Theme) {
	state.buttonSection(state.Text("尺寸", "Sizes"), theme)
	ui.Row().Gap(theme.Metrics.GapItem).Items(ui.Center).Children(func() {
		ui.Button("XSmall").XSmall().Hit(buttonPress.At(50), "XSmall")
		ui.Button("Small").Small().Hit(buttonPress.At(51), "Small")
		ui.Button("Medium").Hit(buttonPress.At(52), "Medium")
		ui.Button("Large").Large().Hit(buttonPress.At(53), "Large")
	})
}

func (state *State) paintButtonLoading(theme gfx.Theme) {
	state.buttonSection(state.Text("加载", "Loading"), theme)
	ui.Row().Gap(theme.Metrics.GapItem).Items(ui.Center).Children(func() {
		ui.Button(state.Text("安装中…", "Installing…")).Primary().Loading(true).Hit(buttonPress.At(60), "Loading")
		ui.Button(state.Text("安装中…", "Installing…")).Loading(true).Hit(buttonPress.At(61), "Loading")
	})
}
