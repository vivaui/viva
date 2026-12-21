<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="website/src/assets/viva-lockup-dark.svg">
    <img src="website/src/assets/viva-lockup.svg" alt="Viva" width="240">
  </picture>
</h1>

<p align="center"><b>用 Go 写原生桌面应用，不带 WebView、浏览器和运行时。</b></p>

<p align="center"><a href="README.md">English</a> | 简体中文</p>

<p align="center">
  <a href="https://vivaui.dev/zh/">官网</a> ·
  <a href="https://vivaui.dev/zh/docs/">指南</a> ·
  <a href="https://github.com/vivaui/viva/releases">发布</a> ·
  <a href="https://docs.qq.com/doc/DVXZWdWFscGxjaWVP">交流群</a> ·
  <a href="https://atomgit.com/t8y2/viva">AtomGit</a>
</p>

Viva 直接调用操作系统自己的窗口和 GPU 接口绘制界面：macOS 用 Metal，Windows 用 Direct3D 11，Linux 用 Vulkan；机器没有图形设备时，退回自带的 CPU 光栅器。交付物就是一个 Go 程序，hello-world 在各桌面平台上约 **6 MiB**。

<p align="center">
  <img src="docs/images/architecture.webp" alt="Viva 架构：Go 应用声明界面；Viva 框架（gfx、原生窗口、无头与 WebAssembly 宿主、无障碍树）直接通过 macOS、Windows 和 Linux 的系统 API 绘制，没有 GPU 时使用内置 CPU 光栅器。" width="900">
</p>

## 特性

- **体积小，空闲不占 CPU。** 剥离后的 `hello`：macOS 5.7 MiB，Windows 6.2 MiB，Linux（amd64）7.2 MiB。渲染由事件驱动，空闲的窗口没有帧循环、定时器和轮询。
- **原生窗口。** 支持 Cocoa、Win32、原生 Wayland 和 X11 窗口，菜单、托盘图标和密钥存储都用系统自己的。输入法直接在光标处组字，中文、日文、韩文都支持。
- **无障碍。** 同一棵语义树映射到 NSAccessibility、Windows UI Automation 和 Linux AT-SPI，应用不用额外写代码，读屏软件就能工作。
- **116 个组件。** 表单、表格、树、菜单、对话框、图表、日历、文本视图，全部用 Go 写成，有类型、可换主题，源码归你的项目所有。运行时没有反射、`map[string]any` 和样式解析器。每个组件在 [vivaui.dev](https://vivaui.dev/zh/) 都有一页可运行的实时示例。
- **用 `go test` 测界面。** 不开窗口，也不需要显示服务器，就能驱动真实的绘制、路由和焦点规则：按名字点击控件，断言屏幕上显示了什么。
- **热重载并保留状态。** `viva dev` 在保存时重新构建，窗口原地更新。
- **打包与更新。** `viva package` 生成各平台自己的包或安装器；可选的 `update` 包提供 Ed25519 签名的更新。
- **浏览器。** 同一份 Go 代码也能构建 WebAssembly 目标（WebGL2，回退 Canvas2D），与桌面共享组件、输入、文字和无障碍语义。

## Hello, Viva

```go
type model struct{ clicks int }

func (m *model) page() {
	ui.Column().Fill().Pad(24).Gap(12).Children(func() {
		if ui.Button(fmt.Sprintf("Clicked %d times", m.clicks)).Clicked() {
			m.clicks++
		}
	})
}

func main() {
	m := &model{}
	if err := desktop.Run(app.Config{Title: "Hello", Width: 480, Height: 240}, ui.PageConfig{View: m.page}); err != nil {
		log.Fatal(err)
	}
}
```

页面是读取模型的普通 Go 函数。点击会修改模型，随后的重绘显示新结果。带测试的完整示例在 [`examples/guides/hello`](examples/guides/hello)。

## 快速开始

```sh
brew install vivaui/tap/viva        # macOS, Linux
scoop bucket add vivaui https://github.com/vivaui/homebrew-tap && scoop install viva   # Windows

viva doctor                         # 这台机器准备好了吗？
viva init hello && cd hello
viva dev .                          # 保存文件，窗口就更新
```

不必先装 Go：机器上没有时，`viva` 会下载并校验官方工具链。`viva init` 生成一个可直接运行的项目，包含一个窗口、一个不开窗口就能驱动它的测试、`viva.toml`，以及一份向 AI 编程助手说明编程模型的 `AGENTS.md`。`viva build` 生成发布程序，`viva package` 生成安装包。每个[发布](https://github.com/vivaui/viva/releases)都带预编译压缩包；当前版本是 `v0.7.1`。

环境要求：Go 1.26 或更新（缺失时自动获取）。macOS 需要 Xcode 命令行工具；Linux 需要 Pango 和 Cairo，启动时自动选择原生 Wayland（GTK 3）或 X11（XCB），有 Vulkan 时使用它；Windows 无需额外安装。Viva 在运行时加载系统库，自身不捆绑任何一个。

## 桌面能力

| | |
| --- | --- |
| **窗口** | 多窗口、无边框与自定义标题栏、全屏、Mica 与 Acrylic、文件拖入 |
| **系统** | 原生菜单栏、托盘图标与弹出面板、Dock 角标、系统代理、阻止休眠、音频输出、密钥存储 |
| **网页内容** | 可选的系统网页视图（WKWebView、WebView2、WebKitGTK），与 Viva 自己绘制的界面并排，打开第一个页面时才加载 |
| **诊断与更新** | 结构化 `diagnostics`（不安装 handler 就不写任何内容），以及签名的应用内更新 |

## 了解更多

- [vivaui.dev](https://vivaui.dev/zh/)：指南、API 参考和每个组件的实时预览，有中英双语
- `go run ./cmd/showcase`：在这份检出里原生运行组件目录
- [docs/](docs/README.md)：无障碍、Web 部署、基准和平台 conformance

Viva 面向 macOS、Windows 和 Linux 桌面，并通过 WebAssembly 支持浏览器。移动端不是目标，桌面性能也不会为它让步。

## 参与贡献

欢迎 Bug 报告、平台发现和文档修正，见 [CONTRIBUTING.md](CONTRIBUTING.md)。安全问题走 [SECURITY.md](SECURITY.md)，绝不要开公开 Issue。

<a href="https://github.com/vivaui/viva/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=vivaui/viva&max=300&columns=15" alt="Contributors" />
</a>

<a href="https://linux.do"><img src="https://img.shields.io/badge/LINUX%20DO-Community-blue" alt="LINUX DO" /></a>

## 许可证

Apache License 2.0。见 [LICENSE](LICENSE) 和 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
