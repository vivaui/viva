---
title: 系统集成
summary: 剪贴板、文件对话框、通知、密钥等操作系统能力，以及失败时如何报告。
order: 11
group: guides
---

`app` 包提供一小组同步的系统集成接口。每个操作要么按声明的语义完成，要么返回错误；适配层从不报告它没有做到的成功。

| 能力 | 函数 |
| --- | --- |
| 剪贴板文本 | `app.ClipboardText`、`app.SetClipboardText`、`app.SetSensitiveClipboardText` |
| 文件对话框 | `app.OpenFiles`、`app.OpenDirectory`、`app.OpenDirectories`、`app.SaveFile` |
| 打开 URL | `app.OpenURL` |
| 用默认应用打开本地文档(绝不运行程序) | `app.OpenPath` |
| 用默认浏览器打开本地文件（如 HTML 页面），不论该类型关联到哪个应用 | `app.OpenPathInBrowser` |
| 通知与声音 | `app.SendNotification`、`app.PlaySystemSound` |
| 光标 | `app.SetCursor` |
| 系统首选语言 | `app.PreferredLanguages` |
| 系统外观（浅色/深色） | `app.SystemAppearance`、`app.WatchSystemAppearance` |
| 系统绘制部分的外观 | `app.SetNativeAppearance` |
| 减弱动效 | `app.ReduceMotion` |
| 密钥 | `app.StoreSecret`、`app.LoadSecret`、`app.DeleteSecret` |
| 状态栏图标与面板 | `Application.AddStatusItem`、`app.WindowPanel` |
| 等宽字体 | `app.MonospaceFamilies` |
| Dock 角标 | `Application.SetDockBadge` |
| 窗口提醒 | `Window.RequestAttention` |
| 文件管理器为文件或文件夹显示的图标 | `app.FileIcon` |

## 各平台用什么实现

每个函数都映射到平台自己的接口：macOS 上是 `NSPasteboard`、`NSOpenPanel` 和 `NSWorkspace`；Windows 上是 Win32 剪贴板、`IFileOpenDialog` 和 `ShellExecuteW`；Linux 上是 X11 选区，文件对话框使用 `zenity` 或 `kdialog`，打开 URL 使用 `xdg-open` 或 `gio`，通知使用 `notify-send`。默认浏览器在 macOS 上是 LaunchServices 打开 `https` 链接所用的应用，在 Windows 上是 `http` 协议登记的命令，在 Linux 上是 `xdg-settings` 给出的桌面文件。密钥存入钥匙串、凭据管理器或 Secret Service。

完整的表格，包括某个平台做不到某件事的情形，见仓库中的 `docs/system-integrations.md`。

## 错误

调用方用 `errors.Is` 比较，永远不要比较字符串：

| 错误 | 含义 |
| --- | --- |
| `ErrUnsupported` | 当前平台或桌面环境无法提供该能力。 |
| `ErrCanceled` | 用户关闭了文件对话框。 |
| `ErrPermissionDenied` | 用户或系统拒绝了。 |
| `ErrAsyncRequired` | 浏览器只提供 Promise，同步接口不会等待它。 |
| `ErrUserGestureRequired` | 浏览器拒绝了不在直接用户手势中的调用。 |

## 控件之间的网页

系统网页引擎的页面可以和 Viva 自己的控件并排。应用在窗口就绪后用 `app.WebHost` 打开它，再用 `Box.NativeView` 把一个元素的位置交给它：布局把这个元素放在哪里，页面就填满哪里，并沿用该元素绘制时的裁剪和图层，所以它会随滚动区域滚动，放在对话框里时位于对话框的图层。页面可以由应用自己在专属 scheme 下从内存提供，并通过 `viva.postMessage` 和 `viva.onmessage` 与 Viva 通信。页面上的弹出框、弹出层和对话框位于比网页更高的图层，所以下面的菜单会盖在网页上，并在覆盖处接管指针。弹出框打开期间，在网页上按下只会关闭弹出框，网页收不到这次按下。

<!-- example: webview/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// A page of the system's web engine sits among Viva's own controls. The application opens it when
// the window is ready and gives it the room of an element with Box.NativeView: the page fills the
// element where the layout puts it. The menu is a popover: it stands over the page and takes the
// pointer where it covers it.

// The page is served by the application itself, from memory, under its own scheme: no server, no files.
const page = `<!doctype html><meta charset=utf-8>
<body style="font:16px system-ui;margin:24px">
<h2><img src="logo.svg" width=28 height=28 style="vertical-align:middle"> A page in a Viva window</h2>
<p><input placeholder="type here"> <button onclick="viva.postMessage('hello from the page')">Tell Viva</button></p>
<p id=says>Viva has not said anything yet.</p>
<script>viva.onmessage = e => says.textContent = 'Viva says: ' + e.data</script>`

type model struct {
	web      app.WebHost
	view     *app.WebView
	menuOpen bool
	status   string
}

// open opens the page once the window can host one.
func (m *model) open() {
	view, err := m.web.Open(app.WebViewConfig{
		URL: "viva-app://page/index.html",
		Scheme: &app.WebScheme{Name: "viva-app", Serve: func(path string) (string, []byte, bool) {
			switch path {
			case "index.html":
				return "text/html; charset=utf-8", []byte(page), true
			case "logo.svg":
				return "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28"><circle cx="14" cy="14" r="13" fill="#2563eb"/></svg>`), true
			}
			return "", nil, false
		}},
		OnMessage: func(text string) { m.status = "page: " + text }, // a paint follows
	})
	if err != nil {
		m.status = err.Error() // no engine installed, or a platform without pages
		return
	}
	m.view = view
}

func (m *model) page() {
	ui.Column().Fill().Pad(8).Gap(8).Children(func() {
		ui.Row().Gap(8).Items(ui.Center).Children(func() {
			// The page answers for its own history and title, and this paint asks it: Back and
			// Forward are greyed out where the page has nowhere to go, and the label follows it.
			title, canGoBack, canGoForward := "", false, false
			if m.view != nil {
				title, canGoBack, canGoForward = m.view.Title(), m.view.CanGoBack(), m.view.CanGoForward()
			}
			if ui.Button("Back").Outline().Disabled(!canGoBack).Clicked() && m.view != nil {
				m.view.Back()
			}
			if ui.Button("Forward").Outline().Disabled(!canGoForward).Clicked() && m.view != nil {
				m.view.Forward()
			}
			if ui.Button("Reload").Outline().Clicked() && m.view != nil {
				m.view.Reload()
			}
			ui.Text(title).Muted()
			menu := ui.Button("Menu").Outline()
			if menu.Clicked() {
				m.menuOpen = !m.menuOpen
			}
			ui.Text(m.status).Muted()
			ui.Popover(menu, &m.menuOpen, ui.PopoverSpec{Width: 220, Align: ui.Start}, func() {
				if ui.Button("Say hello to the page").Ghost().Clicked() && m.view != nil {
					m.view.PostMessage("hello from Viva")
					m.menuOpen = false
				}
			})
		})
		content := ui.Slot().Grow(1)
		if m.view != nil {
			content.NativeView(m.view.ID())
		}
	})
}

func main() {
	m := &model{}
	m.web.OnReady = m.open
	config := app.Config{Title: "Web view", Width: 760, Height: 520, Web: &m.web}
	if err := desktop.Run(config, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

## 托盘预览

`StatusItem.SetHoverPreview` 让应用提供一个小窗口，Viva 负责成对的进入、离开事件、锚定和延迟关闭。通过 `StatusPreview.Opened` 接收打开错误，在失败时释放已经准备的页面。应用状态变化后调用 `RefreshMenu`，让缓存菜单的 Linux 宿主刷新内容。

Windows 支持可见任务栏图标的悬停，macOS 支持状态栏按钮。Linux 的 StatusNotifier 协议不提供成对悬停事件，因此需要保留点击或菜单入口。X11 原样使用宿主给出的激活点；协议没有标明坐标单位，缩放桌面上的宿主若给出逻辑坐标，浮层仍可能偏移，不能通过鼠标距离猜测缩放或键盘激活。Wayland 定位由合成器决定。需要实机验证的边界见[平台一致性记录](https://github.com/vivaui/viva/blob/main/docs/conformance.md#status-previews)。

执行 `go run ./examples/guides/status-preview` 可以运行完整示例。

<!-- example: status-preview/main.go -->
```go
package main

import (
	"fmt"
	"log"
	"runtime"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// AppKit must start on the process's main thread.
func init() { runtime.LockOSThread() }

func main() {
	if err := app.RunApplication(run); err != nil {
		log.Fatal(err)
	}
}

func run(application *app.Application) error {
	var main, preview *app.Window
	var tray *app.StatusItem
	var wake, previewWake app.Invalidator
	unread := 1
	show := func() {
		if preview != nil {
			preview.Close()
		}
		main.Show()
	}
	build := func() app.StatusPreview {
		page := ui.NewPage(ui.PageConfig{View: func() {
			ui.Column().Fill().Pad(12).Gap(8).Children(func() {
				ui.Text(fmt.Sprintf("%d unread messages", unread))
				if ui.Button("Open application").Clicked() {
					ui.Canvas().AfterPaint(show)
				}
			})
		}})
		config := desktop.Configure(page, app.Config{
			Title: "Unread messages", Width: 240, Height: 96, Invalidator: &previewWake,
			OnClosed: func() { preview = nil },
		})
		return app.StatusPreview{Config: config, Opened: func(window *app.Window, err error) {
			if err != nil {
				page.Close()
				log.Printf("open status preview: %v", err)
				return
			}
			preview = window
		}}
	}
	var err error
	main, err = desktop.OpenWindow(application, app.Config{Title: "Status preview", Width: 400, Height: 180, Invalidator: &wake}, ui.PageConfig{
		View: func() {
			ui.Column().Fill().Pad(24).Gap(12).Children(func() {
				ui.Text(fmt.Sprintf("%d unread messages", unread))
				if ui.Button("Add a message").Clicked() {
					unread++
					previewWake.Invalidate()
					if tray != nil {
						// Linux hosts cache their menu. Notify them when its text changes.
						tray.RefreshMenu()
					}
				}
			})
		},
	})
	if err != nil {
		return err
	}
	tray, err = application.AddStatusItem(app.StatusItemConfig{
		Tooltip: "Status preview", Icon: app.StatusIcon{Size: 1, RGBA: []byte{70, 130, 210, 255}, Template: true},
		OnClick: func(click app.StatusClick) {
			if click.PanelDismissed {
				return
			}
			// Click remains available on hosts without paired hover events.
			spec := build()
			spec.Config.WindowMode, spec.Config.Anchor = app.WindowPanel, click.Anchor
			window, err := application.OpenWindow(spec.Config, nil)
			spec.Opened(window, err)
		},
		Menu: func() []app.MenuItem {
			return []app.MenuItem{
				{Title: fmt.Sprintf("%d unread messages", unread), ID: "unread", OnSelect: show},
				{Title: "Quit", OnSelect: application.Quit},
			}
		},
	})
	if err != nil {
		log.Printf("status area unavailable; main window remains usable: %v", err)
		return nil
	}
	tray.SetHoverPreview(build)
	return nil
}
```

## 可以响应点击的通知

`Application.ShowNotification` 发出通知并返回 `NotificationHandle`。用户点击时执行 `OnActivate`，投递失败通过 `OnError` 报告，`Close` 撤回通知。先用 `app.Supports(app.CapabilityNotificationActivation)` 检查：平台无法回报点击时，通知不可交互，示例会改为显示提示文字而不是控件。macOS 上应用必须打包，并获准显示通知。

执行 `go run ./examples/guides/notifications` 可以运行完整示例。

<!-- example: notifications/main.go -->
```go
package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func main() {
	err := app.RunApplication(func(application *app.Application) error {
		var window *app.Window
		var latest *app.NotificationHandle
		var err error
		window, err = desktop.OpenWindow(application, app.Config{Title: "System notifications", Width: 600, Height: 300}, ui.PageConfig{View: func() {
			ui.Column().Fill().Pad(24).Gap(12).Children(func() {
				if !app.Supports(app.CapabilityNotificationActivation) {
					ui.Text("Interactive notifications are not supported on this target.")
					return
				}
				ui.Text("On macOS, run the packaged application and allow system notifications.")
				if ui.Button("Show notification").Clicked() {
					latest.Close()
					latest, err = application.ShowNotification(app.Notification{Title: "Viva", Body: "Click to restore the application window."}, app.NotificationEvents{
						OnActivate: func() { window.Show() },
						OnError:    func(err error) { log.Printf("notification delivery: %v", err) },
					})
					if err != nil {
						log.Printf("request notification: %v", err)
					}
				}
				if ui.Button("Withdraw notification").Clicked() {
					latest.Close()
					latest = nil
				}
			})
		}})
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

## 值得了解的边界

- `app.StartElevated` 在系统的同意提示（Windows 的用户账户控制，见 `Supports(CapabilityElevatedLaunch)`）之后，以管理员权限再启动一个本程序的副本。它从不提升正在运行的进程：提升后的副本是另一个进程，普通权限的进程无法向它输入，这正是管理员终端所需要的边界。同一程序的两个副本不能同时写同一批文件，所以提供提升副本之前，先决定它可以读写什么。它的参数应当按来自低权限进程的请求来校验，因为用户的任何进程都能用同样的方式启动本程序。`app.Elevated` 告诉副本自己是否已经有了这些权限。
- Linux 上的文件对话框、URL 分发和通知，会在用户请求时启动已安装的桌面工具。Viva 不捆绑 GTK、Qt 或 D-Bus 栈。
- 在浏览器里，剪贴板和文件选择器按设计返回 `ErrAsyncRequired`。提前返回会谎报成功，而等待会让 WebAssembly 事件循环死锁。
- 要跟随系统的浅色或深色外观，就在绘制时读取 `app.SystemAppearance`，并只调用一次 `app.WatchSystemAppearance`，传入一个请求重绘的函数。它在事件循环线程上调用，且只在外观真的变了时调用。Linux 不监听桌面门户，而是在窗口获得焦点时重新读取一次，桌面没有给出偏好时返回 `AppearanceUnknown`；无窗口的 `Driver` 在调用 `SetSystemAppearance` 之前也返回 `AppearanceUnknown`。
- 如果用户可以不管系统而固定选择浅色或深色，就用这个选择调用 `app.SetNativeAppearance`，这样 macOS 自己绘制的窗口按钮、菜单、文件对话框和原生文本编辑会和窗口一致；传入 `AppearanceUnknown` 就还给系统，期间 `SystemAppearance` 仍然报告系统自己的外观。
- Dock 角标用 macOS 自己的机制：系统在应用 Dock 图标右上角画一个红色徽标并写入这段文字，尺寸也由系统决定。Windows 和 Linux 没有 Dock 图标，什么也不做；空文字表示去掉角标。
- `Window.RequestAttention` 用于等待用户处理的事情，例如后台窗口里的确认请求。它让桌面用系统自己的方式提醒——Dock 图标跳动、任务栏按钮闪烁或紧急提示——窗口已经在前台时什么也不做。高亮持续多久由系统决定；已关闭或不支持的窗口返回错误。
- Linux 剪贴板读取有三秒期限，不增加空闲线程或轮询循环。
