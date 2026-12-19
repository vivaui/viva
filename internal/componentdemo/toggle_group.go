package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui/togglegroup"
)

var toggleGroupComponent = Component{
	ID: "toggle-group", Title: "Toggle Group", Category: "Basic", Summary: "支持单选或多选的稳定按钮组。",
	paint: (*State).paintToggleGroup, key: (*State).keyToggleGroup, initialize: (*State).initializeToggleGroup,
	Examples: []Example{
		{ID: "single", Title: "文本对齐", Description: "一个调用方持有的单选按钮组。", Snippet: `items := tree.Sub(page, tree.Name("item"))
options := []components.ToggleGroupOption{
    {ID: items.At(0), Label: "Left", Active: selected == 0},
    {ID: items.At(1), Label: "Center", Active: selected == 1},
    {ID: items.At(2), Label: "Right", Active: selected == 2},
}
group := components.BeginToggleGroup(canvas, theme, bounds, options).Outline().Spacing(0)
if id, ok := group.Paint().Clicked(); ok {
    selected, _ = id.In(items)
}`, PageSnippet: `group := m.toggleGroup
group.Items("Left", "Center", "Right").
    Single(&m.alignment).Outline().SizeToFit()
group.View("Text alignment")`, PageSnippetZh: `group := m.toggleGroup
group.Items("左对齐", "居中", "右对齐").
    Single(&m.alignment).Outline().SizeToFit()
group.View("文本对齐")`},
		{ID: "multiple", Title: "文本样式", Description: "每个选项独立切换的多选按钮组。", Snippet: `items := tree.Sub(page, tree.Name("item"))
options := []components.ToggleGroupOption{
    {ID: items.At(0), Label: "Bold", Active: flags&1 != 0},
    {ID: items.At(1), Label: "Italic", Active: flags&2 != 0},
    {ID: items.At(2), Label: "Underline", Active: flags&4 != 0},
}
group := components.BeginToggleGroup(canvas, theme, bounds, options).Outline()
group = group.Spacing(0).SizeToFit()
if id, ok := group.Paint().Clicked(); ok {
    index, _ := id.In(items)
    flags ^= 1 << index
}`, PageSnippet: `group := m.toggleGroup
group.Items("Bold", "Italic", "Underline").
    Multiple(m.styles[:]).Outline().SizeToFit()
group.View("Text styles")`, PageSnippetZh: `group := m.toggleGroup
group.Items("粗体", "斜体", "下划线").
    Multiple(m.styles[:]).Outline().SizeToFit()
group.View("文本样式")`},
		{ID: "vertical", Title: "纵向与禁用", Description: "纵向描边组，包含一个禁用选项。", Snippet: `items := tree.Sub(page, tree.Name("item"))
options := []components.ToggleGroupOption{
    {ID: items.At(0), Label: "Left", Active: selected == 0},
    {ID: items.At(1), Label: "Center", Active: selected == 1},
    {ID: items.At(2), Label: "Right", Disabled: true},
}
group := components.BeginToggleGroup(canvas, theme, bounds, options).Vertical()
group = group.Outline().Spacing(1)
if id, ok := group.Paint().Clicked(); ok {
    selected, _ = id.In(items)
}`, PageSnippet: `group := m.toggleGroup
group.Items("Left", "Center", "Right").
    Single(&m.alignment).Disable(2).Vertical().Outline()
group.View("Text alignment").Width(168)`, PageSnippetZh: `group := m.toggleGroup
group.Items("左对齐", "居中", "右对齐").
    Single(&m.alignment).Disable(2).Vertical().Outline()
group.View("文本对齐").Width(168)`},
		{ID: "overview", Title: "总览", Description: "单选、多选与纵向禁用组在一个窗口里。", Height: 216},
	},
}

var (
	toggleGroupUI = tree.Feature("toggle-group")
	// toggleGroupItem's item i is the i-th button of a group; an overview keeps
	// one group per section, so each section's ids start after the previous one.
	toggleGroupItem = tree.Sub(toggleGroupUI, tree.Name("item"))
)

type toggleGroupKind int

const (
	toggleGroupSingle toggleGroupKind = iota
	toggleGroupMultiple
	toggleGroupVertical
)

// toggleGroupDemos keeps each State's configured page controls: one demo per
// example, or one per section for the overview. The groups live beside the State
// rather than in it because State must stay comparable.
var toggleGroupDemos = map[*State][]*toggleGroupDemo{}

type toggleGroupDemo struct {
	state    *State
	kind     toggleGroupKind
	group    togglegroup.Group
	selected int
	active   [3]bool
	base     int
}

func toggleGroupKinds(exampleID string) []toggleGroupKind {
	switch exampleID {
	case "overview":
		return []toggleGroupKind{toggleGroupSingle, toggleGroupMultiple, toggleGroupVertical}
	case "multiple":
		return []toggleGroupKind{toggleGroupMultiple}
	case "vertical":
		return []toggleGroupKind{toggleGroupVertical}
	default:
		return []toggleGroupKind{toggleGroupSingle}
	}
}

func toggleGroupDemosFor(state *State) []*toggleGroupDemo {
	if demos, ok := toggleGroupDemos[state]; ok {
		return demos
	}
	kinds := toggleGroupKinds(state.exampleID)
	demos := make([]*toggleGroupDemo, len(kinds))
	for index, kind := range kinds {
		demo := &toggleGroupDemo{state: state, kind: kind, base: index * 3}
		labels := toggleGroupLabels(state, kind)
		demo.group.Items(labels[:]...).Outline()
		switch kind {
		case toggleGroupMultiple:
			demo.active[0] = true
			demo.group.Multiple(demo.active[:]).SizeToFit()
		case toggleGroupVertical:
			demo.group.Single(&demo.selected).Vertical().Disable(2)
		default:
			demo.group.Single(&demo.selected).SizeToFit()
		}
		demo.group.OnChange(demo.changed)
		for item := range labels {
			demo.group.ItemID(item, toggleGroupItem.At(demo.base+item))
		}
		demos[index] = demo
	}
	toggleGroupDemos[state] = demos
	return demos
}

func (demo *toggleGroupDemo) changed(index int, active bool) {
	if demo.kind == toggleGroupMultiple {
		demo.active[index] = active
	}
	// A single-demo example keeps its selection in the State's bit set, as the
	// tests and the caller-owned model expect; the overview keeps each section's
	// selection in its own demo.
	if len(toggleGroupDemos[demo.state]) != 1 {
		return
	}
	bit := uint64(1) << index
	if demo.kind == toggleGroupMultiple {
		if active {
			demo.state.flags |= bit
		} else {
			demo.state.flags &^= bit
		}
		return
	}
	demo.state.flags = bit
}

func toggleGroupLabels(state *State, kind toggleGroupKind) [3]string {
	if kind == toggleGroupMultiple {
		return [3]string{
			state.Text("粗体", "Bold"),
			state.Text("斜体", "Italic"),
			state.Text("下划线", "Underline"),
		}
	}
	return [3]string{
		state.Text("左对齐", "Left"),
		state.Text("居中", "Center"),
		state.Text("右对齐", "Right"),
	}
}

func (state *State) initializeToggleGroup() {
	state.flags = 1
	toggleGroupDemosFor(state)
}

func (state *State) keyToggleGroup(event gfx.KeyEvent) gfx.EventResult {
	for _, demo := range toggleGroupDemos[state] {
		if result := demo.group.Key(event); result.Handled {
			return result
		}
	}
	return gfx.EventResult{}
}

func (state *State) paintToggleGroup(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demos := toggleGroupDemosFor(state)
	state.drawPage(canvas, theme, size, 500, state.Text("Toggle Group · 显式选择", "Toggle Group · Explicit selection"), func() {
		for _, demo := range demos {
			label, text := toggleGroupCopy(state, demo.kind)
			view := demo.group.View(label)
			if demo.kind == toggleGroupVertical {
				view.Width(168)
			}
			caption(text)
		}
	})
}

func toggleGroupCopy(state *State, kind toggleGroupKind) (label, text string) {
	switch kind {
	case toggleGroupMultiple:
		return state.Text("文本样式", "Text styles"),
			state.Text("多选模式由调用方独立翻转每个选择位。", "Multiple selection: the caller flips each bit independently.")
	case toggleGroupVertical:
		return state.Text("文本对齐", "Text alignment"),
			state.Text("第三项禁用；上下方向键会自动跳过。", "The third item is disabled; arrow keys skip it.")
	default:
		return state.Text("文本对齐", "Text alignment"),
			state.Text("单选模式由调用方在点击时替换选择位。", "Single selection: the caller replaces the selected bit on click.")
	}
}
