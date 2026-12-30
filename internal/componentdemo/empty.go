package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/empty"
)

var emptyComponent = Component{
	ID: "empty", Title: "Empty", Category: "Feedback", Summary: "无数据时的居中图形、标题与说明。",
	PageSource: "ui/empty/empty.go", paint: (*State).paintEmpty,
	Examples: []Example{
		{ID: "default", Title: "无项目", Description: "图标直接绘制在标题上方，下方留出放按钮的内容区。", Snippet: `data := components.EmptyData{
    Icon: icon, Title: "No projects yet",
    Description: "Create a project to get started.", ContentHeight: 32,
}
content := components.Empty(canvas, theme, bounds, data)
components.BeginButton(canvas, theme, tree.ID(page, "create"), gfx.Rect{Height: content.Height}).
    SizeToFit("Create project").CenterIn(content).Default("Create project")`, PageSnippet: `empty.View(empty.Spec{
    Icon:        m.folderIcon,
    Title:       "No projects yet",
    Description: "Create a project to get started.",
}, func() {
    ui.Button("Create project")
}).Fill()`, PageSnippetZh: `empty.View(empty.Spec{
    Icon:        m.folderIcon,
    Title:       "No projects yet",
    Description: "Create a project to get started.",
}, func() {
    ui.Button("Create project")
}).Fill()`},
		{ID: "icon", Title: "图标容器", Description: "Boxed 把图标放进弱化的圆角方块。", Snippet: `data := components.EmptyData{
    Media: components.EmptyMediaIcon, Icon: icon,
    Title: "No projects yet", Description: "Create a project to get started.",
    ContentHeight: 32,
}
content := components.Empty(canvas, theme, bounds, data)
components.BeginButton(canvas, theme, tree.ID(page, "create"), gfx.Rect{Height: content.Height}).
    SizeToFit("Create project").CenterIn(content).Default("Create project")`, PageSnippet: `empty.View(empty.Spec{
    Icon:        m.folderIcon,
    Boxed:       true,
    Title:       "No projects yet",
    Description: "Create a project to get started.",
}, func() {
    ui.Button("Create project")
}).Fill()`, PageSnippetZh: `empty.View(empty.Spec{
    Icon:        m.folderIcon,
    Boxed:       true,
    Title:       "No projects yet",
    Description: "Create a project to get started.",
}, func() {
    ui.Button("Create project")
}).Fill()`},
		{ID: "overview", Title: "总览", Description: "图标与图标容器两种空状态在一个窗口里。", Height: 460},
	},
}

// emptyDemo keeps the closure the state calls for its actions, made once.
type emptyDemo struct {
	actions func()
}

func emptyDemoFor(state *State) *emptyDemo {
	if demo := state.models().empty; demo != nil {
		return demo
	}
	demo := &emptyDemo{}
	demo.actions = func() { ui.Button(state.Text("创建项目", "Create project")) }
	state.models().empty = demo
	return demo
}

func (state *State) paintEmpty(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := emptyDemoFor(state)
	if state.exampleID == "overview" {
		state.paintEmptyOverview(canvas, theme, size, demo)
		return
	}
	spec := empty.Spec{
		Icon: folderIcon, Boxed: state.exampleID == "icon",
		Title:       state.Text("还没有项目", "No projects yet"),
		Description: state.Text("创建一个项目即可开始。", "Create a project to get started."),
	}
	state.drawStage(canvas, theme, size, func() {
		empty.View(spec, demo.actions).Fill()
	})
}

// paintEmptyOverview draws the plain and the boxed empty state in one window.
func (state *State) paintEmptyOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, demo *emptyDemo) {
	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}
	title := state.Text("还没有项目", "No projects yet")
	description := state.Text("创建一个项目即可开始。", "Create a project to get started.")
	state.drawPage(canvas, theme, size, 560, state.Text("Empty · 空状态", "Empty · Empty state"), func() {
		section(state.Text("默认", "Plain"))
		empty.View(empty.Spec{Icon: folderIcon, Title: title, Description: description}, demo.actions).FillWidth()
		section(state.Text("图标容器", "Boxed icon"))
		empty.View(empty.Spec{Icon: folderIcon, Boxed: true, Title: title, Description: description}, demo.actions).FillWidth()
	})
}
