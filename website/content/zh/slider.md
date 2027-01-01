---
title: 滑块
description: 单值与区间滑块，数值由调用方持有。
---

滑块用位置而不是输入来选数字。值——区间滑块则是两个滑块——是页面的状态；拖动、方向键与点击轨道都会报告变化，标签格式由页面决定。

要自己绘制单值滑块，使用 [`ui.SliderBase`](../../docs/custom-components/#定制其他控件)。

## 音量

```go
volume := ui.SliderState{Value: 40}
ui.Slider(&volume).Range(0, 100).Step(10).Label("音量")
```

## 价格区间

`ui.RangeSlider` 接收两个由调用方命名的滑块；每个滑块有自己的 ID、标签与值文本。

```go
price.Low, price.High = 20, 80
price.LowLabel, price.HighLabel = "最低价格", "最高价格"
price.LowID, price.HighID = lowerID, upperID
ui.RangeSlider(&price)
```

## 方向与禁用

`Vertical()` 把滑块竖起来，适合混音台式控件；`Disabled(true)` 保留数值与滑块可见，只去掉交互。

```go
ui.Slider(&volume).Vertical().Height(160)
ui.Slider(&fixed).Disabled(true)
```
