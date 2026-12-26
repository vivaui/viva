---
title: 数字输入
description: 用输入框内的步进按钮或方向键调整数值，可设置范围与小数位。
---

用输入框右侧的减号、加号或键盘上的上下方向键，每次可调整一步。PageUp 和 PageDown 每次调整十步。页面保存数值，控件负责限制范围和格式化显示。

## 带范围

`Min` 与 `Max` 限定数值。输入后回车或失焦生效，超出范围会被夹回。

```go
m.port = inputnumber.New().Min(1).Max(65535)
m.port.View("端口", &m.portValue).Width(200)
```

## 小数与只读

`Step(0.1)` 同时设定步长和小数位。`ReadOnly` 只展示数字，不接受编辑。

```go
m.opacity = inputnumber.New().Step(0.1).Min(0).Max(1)
m.total = inputnumber.New().ReadOnly()
m.opacity.View("不透明度", &m.opacityValue).Width(200)
m.total.View("总数", &m.totalValue).Width(200)
```
