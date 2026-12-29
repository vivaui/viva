---
title: 文本输入与表单
summary: 应用持有的 text.Editor 如何接到平台文本系统，附带一个可运行的表单字段。
order: 5
group: guides
---

文本是 Viva 与操作系统必须共享同一份文档的地方：平台的文本服务处理选区、光标、死键和输入法组合，而你的应用需要知道文本是什么。Viva 这样分工，让文本始终归应用所有。

- **你持有文本。** `ui.TextField` 编辑模型里的一个 `string`：用户输入的内容在下一遍绘制时已写进它，你赋给它的值就是输入框显示的内容。输入框的 `text.Editor`（选区、光标、输入法组合）由页面保存。如果你的代码还要读取或移动光标和选区（命令行、查找栏），就在模型里放一个 `ui.Field`：它就是那个编辑器，用 `Text()` 读取、用 `SetText` 修改，`ui.TextField` 同样接受它。
- **平台驱动它。** 文本框获得焦点时，Viva 向窗口的 `Config.TextInput` 提供者询问这个字段对应哪个编辑器，把平台文本服务连到它，并把每个原生事件应用到它上面。页面（`desktop.Run`、`ui.NewPage`）就是它所声明的 TextField 的提供者。
- **绘制显示结果。** `ui.TextField` 根据编辑器绘制字段，焦点和光标已替你填好。

<!-- example: textfield/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type model struct {
	name  string
	saved string
}

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Items(ui.Start).Children(func() {
		// m.name is the text: the field writes what is typed into it, and shows
		// what the program puts there. Typing, the caret, selection, the clipboard
		// and input methods need nothing more; the page keeps the field's editor.
		ui.TextField(&m.name, "Name", "Your name").Width(320)
		if ui.Button("Save").Clicked() {
			m.saved = m.name
		}
		if m.saved != "" {
			ui.Text("Saved " + m.saved).Muted()
		}
	})
}

func main() {
	m := &model{}
	if err := desktop.Run(app.Config{Title: "Form", Width: 480, Height: 240}, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

## 提供者

页面的 `Config` 按它给每个输入框起的标识，为上一次绘制声明过的全部 TextField 回答 `TextInput`；其他获得焦点的字段（比如你自己的终端）交给 `app.Config` 原有的提供者。调用 `TextInput` 时会传入一个 `app.TextInputContext`，描述获得焦点的命中区域：它的 ID、边界，以及 `Multiline`、`ReadOnly`、`Secure` 等标志。返回一个 `Editor` 是你自己的 `app.TextInput`，或者返回 `nil` 表示这个字段不做原生编辑。设置了 `Editor` 时，运行时会把它镜像到平台，并把每个原生事件应用到它上面，所以你不需要编写事件处理。如果需要自己过滤或转换编辑，就让 `Editor` 为空，改为设置 `OnEvent`。

字段声明的文本几何信息（边界、字号和颜色）会补全 `TextInput` 没有设置的部分。这正是文本在字段获得焦点时不会跳动的原因。

## 绘制字段

应用自己命名、并且自己持有 editor 的字段写成 `ui.TextField(&m.searchField, label, placeholder, ui.WithID(id))`，其中 `m.searchField.Bind(&m.search)` 在创建模型时调用一次（`ui.Field` 和其他字段一样放在模型里）：id 是字段在页面 Tree 里的身份，窗口自己的 `TextInput` 路由、初始焦点和测试都用它定位，而 editor 就是应用自己读取和移动的那一个。`.NavigationKeys()` 把 Up、Down、PageUp、PageDown 交给应用而不是移动光标，用于方向键移动列表选择项的搜索框。`.OnKey(fn)` 给字段一个处理函数，在它持有键盘时接收按键，先于页面把它们路由到别处：返回 `Handled` 就是认领这个键，返回空的 `EventResult` 则把它留给页面，所以 Enter 仍然可以提交。会输入文字的键从不交给它，总是到达字段。`OnKey` 同时启用 `NavigationKeys`，因为字段要认领 Up 和 Down，这两个键必须先到达应用。

多行输入框 `TextArea` 也支持 `.OnKey(fn)`。未被处理的方向键仍按可见行移动光标。回车默认换行，使用 `.EnterRouting(true)` 可将回车交给应用。输入法组字时仍由输入法处理。

`ui.MaxLength(n)` 把 `TextField` 或 `TextArea` 限制在 n 个字符：超出的输入、粘贴和输入法组合内容会从末尾截掉，已有的更长文本不受影响。`ui.ShowCount()` 在 `TextField` 末尾显示已输入的字符数，设了上限时显示为“12/32”，它会占用 `Action` 的位置。两者和 `ui.WithID` 一样是固定参数之后的选项：`ui.TextField(&m.title, "Title", "", ui.MaxLength(80), ui.ShowCount())`。保存在模型里的 `*Field` 则用 `Field.Restrict(accept, maxRunes)`，它还能限制可输入的字符。

`ui.SelectAllOnFocus()` 让键盘进入 `TextField` 时选中整段值：不论是把键盘放进字段的那次按下、Tab，还是初始焦点。选中发生在显示该字段的那一帧之前，所以紧接着的粘贴或键入会替换它；此后在字段里按下仍按位置落光标，拖选、Shift-click、双击和输入法组合仍是字段自己的处理。选项默认关闭，`TextArea` 忽略它。路径框就是它的典型调用方：`ui.TextField(&m.path, "Path", "", ui.SelectAllOnFocus())`。

`TextField` 和 `TextArea` 在次键按下时打开剪切、复制、粘贴、全选菜单，字段同时取得键盘。macOS 和 Windows 上是系统自己的菜单，由窗口为任何带编辑器的文本框弹出（应用自己画的输入框也一样）；其他平台由页面画一个，`PageConfig.CanvasMenus` 可以要求所有平台都用页面的。剪切和复制作用于选区，`Secure` 字段与键盘一样没有这两项；各命令与对应快捷键走同一条路径，所以 `TextField` 把粘贴的文本折成一行，`TextArea` 保留换行。文字默认是英文，由页面像主题一样以指针给出自己的语言，切换语言后下一次打开的菜单生效：`ui.PageConfig{EditMenu: &ui.EditMenuLabels{Cut: "Couper", Copy: "Copier", Paste: "Coller", SelectAll: "Tout sélectionner"}}`。自己带 `ContextMenu` 的字段用 `ui.WithoutEditMenu()`；`Memo` 里的字段只有系统菜单。只读字段没有编辑器，只有页面的菜单。

`ui.TextField(&m.name, label, placeholder)` 直接从字段取得快照，不需要自己构造；`Changed` 报告用户编辑之后的第一次绘制，你自己赋值或调用 `SetText` 不算；`.Secure()` 让它成为密码字段。自己绘制字段的组件则接受 `InputSnapshot`，它是字段某一帧的视图：`Value`、`Placeholder`、`Invalid`、`Disabled`、`ReadOnly` 和 `Secure`，以及 `Focused` 和 `PlatformEditing`。页面的字段会替你设置最后一个。平台编辑器显示在屏幕上时，文本、光标和选区都由它自己绘制，静态标签不能画在它下面。所以 `PlatformEditing` 只在字段获得焦点且有文本时为真；焦点离开后，下一帧会把当前文本重新画成普通标签。示例的测试检查的正是这一点：点击 Save 之后，原生编辑器就消失了。

快照里的选区和组合输入偏移量，是已绘制文本的 UTF-8 字节偏移；平台的文本事件使用的是 rune 索引。两者是不同的东西，不要在需要其中一个的地方传另一个。

## 编辑器提供什么

`ui.Field` 在第一次使用时创建它的编辑器；也可以用 `text.NewEditor(initial)` 手工创建一个。`Insert`、`DeleteBackward`、`DeleteForward`、`MoveLeft` 和 `MoveRight` 用来编辑，`Selection` 和 `SetSelection` 按 rune 索引读取和设置选区，`Composition` 报告输入法组合期间的标记范围。`Restrict(accept, maxRunes)` 限制编辑器接受什么，一次性验证码字段就是这样只接受数字、最多六位。`SetOverwrite` 切换到改写模式。

编辑器还持有有界的撤销历史。macOS 的 Command+Z、Command+Shift+Z，以及 Windows/Linux 的 Control+Z、Control+Y 或 Control+Shift+Z，会在应用没有接管该快捷键时调用 `Undo` 和 `Redo`。连续输入和连续删除会合并；粘贴、换行、替换选区和一次完整的输入法组合各自是独立单元。应用可以用 `BreakUndoGroup` 划分额外边界，用 `ClearHistory` 丢弃保留的历史。直接连接 `Editor` 的密码字段会在每次原生编辑后清空历史，避免为了撤销而继续保留旧密码。终端不使用这套历史，Control+Z 仍会发送给终端中的程序。

## 文本与后台任务

`Editor` 及其 `ui.Field` 都不是并发安全的，getter 或两个 reader 也不例外。连接到窗口之后，只在窗口线程上访问它们。`String()` 缓存 UTF-8 转换，`CommittedString()` 缓存输入法组合之前的文本，`Field.Text()` 还可能初始化编辑器。返回的字符串是不可变快照：后续编辑不会改变已经传给 worker 的快照。

页面作用域的任务应把文本快照作为 `ui.NewEffectKeyed` 的 key，而不是在 worker 中捕获字段或编辑器：

```go
type model struct {
	draft   ui.Field
	preview *ui.EffectState[string, string]
	result  string
}

func newModel() *model {
	return &model{
		preview: ui.NewEffectKeyed[string, string](func(ctx context.Context, snapshot string) (string, error) {
			return makePreview(ctx, snapshot)
		}),
	}
}

func (m *model) page() {
	ui.TextField(&m.draft, "Text", "Type here")
	ui.Effect(m.preview, m.draft.Text())
	if result, err, ok := m.preview.Take(); ok && err == nil {
		m.result = result
	}
	ui.Text(m.result)
}
```

`makePreview` 代表你的支持 context 的后台操作；导入 `context` 和 `github.com/vivaui/viva/ui`。worker 只接收字符串，字段与结果仍由窗口线程持有。文本变化会取消旧任务并丢弃其迟到结果，即使它在取消后仍成功返回；关闭页面也会取消任务。

不属于页面 key 的任务，应在启动 worker 之前取得文本，在同步保护下发布结果，调用 `Invalidator.Invalidate` 后由 `Config.OnWake` 消费。`ContentWindow.Post` 也会在其窗口线程上执行更新；必须检查返回值，因为窗口已销毁或队列已满时它会拒绝更新。见[后台任务](programming-model#后台任务)。Invalidate 请求的是结果交付，不会让后台直接访问 UI 状态变得安全。失败后需要恢复草稿的操作，要先在窗口线程上核对请求身份或修订号，避免迟到的失败覆盖用户新输入。

## 密码字段

在 `ui.TextField` 上调用 `.Secure()`（或在 `ui.Field` 上设置 `Secure`，或设置 `InputSnapshot.Secure`）。组件为每个字符画一个圆点，永远不会把值暴露给无障碍树，编辑菜单和键盘都没有剪切与复制，运行时也会遮住平台文本服务绘制的内容。

`ui.TextArea` 同样可以成为密码字段：在它上面调用 `.Secure()`，或在其 `ui.Field` 上设置 `Secure`（或设置 `TextareaSnapshot.Secure`）。多行文本区域在圆点之间保留换行，所以它的行、光标、选区和点击定位都与显示文本时一致，`TextareaLayout` 报告的偏移量仍是值里的偏移量。一份密钥大小的机密只在文本变化时重建一次圆点，稳定状态下绘制零分配。没有 `Layout` 时，这样的框从第一行起为每行画一段圆点，不画光标和选区。

机密用完后也不应留在字段里。绑定到字符串的 `.Secure()` 字段在页面不再声明它时，以及程序修改这个字符串时（比如关闭对话框时把它设为 `""`），会被擦除：`Field.Wipe` 用零覆盖编辑器持有的内容，包括文本、撤销与重做记录和输入法的组字，并把字段清空，内存和撤销都找不回机密。应用自己持有的 `ui.Field` 在机密用完后由应用调用 `Wipe`；你自己的编辑器用 `text.Editor.Wipe`。字段写回模型的字符串归你所有：Go 字符串无法被覆盖，所以只在需要的时候把机密留在那里。

## 多行与附加元素

`components.PaintInputGroup` 接受同类型的快照，支持 `Multiline`，并提供四个附加槽位 `InlineStart`、`InlineEnd`、`BlockStart` 和 `BlockEnd`，用于图标、文字前缀和按钮。`components.PaintTextarea` 和其他字段建立在同样的部件之上；[组件目录](/zh/ui/input/)里每个都有一页，带可运行的示例。

## 多行文本区域

页面里写多行输入框，和单行一样传它编辑的字段：`ui.TextArea(&m.notes, "Notes", "").Height(120)`。回车换行，长行自动折行，行会滚动以跟随光标；页面负责按行移动光标（上、下、Home、End），并把编辑器交给平台。下面说明这些写法背后做了什么，适用于直接用组件搭建的输入框。

`components.PaintTextarea` 默认按框宽软换行（`NoWrap` 关闭）。平台编辑器只认识一行，所以多行字段设置 `HideEditorText`，由组件自己画文字、选区、组合输入下划线和光标。需要换行后的光标行为时，把一个 `components.TextareaLayout` 放在应用里、与编辑器放在一起，并通过 `TextareaSnapshot.Layout` 传给每一帧：

- 它保存换行后的视觉行和滚动位置，稳定状态下绘制零分配；插入点移动时自动滚动到插入点，`ScrollBy` 响应滚轮。
- 方向键、Home、End、翻页键由应用的按键处理转给 `components.TextareaMovementForKey` 和 `layout.Move`，得到的字节偏移再交给编辑器（`Editor.MoveTo(index, extend)`，Shift 扩展选区）。上下移动在一串连续按键里保持目标列；Home/End 到视觉行首和行尾。
- 点击和拖动由运行时按视觉行定位光标（`Layout` 通过命中区域告诉运行时行的位置），输入法候选窗跟随光标所在的行。
- `layout.ContentHeight` 给出随内容增高的框高度（shadcn 的 `field-sizing-content`），应用自己决定上限。

偏移量仍是应用持有文本的 UTF-8 字节偏移。组合输入期间，方向键归输入法所有。

## 各平台验证到什么程度

原生编辑在 macOS 上已实现，包括真实的中文输入法组合、按字形簇的编辑，以及点击、拖动和全选。Windows 有原生编辑器，支持微软拼音的组合输入与候选窗。Linux 上，运行在 IBus（或带 IBus 前端的 Fcitx5、Fcitx 4）下的输入法可以在文本框中组合，候选由输入法自己的面板绘制。在浏览器里，目录中的 Input 示例接到了同一个编辑器，其余都只是视觉展示。见[平台](/zh/docs/platforms/)。

上面描述的软换行 Textarea 在 macOS 上通过无头驱动验证；Windows 与 Linux 的对应路径（平台不再自行定位光标、输入法窗口跟随已绘制的光标）已经写好，但还没有在真实窗口里运行；浏览器里仍由它自己的文本框处理。
