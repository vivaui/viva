---
title: 按钮
description: 触发单个动作的控件，提供变体、修饰器、尺寸、图标与状态。
---

按钮是最主要的操作控件。先按动作的优先级选变体，再按表面需要叠加修饰器或尺寸。

要自己绘制按钮外观，可以从 [`ui.ButtonBase`](../../docs/custom-components/) 开始。

## 变体

`Default` 是表单或对话框底部的普通动作。`Primary` 标明当前界面存在的那一个动作，每屏只保留一个。`Secondary` 是主操作旁更安静的有填充按钮。`Danger`、`Warning`、`Success`、`Info` 承载语义：结果本身是重点时才用。`Ghost` 与 `Link` 留给工具栏和导航，`Text` 用于读起来像句子一部分的行内动作。

```go
ui.Button("默认").Clicked()
ui.Button("主操作").Primary().Clicked()
ui.Button("危险").Danger().Clicked()
ui.Button("幽灵").Ghost().Clicked()
ui.Button("链接").Link().Clicked()
```

## 修饰器

`Outline` 去掉填充、把变体颜色留在描边上；`Text` 彻底去掉表面。两者都能叠加在任意变体上。

```go
ui.Button("主操作描边").Primary().Outline().Clicked()
ui.Button("危险描边").Danger().Outline().Clicked()
ui.Button("主操作文字").Primary().Text().Clicked()
```

## 尺寸

四档尺寸：`XSmall`、`Small`、`Medium`、`Large`。不指定时是 `Medium`，按钮才能和输入框等控件对齐。

```go
ui.Button("XSmall").XSmall().Clicked()
ui.Button("Small").Small().Clicked()
ui.Button("Medium").Clicked()
ui.Button("Large").Large().Clicked()
```

## 图标

图标可以带文字；`IconOnly` 去掉文字变成方形按钮。纯图标按钮必须保留无障碍名称，读屏会播报它。

```go
ui.Button("更多").Icon(moreIcon).Clicked()
ui.Button("更多").Icon(moreIcon).IconOnly().Clicked()
```

## 加载

`Loading` 用旋转指示器替换图标，按钮宽度和命中区域不变，动作执行时布局不会跳动。

```go
ui.Button("安装中…").Primary().Loading(true).Clicked()
```

## 禁用

禁用的按钮保留标签、留在无障碍树里、被 Tab 跳过，也不能激活。它仍然说明自己会做什么。

```go
ui.Button("主操作").Primary().Disabled(true).Clicked()
```
