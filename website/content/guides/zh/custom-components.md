---
title: 自定义组件
summary: 自定控件外观，复用 Viva 的键盘、指针与无障碍行为。
order: 11
group: guides
---

## 选择定制方式

- 要统一调整页面的配色或控件密度，用 `ui.PageConfig.Theme` 设置[主题](../theming/)。
- 要调整单个现成控件，用它的变体或 `Radius`、`FontSize` 等选项。要统一替换页面上一类现成控件的绘制方式，用 `ui.PageConfig.Styles`。
- 要自己设计外观，用 `ui.*Base`。你负责控件的背景、内容和各状态的外观，Viva 提供交互与无障碍语义。

## 用 `ui.ButtonBase` 做一个按钮

把无障碍名称传给 `ui.ButtonBase`，再把可见文字作为子元素。用 `Focus` 画出键盘焦点环。鼠标点击、Enter 和空格都通过 `Clicked()` 触发同一个操作。

<!-- example: customcomponents/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	count int
}

func (m *model) page() {
	theme := ui.PageTheme()
	ui.Column().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		button := ui.ButtonBase("Add one").
			Height(theme.Metrics.ControlHeight).PadX(14).Radius(gfx.RadiusFull).
			Background(theme.Card).Border(1, theme.Border).
			Hover(ui.Look{}.Background(theme.Hover)).
			Pressed(ui.Look{}.Background(theme.Secondary)).
			Focus(ui.Look{}.Ring(2, theme.Ring)).
			Children(func() { ui.Text("Add one").Color(theme.CardForeground) })
		if button.Clicked() {
			m.count++
		}
		ui.Textf("Count: %d", m.count)
	})
}

func main() {
	m := &model{}
	window := app.Config{Title: "Custom button", Width: 320, Height: 180}
	if err := desktop.Run(window, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

在 Viva 仓库根目录运行 `go run ./examples/guides/customcomponents`。按 Tab 把焦点移到 **Add one**，再按 Enter 或空格，计数就会增加。

## 定制其他控件

- [`ui.CheckboxBase`](../../ui/checkbox/) 和 [`ui.SwitchBase`](../../ui/switch/) 绑定一个布尔值。用控件的状态绘制勾号或开关滑块。
- [`ui.SliderBase`](../../ui/slider/) 绑定 `SliderState`。用 `Fraction()` 确定滑块在轨道上的位置。
- [`ui.SelectBase`](../../ui/select/) 负责打开列表、用键盘切换选项和提交选中值。用 `Draw` 绘制触发器，列表打开后用 `Popup()` 返回的元素的 `Draw` 绘制列表。在选择器上调用 `Part(i)` 可取得第 `i` 项的矩形。

需要同时定义输入行为和绘制方式时，用 [`ui.Control`](../declarative-layout/) 配合 `ui.Handlers`。
