---
title: Build and package
summary: viva.toml, reproducible release builds, hot reload during development, and installers for each desktop.
order: 12
group: distribute
---

The `viva` command builds, packages and develops applications. It is development tooling: nothing in it is linked into your program.

Install it once, then run it from your project. Pick whichever fits your machine:

| Where | Command |
| --- | --- |
| macOS, Linux | `brew install vivaui/tap/viva` |
| Windows | `scoop bucket add vivaui https://github.com/vivaui/homebrew-tap`, then `scoop install viva` |
| Any system | Download the archive for your platform from the [releases page](https://github.com/vivaui/viva/releases), check it against `SHA256SUMS`, and put `viva` on your `PATH`. |
| You already use Go | `go install github.com/vivaui/viva/cmd/viva@latest` |

Prebuilt archives and the Homebrew and Scoop packages start with `v0.1.3`; for `v0.1.2` and earlier use `go install`.

```sh
viva version           # what you installed
viva doctor            # is this machine ready to build?
viva help              # every command
viva help package      # one command's flags
```

### You do not need Go installed first

`viva build`, `viva dev` and `viva init` run the `go` tool. When there is none, or it is older than Go 1.26, viva downloads the official toolchain once into your user cache (`~/Library/Caches/viva/go` on macOS, `~/.cache/viva/go` on Linux, `%LocalAppData%\viva\go` on Windows), checks it against the SHA-256 that go.dev publishes, and uses it for its own commands only. It says so before it downloads. Your `PATH` and any Go you installed are left alone. Three environment variables control it:

- `VIVA_GO` names a `go` binary, or a Go installation directory, to use instead.
- `VIVA_GO_DOWNLOAD=0` forbids downloading; viva then stops with instructions instead.
- `VIVA_GO_MIRROR` is the download index to use instead of `https://go.dev/dl/`, for example `https://golang.google.cn/dl/`.

The download uses `HTTPS_PROXY` like any Go program. macOS requires the Xcode command-line tools. On Linux, `viva doctor` checks GTK 3 for native Wayland, XCB for X11 and the optional Vulkan loader.

### Pin viva to the project

The recipes `viva add` writes come with the command, so the command and the Viva your project requires should be the same version. `viva init` therefore adds a `tool` line to `go.mod`, and `go tool viva` runs exactly the version the project pins; upgrading Viva upgrades the command with it, and CI needs no separate install:

```sh
go tool viva add --out ./components button
go get -tool github.com/vivaui/viva/cmd/viva@v0.6.5   # pin an existing project
```

`viva doctor` and `viva add` warn when the command in your `PATH` and the project disagree.

## viva.toml

`viva build` and `viva package` read an optional `viva.toml` next to your `go.mod`:

```toml
[app]
name = "Notes"                 # shown in the menu bar; names the .app
id = "dev.example.notes"       # bundle identifier
version = "0.1.0"
executable = "notes"           # default: the name, lowercased
package = "./cmd/notes"        # the main package to build
icon = "assets/icon.png"       # PNG, square, 128 px or more (1024 recommended), or .icns

[web]
package = "."                      # the main package that calls app.RunCanvas builds for the browser too; name another when the app uses native-only code

[build]
tags = []                      # build tags for every target
out = "build"

[mac]
min_system = "12.0"            # the macOS the program is compiled for; default and floor 12.0
category = "public.app-category.productivity"
entitlements = "app.entitlements"   # optional: signed into the bundle with the hardened runtime

[linux]
comment = "Take notes"
keywords = ["notes", "text"]

[linux.locales.zh_CN]
name = "笔记"
comment = "记录笔记"
keywords = ["笔记", "文本"]
```

The file is decoded strictly. An unknown table or key, a duplicate or a value of the wrong type is an error that names the line, so a typo never changes what gets built. `[mac.dmg]` shapes the window the `.dmg` opens in: `background` (a PNG, tagged 144 dpi for a 2x picture; its size in points is the window's size), `icon_size`, and `app_position` / `applications_position` as `[x, y]` points from the window's top left to an icon's middle. Without it the image opens in a 540×380 window with a plain light ground and an arrow from the application to the Applications shortcut. There are also `[mac.info]` for extra `Info.plist` strings, `[windows]` (publisher, install scope, URL) and `[linux]` (menu category, comment, maintainer, Debian dependencies, Arch dependencies, keywords) for the installers.

To translate the Linux application menu, add a `[linux.locales.<locale>]` table for each locale. Translate any subset of the fields. Keep the default `name` in `[app]` and the defaults for any translated `comment` or `keywords` in `[linux]`. The translations apply only to the `.desktop` file.

## Release builds

```sh
viva build                                  # a macOS program in build/ (target darwin, arm64, by default)
viva build --target linux --arch amd64
viva build --target linux --arch loong64     # Linux LoongArch
viva build --target windows --arch amd64
viva build --target web                     # build/web/: program, loader, index.html
```

A release build uses `-trimpath`, strips symbols and fixes the build ID, so the same sources give the same bytes. It reports the size of the program on its own, apart from anything around it. macOS programs are compiled for `min_system`, not for the macOS of the machine building them. Windows release builds use the GUI subsystem; `--debug` keeps symbols and the console.

## Packaging

For a prerelease, set `[app] version` to e.g. `1.2.0-rc.1`, or run `viva package --app-version 1.2.0-rc.1` to override the package metadata for one build. Pass the same full version to your update client and to `viva feed -version`. Prerelease identifiers use letters and digits separated by dots. macOS and Windows store the numeric base in their native numeric fields; the complete version is available in the macOS `VivaUpdateVersion` key and the Windows product version string. Debian and RPM use `~` before the suffix so the prerelease sorts before the final version. Arch uses `pkgver=1.2.0pre.rc.1` so pacman offers the final release as an upgrade. The archive keeps its original version.

```sh
viva package                                    # build/Notes.app
viva package --format app,zip,dmg
viva package --target windows --format nsis,zip
viva package --target linux --format tar.gz,deb
viva package --target linux --format tar.gz,pkgbuild --pkgbuild-url https://example.com/downloads/notes-1.0.0-linux-x86_64.tar.gz
viva package --program ./notes-signed           # package an executable you built or signed yourself
```

| Target | Formats |
| --- | --- |
| macOS | `.app`, reproducible `.zip`, `.dmg` |
| Windows | NSIS installer (needs `makensis`), or `.zip` |
| Linux | `tar.gz` with an install script, `.deb`, or a `PKGBUILD` with its `.SRCINFO` for an Arch binary package |

A `PKGBUILD` installs the program under `/opt/<name>-bin`, links it into `/usr/bin`, and installs the menu entry, icon and document types; it never builds anything, so it needs no Arch machine to write. The `tar.gz` is its source: by default makepkg looks for it beside the `PKGBUILD`, and `--pkgbuild-url` gives the address of the released archive instead (the `tar.gz::<url>` form, so the file keeps its name). Write each architecture into its own directory, as `PKGBUILD` is one file per directory. Set `[linux] arch_depends` for libraries the application needs beyond the GTK 3, XCB, Pango, Cairo and fontconfig packages Viva lists by default. The `.deb` and RPM recommend the cursor theme library and the Vulkan loader — pointers that follow the desktop's cursor theme and size, and GPU acceleration — and the PKGBUILD lists them as optdepends, installed on request.

**Signing is optional.** With nothing configured nothing is signed: macOS blocks a downloaded bundle and Windows SmartScreen warns about the installer. `--program` exists so you can build, sign, and then package that exact executable yourself.

On macOS `viva package` can sign and notarize for you. It signs only when an identity is given, and everything secret comes from the environment, never from `viva.toml` or the command line:

| Variable | Meaning |
| --- | --- |
| `APPLE_SIGNING_IDENTITY` | the identity to sign with (`Developer ID Application: …` or its hash); `-` signs ad hoc, which only the Mac that made it accepts. `--sign-identity` overrides it |
| `APPLE_CERTIFICATE`, `APPLE_CERTIFICATE_PASSWORD` | a base64 `.p12` imported into a temporary keychain of its own, for a CI machine; its identity is used if none is named |
| `APPLE_NOTARY_PROFILE` | a profile made by `xcrun notarytool store-credentials` |
| `APPLE_API_KEY`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER` | an App Store Connect API key (path to the `.p8`) |
| `APPLE_ID`, `APPLE_PASSWORD`, `APPLE_TEAM_ID` | an Apple ID with an app-specific password |

The bundle is signed with the hardened runtime and a secure timestamp (and `[mac] entitlements`, or `--entitlements`), then verified. With notarization credentials as well, a `.dmg` is signed, submitted, waited for and stapled; a bundle without a `.dmg` is submitted as a zip and the ticket stapled to the bundle before it is zipped. A rejection fails the run with the reasons Apple gives. `--notarize` makes missing credentials an error instead of a skipped step, and `--no-sign` skips everything on a machine that is set up for it. 

On Windows the program and the installer are signed with Authenticode when a certificate is configured, again only from the environment: `WINDOWS_CERTIFICATE_FILE` (a `.pfx`) or `WINDOWS_CERTIFICATE` (the same, base64) with `WINDOWS_CERTIFICATE_PASSWORD`, and `WINDOWS_TIMESTAMP_URL` (an RFC 3161 server, DigiCert's by default). The signing is done by `osslsigncode`, which runs on any host (`brew install osslsigncode`, `apt install osslsigncode`), or by `signtool` on Windows. A certificate whose key stays in a hardware token or a cloud service, such as Azure Trusted Signing, cannot be a file: give `--sign-command` (or `WINDOWS_SIGN_COMMAND`) a command that signs `{file}` in place, for example `--sign-command 'mysigner --file "{file}"'`. It is split into words at blanks (double quotes group) and run without a shell. A program you supply with `--program` is used as it is, signed or not; the installer built around it is still signed. `--no-sign` skips all of it. Linux packages are not signed. The Homebrew build of `makensis` on Apple silicon crashes, so build Windows installers on Linux or Windows.

### Windows 7 x64 portable ZIP

Use a version of Viva that includes the [Windows 7 compatibility changes](https://github.com/vivaui/viva/commit/6db0e0fe750d7e4006015565744eee84a626dc0b). The target needs Windows 7 SP1 x64 and the [KB2670838 Platform Update](https://www.microsoft.com/en-us/download/details.aspx?id=36805). Current official Go releases leave Windows 7 unsupported, so this build uses the [XTLS patch](https://github.com/XTLS/go-win7).

Run this on a Linux CI runner with official Go 1.26.12 installed. This example pins Go 1.26.12 and a tested patch revision. Your application's `go.mod` must work with that Go version. Review the patch and update both checksums when changing Go versions.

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

`VIVA_GO` applies to the final packaging command. Give this archive a `-win7` suffix when publishing it alongside the regular Windows ZIP. Users extract it and run the included executable. Verify your own application's features and dependencies on Windows 7.

### Kylin Desktop and UnionTech UOS

For desktop editions that use Debian packages, run `dpkg --print-architecture` on the target first, then build the matching `.deb`. Use this loop when shipping several architectures.

```sh
for arch in amd64 arm64 loong64; do
  viva package --target linux --arch "$arch" --format deb -o build/deb || exit
done
```

Declare any application-specific system dependencies in `[linux] depends` in `viva.toml`. Use `dpkg-deb -f <package-file> Architecture Depends` to inspect the package metadata, then verify dependencies, installation and startup on the target desktop version. The amd64 Viva Gallery package passed a simulated install and launched from its extracted files on Kylin V10 SP1 and UOS Desktop 20 Professional.

On LoongArch, check the package architecture name and the ABI. `--arch loong64` writes `Architecture: loong64` and uses upstream Go's LoongArch LP64D ABI. For a distribution with a different package architecture name or an older ABI, use its vendor toolchain and packaging specification. Store submission also follows the vendor's packaging and signing requirements.

## Hot reload

```sh
viva dev ./cmd/notes
```

`viva dev` rebuilds on change and swaps the worker process while the window and its state stay. The reload machinery is development-only: release builds do not link it.
