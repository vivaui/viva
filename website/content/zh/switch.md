---
title: 开关
description: 受控的设置项，状态过渡有明确边界。
---

开关改变一个立即生效的设置；值由调用方保存，过渡由运行器的帧时钟驱动。它适合「从现在起一直开着」，而「把这一项包含在即将提交的内容里」应该用复选框。

要自己绘制开关的轨道和滑块，使用 [`ui.SwitchBase`](../../docs/custom-components/#定制其他控件)。

## 受控

值就是页面持有的普通 bool，点击翻转它，别的路径不改变它。

```go
ui.Switch(&m.notifications, "桌面通知")
```

## 尺寸

`Small` 用在行高已经很紧的工具栏和设置列表里；不指定尺寸就是默认大小。

```go
ui.Row().Gap(12).Children(func() {
    ui.Switch(&m.normal, "默认尺寸")
    ui.Switch(&m.compact, "紧凑尺寸").Small()
})
```

## 启用与禁用

禁用的开关保留开/关状态，设置仍然读得出来，但不能改变。

```go
notifications, off, on := false, false, true
ui.Switch(&notifications, "桌面通知")
ui.Switch(&off, "禁用 · 关闭").Disabled(true)
ui.Switch(&on, "禁用 · 开启").Disabled(true)
```

## 形状、文字与图标

滑块默认是圆形。`SwitchType` 可以换成圆角方形或线形，`SwitchText` 在轨道里写文字，`SwitchIcons` 在滑块上放标记。

```go
ui.Switch(&m.round, "圆角方形").SwitchType(ui.SwitchTypeRound)
ui.Switch(&m.line, "线形").SwitchType(ui.SwitchTypeLine)
ui.Switch(&m.checked, "图标").SwitchIcons(checkIcon, crossIcon)
```
