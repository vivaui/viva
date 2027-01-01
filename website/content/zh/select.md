---
title: 选择器
description: 原生选择菜单，选中值与开合状态都由应用持有。
---

选择器从短列表里选一个值。触发器显示当前值，菜单浮在页面之上。选中值和开合状态都归调用方所有，所以页面可以恢复上次选择，也可以在离开时收起菜单。

要自己绘制触发器和选项列表，使用 [`ui.SelectBase`](../../docs/custom-components/#定制其他控件)。

## 选择值

传入调用方字符串的指针和候选列表。标签留在触发器上方，未选择时显示占位文字。

```go
var renderer string
ui.Select(&renderer, []string{"Metal", "Direct3D", "Vulkan"}, nil).
    Label("Renderer").Placeholder("Select a backend")
```

需要固定宽度时给控件加上限；否则它会填满所在的行。

```go
ui.Select(&renderer, []string{"Metal", "Direct3D", "Vulkan"}, nil).
    Label("Renderer").FillWidth().MaxWidth(280)
```

## 校验

`Invalid` 标出仍缺失的必选值。标记在控件上而不是说明文字上，状态由触发器本身承载。

```go
ui.Select(&m.backend, backends, nil).
    Label("Renderer").Placeholder("Select a backend").
    Invalid(m.backend == "")
```

## 禁用

禁用的选择器保留标签和当前值，但无法展开。`Small` 适合行高本来就更紧的设置行。

```go
ui.Select(&m.unavailable, backends, nil).
    Label("Unavailable").Placeholder("Backend unavailable").
    Disabled(true).Small()
```
