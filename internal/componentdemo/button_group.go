package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/buttongroup"
)

var buttonGroupComponent = Component{
	ID: "button-group", Title: "Button Group", Category: "Basic", Summary: "共享边框的水平或垂直相关操作。",
	paint: (*State).paintButtonGroup, initialize: (*State).initializeButtonGroup,
	Examples: []Example{
		{ID: "horizontal", Title: "文本对齐", Description: "三个相关动作组成一个水平控件。", Snippet: `options := []components.ButtonGroupOption{
    {ID: tree.ID(page, "left"), Label: "Left", Variant: components.ButtonDefault},
    {ID: tree.ID(page, "center"), Label: "Center", Variant: components.ButtonDefault},
    {ID: tree.ID(page, "right"), Label: "Right", Variant: components.ButtonDefault},
}
group := components.BeginButtonGroup(canvas, theme, bounds, options)
if id, ok := group.Paint().Clicked(); ok {
    align = id
}`, Height: 170, PageSnippet: `// m.buttonGroup is a buttongroup.Group; m.align is the chosen index.
group := m.buttonGroup
group.Reset().
    Item(ui.ID(), "Left").Outline().
    Item(ui.ID(), "Center").Outline().
    Item(ui.ID(), "Right").Outline().
    Selected(m.align).
    OnClick(m.selectAlignment)
group.View("Text alignment").FillWidth()
ui.Textf("Current: %s", m.alignName).
    FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()`, PageSnippetZh: `// m.buttonGroup 是 buttongroup.Group；m.align 是选中项下标。
group := m.buttonGroup
group.Reset().
    Item(ui.ID(), "左对齐").Outline().
    Item(ui.ID(), "居中").Outline().
    Item(ui.ID(), "右对齐").Outline().
    Selected(m.align).
    OnClick(m.selectAlignment)
group.View("文本对齐").FillWidth()
ui.Textf("当前：%s", m.alignName).
    FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()`},
		{ID: "vertical", Title: "垂直操作", Description: "窄区域中使用相同选项垂直排列。", Snippet: `options := []components.ButtonGroupOption{
    {ID: tree.ID(page, "left"), Label: "Left", Variant: components.ButtonDefault},
    {ID: tree.ID(page, "center"), Label: "Center", Variant: components.ButtonDefault},
    {ID: tree.ID(page, "right"), Label: "Right", Variant: components.ButtonDefault},
}
group := components.BeginButtonGroup(canvas, theme, bounds, options).Vertical()
if id, ok := group.Paint().Clicked(); ok {
    align = id
}`, Height: 230, PageSnippet: `// m.buttonGroup is a buttongroup.Group; m.align is the chosen index.
group := m.buttonGroup
group.Reset().
    Vertical().
    Item(ui.ID(), "Left").Outline().
    Item(ui.ID(), "Center").Outline().
    Item(ui.ID(), "Right").Outline().
    Selected(m.align).
    OnClick(m.selectAlignment)
group.View("Text alignment").Width(160)
ui.Textf("Current: %s", m.alignName).
    FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()`, PageSnippetZh: `// m.buttonGroup 是 buttongroup.Group；m.align 是选中项下标。
group := m.buttonGroup
group.Reset().
    Vertical().
    Item(ui.ID(), "左对齐").Outline().
    Item(ui.ID(), "居中").Outline().
    Item(ui.ID(), "右对齐").Outline().
    Selected(m.align).
    OnClick(m.selectAlignment)
group.View("文本对齐").Width(160)
ui.Textf("当前：%s", m.alignName).
    FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()`},
		{ID: "disabled", Title: "禁用组合", Description: "整体禁用仍保留每个动作的语义。", Snippet: `options := []components.ButtonGroupOption{
    {ID: tree.ID(page, "left"), Label: "Left", Variant: components.ButtonDefault},
    {ID: tree.ID(page, "center"), Label: "Center", Variant: components.ButtonDefault},
    {ID: tree.ID(page, "right"), Label: "Right", Variant: components.ButtonDefault},
}
components.BeginButtonGroup(canvas, theme, bounds, options).Disabled().Paint()`, Height: 170, PageSnippet: `// m.buttonGroup is a buttongroup.Group.
group := m.buttonGroup
group.Reset().
    Disabled().
    Item(ui.ID(), "Left").Outline().
    Item(ui.ID(), "Center").Outline().
    Item(ui.ID(), "Right").Outline()
group.View("Text alignment").FillWidth()
ui.Text("The whole group is disabled.").
    FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()`, PageSnippetZh: `// m.buttonGroup 是 buttongroup.Group。
group := m.buttonGroup
group.Reset().
    Disabled().
    Item(ui.ID(), "左对齐").Outline().
    Item(ui.ID(), "居中").Outline().
    Item(ui.ID(), "右对齐").Outline()
group.View("文本对齐").FillWidth()
ui.Text("整个操作组已禁用。").
    FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()`},
		{ID: "variants", Title: "混合变体", Description: "描边、危险与链接动作沿用各自 Button 变体的配色。", Snippet: `options := []components.ButtonGroupOption{
    {ID: tree.ID(page, "save"), Label: "Save", Variant: components.ButtonDefault},
    {ID: tree.ID(page, "delete"), Label: "Delete", Variant: components.ButtonDanger, Outline: true},
    {ID: tree.ID(page, "help"), Label: "Help", Variant: components.ButtonLink},
}
group := components.BeginButtonGroup(canvas, theme, bounds, options)
if id, ok := group.Paint().Clicked(); ok {
    action = id
}`, Height: 170, PageSnippet: `// m.buttonGroup is a buttongroup.Group; m.selectAction reports the click.
group := m.buttonGroup
group.Reset().
    Item(ui.ID(), "Save").Outline().
    Item(ui.ID(), "Delete").DangerOutline().
    Item(ui.ID(), "Help").Link().
    OnClick(m.selectAction)
group.View("Actions").FillWidth()
ui.Textf("Current: %s", m.actionName).
    FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()`, PageSnippetZh: `// m.buttonGroup 是 buttongroup.Group；m.selectAction 处理点击。
group := m.buttonGroup
group.Reset().
    Item(ui.ID(), "保存").Outline().
    Item(ui.ID(), "删除").DangerOutline().
    Item(ui.ID(), "帮助").Link().
    OnClick(m.selectAction)
group.View("操作").FillWidth()
ui.Textf("当前：%s", m.actionName).
    FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()`},
		{ID: "overview", Title: "总览", Description: "水平、纵向、禁用与混合变体组在一个窗口里。", Height: 364},
	},
}

var (
	buttonGroupUI = tree.Feature("button-group")
	// buttonGroupItem's item i is the i-th action of the group.
	buttonGroupItem = tree.Sub(buttonGroupUI, tree.Name("item"))
)

func (state *State) initializeButtonGroup() {
	state.buttonGroup = buttongroup.New()
	state.buttonGroup.OnClick(state.selectButtonGroup)
}

func (state *State) selectButtonGroup(index int, _ gfx.ID) {
	state.values[0] = int32(index)
}

func (state *State) paintButtonGroup(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	if state.exampleID == "overview" {
		state.paintButtonGroupOverview(canvas, theme, size)
		return
	}
	vertical := state.exampleID == "vertical"
	disabled := state.exampleID == "disabled"
	variants := state.exampleID == "variants"
	labels := [3]string{
		state.Text("左对齐", "Left"),
		state.Text("居中", "Center"),
		state.Text("右对齐", "Right"),
	}
	captions := [3]string{
		state.Text("当前：左对齐", "Current: Left"),
		state.Text("当前：居中", "Current: Center"),
		state.Text("当前：右对齐", "Current: Right"),
	}
	if variants {
		labels = [3]string{state.Text("保存", "Save"), state.Text("删除", "Delete"), state.Text("帮助", "Help")}
		captions = [3]string{
			state.Text("当前：保存", "Current: Save"),
			state.Text("当前：删除", "Current: Delete"),
			state.Text("当前：帮助", "Current: Help"),
		}
	}
	caption := captions[state.values[0]]
	if disabled {
		caption = state.Text("整个操作组已禁用。", "The whole group is disabled.")
	}
	state.drawPage(canvas, theme, size, 360, state.Text("Button Group · 对齐方式", "Button Group · Alignment"), func() {
		group := state.buttonGroup
		if group == nil {
			state.initializeButtonGroup()
			group = state.buttonGroup
		}
		group.Reset()
		if vertical {
			group.Vertical()
		}
		if disabled {
			group.Disabled()
		}
		for index := range labels {
			group.Item(buttonGroupItem.At(index), labels[index])
			switch {
			case variants && index == 1:
				group.DangerOutline()
			case variants && index == 2:
				group.Link()
			default:
				group.Outline()
			}
		}
		if !variants && !disabled {
			group.Selected(int(state.values[0]))
		}
		view := group.View(state.Text("文本对齐", "Text alignment")).FillWidth()
		if vertical {
			view.Width(180)
		}
		ui.Text(caption).FontSize(theme.Metrics.FontSizeS).Muted()
	})
}

type buttonGroupSection int

const (
	buttonGroupHorizontal buttonGroupSection = iota
	buttonGroupVerticalSection
	buttonGroupDisabledSection
	buttonGroupVariantsSection
)

// buttonGroupOverviewDemo is one live group of the overview window: the shared
// State keeps a single group, so the sections each get their own beside it.
type buttonGroupOverviewDemo struct {
	group    buttongroup.Group
	section  buttonGroupSection
	selected int
	base     int
}

var buttonGroupOverviews = map[*State][]*buttonGroupOverviewDemo{}

func buttonGroupOverviewFor(state *State) []*buttonGroupOverviewDemo {
	if demos, ok := buttonGroupOverviews[state]; ok {
		return demos
	}
	sections := []buttonGroupSection{buttonGroupHorizontal, buttonGroupVerticalSection, buttonGroupDisabledSection, buttonGroupVariantsSection}
	demos := make([]*buttonGroupOverviewDemo, len(sections))
	for index, section := range sections {
		demo := &buttonGroupOverviewDemo{section: section, base: index * 3}
		demo.group.OnClick(func(item int, _ gfx.ID) { demo.selected = item })
		demos[index] = demo
	}
	buttonGroupOverviews[state] = demos
	return demos
}

// paintButtonGroupOverview draws every Button Group section in one window.
func (state *State) paintButtonGroupOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demos := buttonGroupOverviewFor(state)
	state.drawPage(canvas, theme, size, 420, state.Text("Button Group · 对齐方式", "Button Group · Alignment"), func() {
		for _, demo := range demos {
			labels, title := buttonGroupSectionLabels(state, demo.section)
			demo.group.Reset()
			switch demo.section {
			case buttonGroupVerticalSection:
				demo.group.Vertical()
			case buttonGroupDisabledSection:
				demo.group.Disabled()
			}
			for item := range labels {
				demo.group.Item(buttonGroupItem.At(demo.base+item), labels[item])
				switch {
				case demo.section == buttonGroupVariantsSection && item == 1:
					demo.group.DangerOutline()
				case demo.section == buttonGroupVariantsSection && item == 2:
					demo.group.Link()
				default:
					demo.group.Outline()
				}
			}
			if demo.section != buttonGroupDisabledSection && demo.section != buttonGroupVariantsSection {
				demo.group.Selected(demo.selected)
			}
			view := demo.group.View(title).FillWidth()
			if demo.section == buttonGroupVerticalSection {
				view.Width(180)
			}
			captions := buttonGroupSectionCaptions(state, demo.section)
			ui.Text(captions[demo.selected]).FontSize(theme.Metrics.FontSizeS).Muted()
		}
	})
}

func buttonGroupSectionLabels(state *State, section buttonGroupSection) ([3]string, string) {
	if section == buttonGroupVariantsSection {
		return [3]string{state.Text("保存", "Save"), state.Text("删除", "Delete"), state.Text("帮助", "Help")},
			state.Text("混合变体", "Mixed variants")
	}
	return [3]string{state.Text("左对齐", "Left"), state.Text("居中", "Center"), state.Text("右对齐", "Right")},
		state.Text("文本对齐", "Text alignment")
}

func buttonGroupSectionCaptions(state *State, section buttonGroupSection) [3]string {
	if section == buttonGroupDisabledSection {
		text := state.Text("整个操作组已禁用。", "The whole group is disabled.")
		return [3]string{text, text, text}
	}
	if section == buttonGroupVariantsSection {
		return [3]string{
			state.Text("当前：保存", "Current: Save"),
			state.Text("当前：删除", "Current: Delete"),
			state.Text("当前：帮助", "Current: Help"),
		}
	}
	return [3]string{
		state.Text("当前：左对齐", "Current: Left"),
		state.Text("当前：居中", "Current: Center"),
		state.Text("当前：右对齐", "Current: Right"),
	}
}
