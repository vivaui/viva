package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var accordionComponent = Component{
	ID: "accordion", Title: "Accordion", Category: "Data Display", Summary: "由调用方持有展开状态的多段折叠内容。",
	paint: (*State).paintAccordion, initialize: initializeAccordion,
	Examples: []Example{
		{ID: "default", Title: "常见问题", Description: "点击标题独立展开或收起内容。", Snippet: `items := tree.Sub(page, tree.Name("item"))
accordion := components.BeginAccordion(canvas, theme, bounds)
for index, title := range titles {
    content := accordion.Item(items.At(index), title, open&(1<<index) != 0, 38)
    if content.Height > 0 {
        style := gfx.TextStyle{Size: theme.Metrics.FontSizeM, Color: theme.MutedForeground}
        canvas.Label(answers[index], content, style)
    }
    if canvas.Clicked(items.At(index)) {
        open ^= 1 << index
    }
}`, PageSnippet: `m.faq.Multiple = true
ui.Accordion(m.faq, []ui.AccordionItem{
    {Title: "Does it repaint constantly?", Content: func() {
        ui.Text("A new frame is submitted only when content changes.").Muted()
    }},
    {Title: "Who owns the state?", Content: func() {
        ui.Text("The expanded state is owned explicitly by the application.").Muted()
    }},
    {Title: "Is it keyboard accessible?", Content: func() {
        ui.Text("Headers declare focusable button semantics.").Muted()
    }},
})`, PageSnippetZh: `m.faq.Multiple = true
ui.Accordion(m.faq, []ui.AccordionItem{
    {Title: "是否持续重绘？", Content: func() {
        ui.Text("仅在内容变化时提交新帧。").Muted()
    }},
    {Title: "状态由谁持有？", Content: func() {
        ui.Text("展开位由应用状态明确持有。").Muted()
    }},
    {Title: "是否支持键盘？", Content: func() {
        ui.Text("标题声明为可聚焦按钮语义。").Muted()
    }},
})`},
		{ID: "disabled", Title: "禁用状态", Description: "保留展开内容，但所有标题均不可交互。", Snippet: `items := tree.Sub(page, tree.Name("item"))
accordion := components.BeginAccordion(canvas, theme, bounds).Disabled()
for index, title := range titles {
    content := accordion.Item(items.At(index), title, open&(1<<index) != 0, 38)
    if content.Height > 0 {
        style := gfx.TextStyle{Size: theme.Metrics.FontSizeM, Color: theme.MutedForeground}
        canvas.Label(answers[index], content, style)
    }
}`, PageSnippet: `m.faq.Disabled = true
m.faq.Multiple = true
ui.Accordion(m.faq, []ui.AccordionItem{
    {Title: "Does it repaint constantly?", Content: func() {
        ui.Text("A new frame is submitted only when content changes.").Muted()
    }},
    {Title: "Who owns the state?", Content: func() {
        ui.Text("The expanded state is owned explicitly by the application.").Muted()
    }},
    {Title: "Is it keyboard accessible?", Content: func() {
        ui.Text("Headers declare focusable button semantics.").Muted()
    }},
})`, PageSnippetZh: `m.faq.Disabled = true
m.faq.Multiple = true
ui.Accordion(m.faq, []ui.AccordionItem{
    {Title: "是否持续重绘？", Content: func() {
        ui.Text("仅在内容变化时提交新帧。").Muted()
    }},
    {Title: "状态由谁持有？", Content: func() {
        ui.Text("展开位由应用状态明确持有。").Muted()
    }},
    {Title: "是否支持键盘？", Content: func() {
        ui.Text("标题声明为可聚焦按钮语义。").Muted()
    }},
})`},
		{ID: "panel", Title: "基础面板", Description: "带边框的面板：标题前的三角在展开时转向下方，内容区在浅色底上以 0.2 秒的曲线展开；单项可禁用，可在标题末尾放附加文字。", Snippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})`, PageSnippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})`, PageSnippetZh: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})`},
		{ID: "panel-borderless", Title: "简洁面板", Description: "去掉外边框和圆角。", Snippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
m.panel.Borderless = true`, PageSnippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
m.panel.Borderless = true`, PageSnippetZh: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
m.panel.Borderless = true`},
		{ID: "panel-nested", Title: "嵌套面板", Description: "面板的内容里可以再放一个面板。", Snippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
// a panel inside Content: ui.Accordion(nested, items)`, PageSnippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
// a panel inside Content: ui.Accordion(nested, items)`, PageSnippetZh: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
// a panel inside Content: ui.Accordion(nested, items)`},
		{ID: "panel-icon-right", Title: "右侧图标", Description: "三角放在标题行末尾。", Snippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
m.panel.IconRight = true`, PageSnippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
m.panel.IconRight = true`, PageSnippetZh: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
m.panel.IconRight = true`},
		{ID: "panel-no-icon", Title: "隐藏图标", Description: "单项用 NoIcon 去掉三角。", Snippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
// AccordionItem{Title: "…", NoIcon: true}`, PageSnippet: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
// AccordionItem{Title: "…", NoIcon: true}`, PageSnippetZh: `m.panel.Style = ui.AccordionPanel
ui.Accordion(m.panel, []ui.AccordionItem{
    {Title: "Beijing Toutiao Technology Co., Ltd.", Content: m.body},
    {Title: "Introduce", Content: m.body, Disabled: true},
    {Title: "The Underlying AI Technology", Content: m.body},
})
// AccordionItem{Title: "…", NoIcon: true}`},
		{ID: "overview", Title: "总览", Description: "常见问题、禁用与五种面板样式在同一个窗口切换。", Height: 640},
	},
}

func initializeAccordion(state *State) { state.flags = 1 }

// accordionDemo is one example's page disclosure state and the fixed items it
// declares. It is kept beside the State rather than rebuilt in each paint, so a
// warm paint allocates nothing and the content closures stay stable.
type accordionDemo struct {
	faq   ui.AccordionState
	items []ui.AccordionItem
	// The panel looks keep their own state: they animate, so their open rows are
	// not rebuilt from the example flags each paint.
	panel, nested, noIcon, inner *ui.AccordionState
	panelItems                   []ui.AccordionItem
	nestedItems                  []ui.AccordionItem
	innerItems                   []ui.AccordionItem
	noIconItems                  []ui.AccordionItem
}

var accordionDemos = map[*State]*accordionDemo{}

func accordionDemoFor(state *State) *accordionDemo {
	if demo := accordionDemos[state]; demo != nil {
		return demo
	}
	titles := [3]string{
		state.Text("是否持续重绘？", "Does it repaint constantly?"),
		state.Text("状态由谁持有？", "Who owns the state?"),
		state.Text("是否支持键盘？", "Is it keyboard accessible?"),
	}
	answers := [3]string{
		state.Text("仅在内容变化时提交新帧。", "A new frame is submitted only when content changes."),
		state.Text("展开位由应用状态明确持有。", "The expanded state is owned explicitly by the application."),
		state.Text("标题声明为可聚焦按钮语义。", "Headers declare focusable button semantics."),
	}
	demo := &accordionDemo{faq: ui.AccordionState{Open: make([]bool, len(titles)), Multiple: true}}
	demo.items = []ui.AccordionItem{
		{Title: titles[0], Content: func() { ui.Text(answers[0]).Muted() }},
		{Title: titles[1], Content: func() { ui.Text(answers[1]).Muted() }},
		{Title: titles[2], Content: func() { ui.Text(answers[2]).Muted() }},
	}
	body := state.Text("ByteDance's core product, Toutiao ('Headlines'), is a content platform in China and around the world.", "ByteDance's core product, Toutiao ('Headlines'), is a content platform in China and around the world.")
	company := "Beijing Toutiao Technology Co., Ltd."
	paragraph := func() { ui.Paragraph(body, 4) }
	demo.panel = &ui.AccordionState{Open: []bool{true, true, false}, Style: ui.AccordionPanel, Multiple: true}
	demo.nested = &ui.AccordionState{Open: []bool{true, false}, Style: ui.AccordionPanel, Multiple: true}
	demo.noIcon = &ui.AccordionState{Open: []bool{true, true}, Style: ui.AccordionPanel, Multiple: true}
	demo.inner = &ui.AccordionState{Open: []bool{true, false}, Style: ui.AccordionPanel, Multiple: true}
	demo.panelItems = []ui.AccordionItem{
		{Title: company, Content: func() { ui.Text(company) }, Extra: state.Text("附加", "Extra")},
		{Title: "Introduce", Content: paragraph, Disabled: true},
		{Title: "The Underlying AI Technology", Content: paragraph},
	}
	demo.innerItems = []ui.AccordionItem{
		{Title: company, Content: func() { ui.Text(company) }},
		{Title: company, Content: func() { ui.Text(company) }},
	}
	demo.nestedItems = []ui.AccordionItem{
		{Title: company, Content: func() { ui.Accordion(demo.inner, demo.innerItems) }},
		{Title: company, Content: func() { ui.Text(company) }},
	}
	demo.noIconItems = []ui.AccordionItem{
		{Title: company, Content: func() { ui.Text(company) }, NoIcon: true},
		{Title: "Introduce", Content: paragraph, NoIcon: true},
	}
	accordionDemos[state] = demo
	return demo
}

var (
	accordionUI   = tree.Feature("accordion")
	accordionMode = tree.Sub(accordionUI, tree.Name("mode"))
)

var accordionModes = [7]string{"default", "disabled", "panel", "panel-borderless", "panel-icon-right", "panel-nested", "panel-no-icon"}

// accordionModeAt clamps the caller's mode index into the known examples.
func accordionModeAt(value int32) string {
	index := int(value)
	if index < 0 || index >= len(accordionModes) {
		return accordionModes[0]
	}
	return accordionModes[index]
}

func (state *State) paintAccordion(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintAccordionMode(canvas, theme, size, accordionModeAt(state.values[1]), true)
		return
	}
	state.paintAccordionMode(canvas, theme, size, state.exampleID, false)
}

// paintAccordionControls draws the mode buttons of the overview; the pressed
// button is the example the page shows.
func (state *State) paintAccordionControls() {
	labels := [7][2]string{
		{"常见问题", "FAQ"},
		{"禁用", "Disabled"},
		{"面板", "Panel"},
		{"简洁面板", "Borderless"},
		{"右侧图标", "Icon right"},
		{"嵌套", "Nested"},
		{"隐藏图标", "No icon"},
	}
	ui.Flow().Gap(6).Children(func() {
		for index, mode := range accordionModes {
			label := state.Text(labels[index][0], labels[index][1])
			button := ui.Button(label).Small().Hit(accordionMode.At(index), label)
			if accordionModeAt(state.values[1]) == mode {
				button = button.Secondary()
			} else {
				button = button.Ghost()
			}
			if button.Clicked() {
				state.values[1] = int32(index)
			}
		}
	})
}

// paintAccordionMode paints one accordion example, and the mode buttons when
// withControls is set.
func (state *State) paintAccordionMode(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, mode string, withControls bool) {
	demo := accordionDemoFor(state)
	for index := range demo.faq.Open {
		demo.faq.Open[index] = state.flags&(1<<index) != 0
	}
	panelMode := len(mode) >= 5 && mode[:5] == "panel"
	title := state.Text("Accordion · 常见问题", "Accordion · Common questions")
	if panelMode {
		title = state.Text("Accordion · 面板", "Accordion · Panel")
	}
	state.drawPage(canvas, theme, size, 640, title, func() {
		if withControls {
			state.paintAccordionControls()
			mode = accordionModeAt(state.values[1])
			panelMode = len(mode) >= 5 && mode[:5] == "panel"
		}
		if panelMode {
			panel, items := demo.panel, demo.panelItems
			switch mode {
			case "panel-nested":
				panel, items = demo.nested, demo.nestedItems
			case "panel-no-icon":
				panel, items = demo.noIcon, demo.noIconItems
			}
			panel.Borderless = mode == "panel-borderless"
			panel.IconRight = mode == "panel-icon-right"
			ui.Accordion(panel, items)
			return
		}
		demo.faq.Disabled = mode == "disabled"
		ui.Accordion(&demo.faq, demo.items)
	})
	if !panelMode {
		var flags uint64
		for index, open := range demo.faq.Open {
			if open {
				flags |= 1 << index
			}
		}
		state.flags = flags
	}
}
