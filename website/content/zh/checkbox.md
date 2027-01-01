---
title: 复选框
description: 由调用方保存的选择，可以单独使用，也可以成组出现。
---

复选框是一个明确、可以反复修改的选择。值由调用方保存，控件只负责画出来并报告点击。选项彼此独立时用它；必须恰好选中一个时用单选组。

要自己绘制复选框，使用 [`ui.CheckboxBase`](../../docs/custom-components/#定制其他控件)。

## 单项

一句同意或一个独立偏好，一个复选框就够了。

```go
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.terms, "").Hit(ui.ID(), "接受使用条款")
    ui.Text("接受使用条款").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
```

## 多项

彼此独立的选择各存各的值，不放进一个组里。每一行读写自己的状态位。

```go
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.lineNumbers, "").Hit(ui.ID(), "显示行号")
    ui.Text("显示行号").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.formatOnSave, "").Hit(ui.ID(), "保存时格式化")
    ui.Text("保存时格式化").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
```

## 校验与禁用

`Invalid` 标出仍未勾选的必选项，提示文字放在控件旁边。`Disabled` 保留值、阻止修改，勾选与否都一样。

```go
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.required, "").Hit(ui.ID(), "必选：接受使用条款").
        Invalid(!m.required)
    ui.Text("必选：接受使用条款").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
ui.Row().Gap(12).Items(ui.Center).Children(func() {
    ui.Checkbox(&m.disabledOff, "").Hit(ui.ID(), "禁用 · 未选择").Disabled(true)
    ui.Text("禁用 · 未选择").FontSize(ui.PageTheme().Metrics.FontSizeM)
})
```
