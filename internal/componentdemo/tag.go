package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/tag"
)

var tagComponent = Component{
	ID: "tag", Title: "Tag", Category: "Data Display", Summary: "短标签：状态着色、描边、三种尺寸，可关闭，可作为开关。",
	Source: "ui/tag/tag.go", paint: (*State).paintTag,
	Examples: []Example{
		{ID: "default", Title: "状态与描边", Description: "默认、成功、警告、危险共用 ui.Status；Outlined 只画边框。", Snippet: `ui.KeyInt(0)
tag.View("default", tag.Spec{})
ui.KeyInt(1)
tag.View("success", tag.Spec{Status: ui.StatusSuccess})
ui.KeyInt(2)
tag.View("outlined", tag.Spec{Outlined: true})`, PageSnippet: `ui.KeyInt(0)
tag.View("default", tag.Spec{})
ui.KeyInt(1)
tag.View("success", tag.Spec{Status: ui.StatusSuccess})
ui.KeyInt(2)
tag.View("outlined", tag.Spec{Outlined: true})`, PageSnippetZh: `ui.KeyInt(0)
tag.View("default", tag.Spec{})
ui.KeyInt(1)
tag.View("success", tag.Spec{Status: ui.StatusSuccess})
ui.KeyInt(2)
tag.View("outlined", tag.Spec{Outlined: true})`},
		{ID: "interactive", Title: "可关闭与可勾选", Description: "点关闭按钮移除标签；可勾选的标签是开关，由页面保存选中状态。", Snippet: `for i, name := range m.tags {
    ui.Key(name)
    if tag.View(name, tag.Spec{Closable: true}).Closed {
        m.removeTag(i)
    }
}
result := tag.View("production", tag.Spec{Checkable: true, Checked: m.production})
if result.Toggled {
    m.production = !m.production
}`, PageSnippet: `for i, name := range m.tags {
    ui.Key(name)
    if tag.View(name, tag.Spec{Closable: true}).Closed {
        m.removeTag(i)
    }
}
result := tag.View("production", tag.Spec{Checkable: true, Checked: m.production})
if result.Toggled {
    m.production = !m.production
}`, PageSnippetZh: `for i, name := range m.tags {
    ui.Key(name)
    if tag.View(name, tag.Spec{Closable: true}).Closed {
        m.removeTag(i)
    }
}
result := tag.View("production", tag.Spec{Checkable: true, Checked: m.production})
if result.Toggled {
    m.production = !m.production
}`},
		{ID: "sizes", Title: "尺寸", Description: "Small、Default、Large 三档，图标与关闭按钮随之缩放。", Snippet: `tag.View("small", tag.Spec{Size: tag.Small, Closable: true})
tag.View("large", tag.Spec{Size: tag.Large, Closable: true})`, PageSnippet: `tag.View("small", tag.Spec{Size: tag.Small, Closable: true})
tag.View("large", tag.Spec{Size: tag.Large, Closable: true})`, PageSnippetZh: `tag.View("small", tag.Spec{Size: tag.Small, Closable: true})
tag.View("large", tag.Spec{Size: tag.Large, Closable: true})`},
		{ID: "overview", Title: "总览", Description: "状态、可关闭、可勾选与三种尺寸在一个窗口里。", Height: 284},
	},
}

type tagDemo struct {
	names      []string
	production bool
}

func tagDemoFor(state *State) *tagDemo {
	if demo := state.models().tag; demo != nil {
		return demo
	}
	demo := &tagDemo{names: []string{"build-01", "db-primary", "staging", "bastion"}, production: true}
	state.models().tag = demo
	return demo
}

func (state *State) paintTag(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := tagDemoFor(state)
	if state.exampleID == "overview" {
		state.paintTagOverview(canvas, theme, size, demo)
		return
	}
	state.drawPage(canvas, theme, size, 560, state.Text("Tag · 标签", "Tag"), func() {
		remove := state.Text("移除", "Remove")
		row := func(children func()) { ui.Row().Gap(8).Items(ui.Center).Children(children) }
		switch state.exampleID {
		case "interactive":
			row(func() {
				for i := 0; i < len(demo.names); i++ {
					ui.Key(demo.names[i])
					if tag.View(demo.names[i], tag.Spec{Closable: true, CloseLabel: remove}).Closed {
						demo.names = append(demo.names[:i], demo.names[i+1:]...)
						i--
					}
				}
				if len(demo.names) == 0 {
					ui.Text(state.Text("标签已全部移除", "Every tag was removed")).Muted()
				}
			})
			row(func() {
				ui.KeyInt(100)
				if tag.View(state.Text("生产环境", "production"), tag.Spec{Checkable: true, Checked: demo.production}).Toggled {
					demo.production = !demo.production
				}
			})
		case "sizes":
			row(func() {
				ui.KeyInt(0)
				tag.View("small", tag.Spec{Size: tag.Small, Closable: true, CloseLabel: remove})
				ui.KeyInt(1)
				tag.View("default", tag.Spec{Closable: true, CloseLabel: remove})
				ui.KeyInt(2)
				tag.View("large", tag.Spec{Size: tag.Large, Closable: true, CloseLabel: remove})
			})
		default:
			row(func() {
				ui.KeyInt(0)
				tag.View(state.Text("默认", "default"), tag.Spec{})
				ui.KeyInt(1)
				tag.View(state.Text("成功", "success"), tag.Spec{Status: ui.StatusSuccess})
				ui.KeyInt(2)
				tag.View(state.Text("警告", "warning"), tag.Spec{Status: ui.StatusWarning})
				ui.KeyInt(3)
				tag.View(state.Text("危险", "danger"), tag.Spec{Status: ui.StatusDanger})
			})
			row(func() {
				ui.KeyInt(4)
				tag.View(state.Text("描边", "outlined"), tag.Spec{Outlined: true})
				ui.KeyInt(5)
				tag.View(state.Text("成功描边", "success"), tag.Spec{Outlined: true, Status: ui.StatusSuccess})
			})
		}
	})
}

// paintTagOverview draws every Tag section in one window: the status colours,
// the closable and checkable tags, and the three sizes.
func (state *State) paintTagOverview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, demo *tagDemo) {
	remove := state.Text("移除", "Remove")
	section := func(title string) {
		ui.Text(title).FontSize(theme.Metrics.FontSizeS).Weight(gfx.WeightSemibold).Muted()
	}
	row := func(children func()) { ui.Row().Gap(8).Items(ui.Center).Children(children) }
	state.drawPage(canvas, theme, size, 560, state.Text("Tag · 标签", "Tag"), func() {
		section(state.Text("状态与描边", "Status and outline"))
		row(func() {
			ui.KeyInt(0)
			tag.View(state.Text("默认", "default"), tag.Spec{})
			ui.KeyInt(1)
			tag.View(state.Text("成功", "success"), tag.Spec{Status: ui.StatusSuccess})
			ui.KeyInt(2)
			tag.View(state.Text("警告", "warning"), tag.Spec{Status: ui.StatusWarning})
			ui.KeyInt(3)
			tag.View(state.Text("危险", "danger"), tag.Spec{Status: ui.StatusDanger})
		})
		row(func() {
			ui.KeyInt(4)
			tag.View(state.Text("描边", "outlined"), tag.Spec{Outlined: true})
			ui.KeyInt(5)
			tag.View(state.Text("成功描边", "success"), tag.Spec{Outlined: true, Status: ui.StatusSuccess})
		})

		section(state.Text("可关闭与可勾选", "Closable and checkable"))
		row(func() {
			for i := 0; i < len(demo.names); i++ {
				ui.Key(demo.names[i])
				if tag.View(demo.names[i], tag.Spec{Closable: true, CloseLabel: remove}).Closed {
					demo.names = append(demo.names[:i], demo.names[i+1:]...)
					i--
				}
			}
			if len(demo.names) == 0 {
				ui.Text(state.Text("标签已全部移除", "Every tag was removed")).Muted()
			}
		})
		row(func() {
			ui.KeyInt(100)
			if tag.View(state.Text("生产环境", "production"), tag.Spec{Checkable: true, Checked: demo.production}).Toggled {
				demo.production = !demo.production
			}
		})

		section(state.Text("尺寸", "Sizes"))
		row(func() {
			ui.KeyInt(200)
			tag.View("small", tag.Spec{Size: tag.Small, Closable: true, CloseLabel: remove})
			ui.KeyInt(201)
			tag.View("default", tag.Spec{Closable: true, CloseLabel: remove})
			ui.KeyInt(202)
			tag.View("large", tag.Spec{Size: tag.Large, Closable: true, CloseLabel: remove})
		})
	})
}
