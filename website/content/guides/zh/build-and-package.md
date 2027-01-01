---
title: 构建与打包
summary: viva.toml、可复现的发布构建、开发期热重载，以及各桌面平台的安装包。
order: 12
group: distribute
---

`viva` 命令负责构建、打包和开发应用。它是开发工具：里面没有任何东西会链接进你的程序。

安装一次，然后在项目里运行。选适合你机器的方式：

| 环境 | 命令 |
| --- | --- |
| macOS、Linux | `brew install vivaui/tap/viva` |
| Windows | `scoop bucket add vivaui https://github.com/vivaui/homebrew-tap`，再 `scoop install viva` |
| 任意系统 | 从[发布页](https://github.com/vivaui/viva/releases)下载对应平台的压缩包，用 `SHA256SUMS` 校验，把 `viva` 放进 `PATH`。 |
| 已经在用 Go | `go install github.com/vivaui/viva/cmd/viva@latest` |

预编译压缩包以及 Homebrew、Scoop 包从 `v0.1.3` 起提供；`v0.1.2` 及更早版本请用 `go install`。

```sh
viva version           # 当前安装的版本
viva doctor            # 这台机器能不能构建？
viva help              # 所有命令
viva help package      # 某个命令的参数
```

### 不必先装 Go

`viva build`、`viva dev` 和 `viva init` 会调用 `go` 工具。找不到 Go，或者版本低于 Go 1.26 时，viva 会把官方工具链下载一次到用户缓存目录（macOS 是 `~/Library/Caches/viva/go`，Linux 是 `~/.cache/viva/go`，Windows 是 `%LocalAppData%\viva\go`），用 go.dev 公布的 SHA-256 校验，并且只给它自己的命令使用。下载前它会先告诉你。你的 `PATH` 和已经装好的 Go 都不会被改动。三个环境变量可以控制它：

- `VIVA_GO` 指向一个 `go` 可执行文件或 Go 安装目录，改用它。
- `VIVA_GO_DOWNLOAD=0` 禁止下载；此时 viva 会停下并给出说明。
- `VIVA_GO_MIRROR` 是代替 `https://go.dev/dl/` 的下载索引，例如 `https://golang.google.cn/dl/`。

下载和任何 Go 程序一样遵循 `HTTPS_PROXY`。macOS 需要 Xcode 命令行工具。Linux 上的 `viva doctor` 会检查原生 Wayland 用的 GTK 3、X11 用的 XCB 和可选的 Vulkan 加载库。

### 把 viva 固定在项目里

`viva add` 写出的配方随命令一起发布，所以命令和项目所依赖的 Viva 应该是同一个版本。`viva init` 因此会在 `go.mod` 里加一行 `tool`，`go tool viva` 运行的就是项目锁定的那个版本；升级 Viva 时命令一起升级，CI 也不需要另外安装：

```sh
go tool viva add --out ./components button
go get -tool github.com/vivaui/viva/cmd/viva@v0.6.5   # 给已有项目锁定
```

`PATH` 里的命令和项目版本不一致时，`viva doctor` 和 `viva add` 会提醒。

## viva.toml

`viva build` 和 `viva package` 会读取 `go.mod` 旁边可选的 `viva.toml`：

```toml
[app]
name = "Notes"                 # 显示在菜单栏；也是 .app 的名字
id = "dev.example.notes"       # 包标识符
version = "0.1.0"
executable = "notes"           # 默认：名称的小写形式
package = "./cmd/notes"        # 要构建的 main 包
icon = "assets/icon.png"       # 正方形 PNG，至少 128 px（建议 1024），或 .icns

[web]
package = "."                      # 调用 app.RunCanvas 的 main 包也能编译到浏览器；应用用到仅限原生的代码时，改填另一个入口

[build]
tags = []                      # 所有目标共用的构建标签
out = "build"

[mac]
min_system = "12.0"            # 程序针对的 macOS 版本；默认值与下限都是 12.0
category = "public.app-category.productivity"
entitlements = "app.entitlements"   # 可选：连同 hardened runtime 一起签进应用包

[linux]
comment = "Take notes"
keywords = ["notes", "text"]

[linux.locales.zh_CN]
name = "笔记"
comment = "记录笔记"
keywords = ["笔记", "文本"]
```

文件按严格模式解析。未知的表或键、重复项、类型错误的值，都会报出带行号的错误，所以拼写错误不会悄悄改变构建结果。`[mac.dmg]` 决定 `.dmg` 打开时的窗口样子：`background`（PNG，2x 图片标 144 dpi；其点数尺寸就是窗口尺寸）、`icon_size`，以及 `app_position` / `applications_position`（`[x, y]`，从窗口左上角到图标中心的点数）。不设置时镜像以 540×380 的窗口打开，底色为浅色，并画有从应用指向 Applications 的箭头。另外还有用于额外 `Info.plist` 字符串的 `[mac.info]`，以及供安装包使用的 `[windows]`（发布者、安装范围、网址）和 `[linux]`（菜单分类、说明、维护者、Debian 依赖、Arch 依赖、关键字）。

要翻译 Linux 应用菜单，为每种语言或地区添加一个 `[linux.locales.<locale>]` 表。可以只翻译部分字段。默认名称 `name` 放在 `[app]` 中，翻译 `comment` 或 `keywords` 时要在 `[linux]` 中保留对应的默认值。译文只写入 `.desktop` 文件。

## 发布构建

```sh
viva build                                  # build/ 里的 macOS 程序（默认目标 darwin、arm64）
viva build --target linux --arch amd64
viva build --target linux --arch loong64     # Linux LoongArch
viva build --target windows --arch amd64
viva build --target web                     # build/web/：程序、加载器、index.html
```

发布构建使用 `-trimpath`，去除符号并固定 build ID，所以相同的源码得到相同的字节。它会单独报告程序本身的大小，不含周围的其他东西。macOS 程序针对 `min_system` 编译，而不是针对构建机器自己的 macOS。Windows 发布构建使用 GUI 子系统；`--debug` 保留符号和控制台。

## 打包

预发布版可以把 `[app] version` 写成 `1.2.0-rc.1`，也可以用 `viva package --app-version 1.2.0-rc.1` 只覆盖本次打包的元数据。客户端检查更新时使用同一个完整版本，生成更新源时传给 `viva feed -version`。预发布标识由字母、数字和分隔各段的点组成。macOS 和 Windows 的数字版本字段保存基础版本。完整版本分别写在 macOS 的 `VivaUpdateVersion` 和 Windows 的产品版本字符串中。deb 和 rpm 用 `~` 引出后缀，让预发布版排在同号正式版之前。Arch 将 `pkgver` 写为 `1.2.0pre.rc.1`，这样 pacman 会提示升级到同号正式版。归档文件名保留原始版本。

```sh
viva package                                    # build/Notes.app
viva package --format app,zip,dmg
viva package --target windows --format nsis,zip
viva package --target linux --format tar.gz,deb
viva package --target linux --format tar.gz,pkgbuild --pkgbuild-url https://example.com/downloads/notes-1.0.0-linux-x86_64.tar.gz
viva package --program ./notes-signed           # 打包你自己构建或签名的可执行文件
```

| 目标 | 格式 |
| --- | --- |
| macOS | `.app`、可复现的 `.zip`、`.dmg` |
| Windows | NSIS 安装程序（需要 `makensis`），或 `.zip` |
| Linux | 带安装脚本的 `tar.gz`、`.deb`，或 Arch 二进制包用的 `PKGBUILD` 与 `.SRCINFO` |

`PKGBUILD` 把程序装到 `/opt/<name>-bin`，链接到 `/usr/bin`，并安装菜单项、图标和文档类型；它不构建任何东西，所以写它不需要 Arch 机器。它的源是那个 `tar.gz`：默认 makepkg 在 `PKGBUILD` 旁边找它，`--pkgbuild-url` 则给出已发布归档的地址（写成 `tar.gz::<url>`，保留文件名）。每个架构写到各自的目录，因为一个目录只有一个 `PKGBUILD`。除 Viva 默认声明的 GTK 3、XCB、Pango、Cairo 和 fontconfig 包之外，应用还需要别的库时，用 `[linux] arch_depends` 列出。`.deb` 和 RPM 会推荐光标主题库和 Vulkan 加载库——前者让光标跟随桌面的主题和大小，后者提供 GPU 加速；PKGBUILD 把它们列为 optdepends，按需安装。

**签名是可选的。** 什么都不配置就什么都不签：macOS 会阻止下载的应用包，Windows SmartScreen 会对安装程序给出警告。`--program` 的存在就是为了让你自己先构建、签名，再打包这个确定的可执行文件。

macOS 上 `viva package` 可以替你签名和公证。只有给了身份才签名，所有机密都来自环境变量，从不写进 `viva.toml` 或命令行：

| 变量 | 含义 |
| --- | --- |
| `APPLE_SIGNING_IDENTITY` | 用来签名的身份（`Developer ID Application: …` 或其哈希）；`-` 表示 ad hoc 签名，只有构建它的这台 Mac 认。`--sign-identity` 可覆盖 |
| `APPLE_CERTIFICATE`、`APPLE_CERTIFICATE_PASSWORD` | base64 的 `.p12`，导入到它自己的临时钥匙串，给 CI 机器用；没指定身份时就用其中的身份 |
| `APPLE_NOTARY_PROFILE` | 由 `xcrun notarytool store-credentials` 创建的配置 |
| `APPLE_API_KEY`、`APPLE_API_KEY_ID`、`APPLE_API_ISSUER` | App Store Connect API 密钥（`.p8` 的路径） |
| `APPLE_ID`、`APPLE_PASSWORD`、`APPLE_TEAM_ID` | Apple ID 与专用密码 |

应用包用 hardened runtime 和安全时间戳签名（外加 `[mac] entitlements` 或 `--entitlements`），然后验证。同时有公证凭据时：`.dmg` 会被签名、提交、等待结果并装订票据；没有 `.dmg` 的应用包则打成 zip 提交，票据装订到应用包上之后才压缩。被拒绝时会带着 Apple 给出的原因让这次运行失败。`--notarize` 让缺少凭据变成错误而不是跳过这一步，`--no-sign` 在已配置好的机器上跳过全部。

Windows 上，配置了证书就会用 Authenticode 给程序和安装程序签名，同样只从环境变量读取：`WINDOWS_CERTIFICATE_FILE`（`.pfx` 文件）或 `WINDOWS_CERTIFICATE`（同一个文件的 base64），配合 `WINDOWS_CERTIFICATE_PASSWORD`，以及 `WINDOWS_TIMESTAMP_URL`（RFC 3161 时间戳服务，默认 DigiCert）。签名由 `osslsigncode` 完成，它在任何系统上都能运行（`brew install osslsigncode`、`apt install osslsigncode`），Windows 上也可以用 `signtool`。密钥放在硬件令牌或云服务（例如 Azure Trusted Signing）里的证书无法成为文件：用 `--sign-command`（或 `WINDOWS_SIGN_COMMAND`）给一条原地给 `{file}` 签名的命令，例如 `--sign-command 'mysigner --file "{file}"'`。命令按空格拆成词（双引号用来成组），不经过 shell 直接运行。用 `--program` 提供的程序按原样使用，无论签没签；围绕它构建的安装程序仍会被签名。`--no-sign` 跳过全部。Linux 的包不签名。Apple 芯片上 Homebrew 版的 `makensis` 会崩溃，所以请在 Linux 或 Windows 上构建 Windows 安装程序。

### Windows 7 x64 便携包

使用包含 [Windows 7 兼容改动](https://github.com/vivaui/viva/commit/6db0e0fe750d7e4006015565744eee84a626dc0b) 的 Viva。目标机器须安装 Windows 7 SP1 x64 和 [平台更新 KB2670838](https://www.microsoft.com/en-us/download/details.aspx?id=36805)。当前官方 Go 不支持 Windows 7，这个构建用 [XTLS 补丁](https://github.com/XTLS/go-win7)。

在已安装官方 Go 1.26.12 的 Linux CI 上运行下列脚本。示例锁定 Go 1.26.12 和已验证的补丁版本，应用的 `go.mod` 须能使用这个 Go 版本。升级 Go 时同时核对补丁和两个校验值。

```bash
set -euo pipefail
sdk_dir=$(mktemp -d)
bootstrap_go=$(GOTOOLCHAIN=local go env GOROOT)

(
  cd "$sdk_dir"
  curl -fsSL https://go.dev/dl/go1.26.12.src.tar.gz -o go.tar.gz
  curl -fsSL https://raw.githubusercontent.com/XTLS/go-win7/29851253ae4d399e627e8dbf25db392b3c2706af/go-1-26.diff -o win7.diff
  sha256sum -c <<'SHA256'
7ba849c2d7d0c485c79be44670a3693106e6c16adb373d8d50f92f5bd1003c01  go.tar.gz
006ac13e78c90de189da26edecb088d1a4a6a94f55f39a601ce796328bc29e9c  win7.diff
SHA256
  tar -xzf go.tar.gz
  git -C go apply "$PWD/win7.diff"
  cd go/src
  unset GOROOT GOOS GOARCH
  GOTOOLCHAIN=local GOROOT_BOOTSTRAP="$bootstrap_go" ./make.bash
)

VIVA_GO="$sdk_dir/go/bin/go" GOTOOLCHAIN=local \
  viva package --target windows --arch amd64 --format zip -o build/win7
```

`VIVA_GO` 只对最后一条打包命令生效。发布时给这个 ZIP 加上 `-win7` 后缀，和普通 Windows ZIP 一起提供下载。用户解压后运行内附的 EXE 即可。在 Win7 上验收应用自己的功能和依赖。

### 银河麒麟与统信 UOS 桌面版

给使用 DEB 的桌面版本打包时，先在目标机运行 `dpkg --print-architecture` 确认架构，再构建对应的 `.deb`。同时发布多个架构时可以用这个循环。

```sh
for arch in amd64 arm64 loong64; do
  viva package --target linux --arch "$arch" --format deb -o build/deb || exit
done
```

需要系统库时，在 `viva.toml` 的 `[linux] depends` 中声明 Viva 默认依赖之外的包。可用 `dpkg-deb -f <包文件> Architecture Depends` 核对包头，再在对应版本的桌面上验证依赖、安装和启动。Viva Gallery 的 amd64 包已在银河麒麟 V10 SP1 和统信 UOS 桌面专业版 20 上通过安装模拟和解包启动。

龙芯机型要同时核对包架构名和 ABI。`--arch loong64` 生成 `Architecture: loong64`，使用上游 Go 的 LoongArch LP64D ABI。包架构名不同或使用旧 ABI 的发行版要按其厂商工具链和打包规范构建。应用商店上架还需遵循厂商的打包和签名规范。

## 热重载

```sh
viva dev ./cmd/notes
```

`viva dev` 在文件变化时重新构建，并替换工作进程，窗口和状态保持不变。热重载机制仅用于开发：发布构建不会链接它。
