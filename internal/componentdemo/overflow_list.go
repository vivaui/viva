package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/overflowlist"
)

var overflowListComponent = Component{
	ID: "overflow-list", Title: "Overflow List", Category: "Layout", Summary: "折叠列表：工具栏放不下时，末尾的操作自动收进「更多」菜单。",
	Source: "ui/overflowlist/overflowlist.go", paint: (*State).paintOverflowList,
	Examples: []Example{
		{ID: "default", Title: "随宽度折叠", Description: "同一组操作放在三种宽度里：放得下的留在行内，放不下的从末尾起进「更多」菜单，禁用状态保持；Min 保证至少留几个。", Snippet: `m.tools = overflowlist.New()
m.tools.View("Actions", overflowlist.Spec{Items: m.actions}).FillWidth()
if i, ok := m.tools.Clicked(); ok {
    m.run(m.actions[i])
}`, PageSnippet: `m.tools = overflowlist.New()
m.tools.View("Actions", overflowlist.Spec{Items: m.actions}).FillWidth()
if i, ok := m.tools.Clicked(); ok {
    m.run(m.actions[i])
}`, PageSnippetZh: `m.tools = overflowlist.New()
m.tools.View("Actions", overflowlist.Spec{Items: m.actions}).FillWidth()
if i, ok := m.tools.Clicked(); ok {
    m.run(m.actions[i])
}`},
		{ID: "overview", Title: "总览", Description: "宽度不足时折叠进更多菜单的操作列表。", Height: 168},
	},
}

type overflowListDemo struct {
	rows  [3]*overflowlist.OverflowList
	items []overflowlist.Item
}

var overflowListDemos = map[*State]*overflowListDemo{}

func overflowListDemoFor(state *State) *overflowListDemo {
	if demo := overflowListDemos[state]; demo != nil {
		return demo
	}
	demo := &overflowListDemo{rows: [3]*overflowlist.OverflowList{overflowlist.New(), overflowlist.New(), overflowlist.New()}}
	icons := [...]gfx.Icon{uploadIcon, filePlusIcon, folderPlusIcon, refreshIcon, starIcon, downloadIcon, trashIcon}
	for i, name := range [...]string{"Upload", "New file", "New folder", "Refresh", "Follow", "Download", "Delete"} {
		demo.items = append(demo.items, overflowlist.Item{Label: name, Icon: icons[i], Disabled: name == "Delete"})
	}
	overflowListDemos[state] = demo
	return demo
}

func (state *State) paintOverflowList(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := overflowListDemoFor(state)
	state.drawPage(canvas, theme, size, 440, state.Text("Overflow List · 折叠列表", "Overflow List"), func() {
		ui.Column().Gap(14).Children(func() {
			for i, width := range [3]float32{340, 220, 130} {
				ui.KeyInt(i)
				demo.rows[i].View(state.Text("操作", "Actions"), overflowlist.Spec{Items: demo.items, MoreLabel: state.Text("更多", "More")}).Width(width)
			}
		})
	})
}
