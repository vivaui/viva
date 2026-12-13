---
title: 日历
description: 月份快照与选择状态由应用持有的日历：单月、多月，以及月份和年份视图。
---

日历把应用给出的月份排成七列，也可以一次并排几个月，或者改排一年里的十二个月、一页二十年。月份、所选日期和可见范围都来自调用方，所以翻月是一次状态变化，而不是一次请求：页面替换 `calendar.Options` 里的快照，日历只负责把它画出来。高度由显示的网格决定，页面只给宽度。

## 单日选择

`Months` 是要显示的月份，每月一份 `Days`，每周七格。每个 `Day` 带 `Selected`、`Today`、`Outside` 和 `Disabled`，由页面构建，月份变化时替换。`MonthTitle` 和 `YearTitle` 配上 ID 就是月份和年份两个切换按钮；不给 ID 时它们只是文字。

```go
previous, next := tree.ID(page, "previous"), tree.ID(page, "next")
month, year := tree.ID(page, "month"), tree.ID(page, "year")
cal := &calendar.State{Options: calendar.Options{
    Months:     []calendar.Month{{Title: "2026 年 10 月", Days: october}},
    Weekdays:   [7]string{"一", "二", "三", "四", "五", "六", "日"},
    MonthTitle: "10 月", YearTitle: "2026", MonthID: month, YearID: year,
    PreviousID: previous, NextID: next,
    PreviousLabel: "上个月", NextLabel: "下个月",
}}
calendar.View("日历", cal).FillWidth().MaxWidth(360)
```

日历在自己的绘制里得知点击，而绘制晚于声明，所以点击在页面的 `Draw` 返回之后读：

```go
switch {
case cal.Clicked(previous):
    m.month--
case cal.Clicked(next):
    m.month++
}
```

走到可见范围的两端时，用 `PreviousDisabled` 和 `NextDisabled` 停用箭头。

## 月份与年份视图

点标题上的月份或年份，页面把 `View` 换成 `ViewMonth` 或 `ViewYear`，并把十二个月或二十个年份填进 `Choices`；`Active` 标出当前的那一个。选中一个选项后回到日期视图，日期的另一半保持不变。年份视图里两个箭头翻的是整页年份。

```go
cal.Options.View = calendar.ViewYear
cal.Options.Choices = years // 二十个 calendar.Choice
cal.Options.ChoicesLabel = "年份"
cal.Options.PreviousDisabled = m.yearPage == 0
cal.Options.NextDisabled = m.yearPage == m.lastYearPage
```

```go
for _, choice := range cal.Options.Choices {
    if cal.Clicked(choice.ID) {
        m.showYear(choice)
    }
}
```

## 日期范围

范围用 `RangeStart`、`RangeMiddle` 和 `RangeEnd` 标出：两端是实心圆，中间连成一条带。页面保存起止两天，点第二天时把它们排好序。

```go
for i := range october {
    day := octoberDates[i]
    october[i].RangeStart = day.Equal(m.start) && !day.Equal(m.end)
    october[i].RangeMiddle = m.start.Before(day) && day.Before(m.end)
    october[i].RangeEnd = day.Equal(m.end)
}
```

## 禁用日期

`Disabled` 的日期变暗且不响应：没有悬停和点击，Tab 和方向键都会跨过它。规则由页面决定，比如周末和一段固定日期。

```go
october[i].Disabled = date.Weekday() == time.Saturday || date.Weekday() == time.Sunday
```

## 多月

`Months` 里放几个月，日历就并排画出几个月，共用同一对箭头。每月的 `Title` 显示在自己网格的上方，给了 `Year` 就接在它后面同一行，两者作为一个整体居中；不给 `Year` 就只有名字。月份太窄放不下年月时只显示名字，不会把两段字叠在一起。Tab 在所有日期里只停一处。

```go
cal.Options.Months = []calendar.Month{
    {Title: "10 月", Year: "2026", Days: october},
    {Title: "11 月", Year: "2026", Days: november},
}
calendar.View("日历", cal).FillWidth().MaxWidth(640)
```

## 尺寸

`Small`、`Large` 和 `XSmall` 缩放单元格和数字；不指定时是标准尺寸，一天和同级控件一样高。在 `State` 上设一次即可，替换 `Options` 不会清掉它。

```go
cal.Small()
calendar.View("日历", cal).FillWidth().MaxWidth(360)
```

## 键盘

网格的按键由日历自己处理：Tab 停在一天上，方向键在可见的月份里移动，Home 和 End 跳到一周的两端，Enter 和空格选中聚焦的日期，或按下聚焦的按钮。PageUp 和 PageDown 换月份，按住 Shift 换年份；显示哪个月由页面决定，所以它们交给 `Navigate`：

```go
cal.Navigate = func(command calendar.Command) gfx.EventResult {
    months := command.Amount
    if command.Kind == calendar.CommandMoveYears {
        months *= 12
    }
    m.month += months
    return gfx.EventResult{Handled: true}
}
```

## 阅读方向

`Direction` 设成 `components.RTL` 时，周、选项和箭头都从右边开始，左右方向键随之对调。

```go
cal.Direction = components.RTL
```
