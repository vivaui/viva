# C ABI platform validation

This document records the native-architecture platforms, toolchains and
commands used to validate the experimental 64-bit C ABI in `capi/`. The results
below were recorded against the primary C client (`viva_client.c`), built for
the host platform, loaded from the test process and run against both backends:
purego (default) and cgo (`-tags capi_cgo`).

## Platforms and toolchains

| Platform | Host | Go | C compiler |
| --- | --- | --- | --- |
| macOS arm64 | Apple silicon Mac, macOS 27.4 (host) | go1.27.4 darwin/arm64 | Apple clang 21.0.0 (arm64-apple-darwin27.4.0) |
| Linux arm64 | Debian 12 (bookworm) aarch64, native arm64 container (OrbStack) | go1.26.12 linux/arm64 | gcc 12.2.0 (Debian 12.2.0-14+deb12u1) |
| Windows amd64 | Real Windows machine, Windows 10.0.26300 amd64, Git Bash (MINGW64) | go1.27.4 windows/amd64 | gcc 16.2.0 (MinGW-W64 x86_64-msvcrt-posix-seh, Brecht Sanders) |

No emulation was used for any result above. Linux ran on the container's
native `aarch64`; Windows was an x64 machine.

## Commands and results

All platforms, with `GOFLAGS=-p=2`:

```sh
sh capi/test.sh
go test -count=1 ./capi/...
```

On Windows these were run from Git Bash (`MINGW64_NT`); `CC` was unset and
`capi/test.sh` and `buildClient` default to `gcc` there. `capi/test.sh`'s
`native_path` helper converts MSYS temporary paths with `cygpath -m` so
Windows-native `go` and `gcc` receive `C:/...` paths, while `buildClient` runs
inside Windows-native Go where `os.MkdirTemp` already produces native Windows
paths.

| Platform | `sh capi/test.sh` | `go test ./capi/...` | Backend metadata |
| --- | --- | --- | --- |
| macOS arm64 | exit 0, purego and cgo pass | `ok github.com/vivaui/viva/capi` | `purego callbacks=1`, `cgo callbacks=0`, sizes `[32 48 16 24]` |
| Linux arm64 | exit 0, purego and cgo pass | `ok github.com/vivaui/viva/capi` | `purego callbacks=1`, `cgo callbacks=0`, sizes `[32 48 16 24]` |
| Windows amd64 | exit 0, purego and cgo pass | `ok github.com/vivaui/viva/capi` | `purego callbacks=1`, `cgo callbacks=0`, sizes `[32 48 16 24]` |

In every run the generated-file check (`go run ./capi/cmd/capigen -root . -check`)
reported no diff, and the client library sha256 was identical before and after
each backend run (`VIVA_CAPI_CLIENT_UNCHANGED=true`). The client file name is
`libviva_client.dylib` on macOS, `libviva_client.so` on Linux and
`libviva_client.dll` on Windows.

## Linux: graphics dependencies

A bare Go container passes the API, lifecycle, layout and generator tests but
fails the three pixel tests in `style_test.go` because the headless renderer
needs Vulkan and Pango, and the error is not `ErrNoRenderer`. The following
packages made the full suite pass on Debian 12 arm64:

```sh
apt-get install -y --no-install-recommends \
  libpango-1.0-0 libpangocairo-1.0-0 libpangoft2-1.0-0 libcairo2 \
  libvulkan1 mesa-vulkan-drivers fonts-dejavu-core
```

This is a test-environment prerequisite, not a code defect; `style_test.go`
already skips only when the renderer reports `ErrNoRenderer`.

## Windows notes

- `purego.NewCallback` on Windows delegates to `syscall.NewCallback`, which
  requires a function with one pointer-sized (`uintptr`) result. The Windows
  backend returns `uintptr` from `pureDispatch` (the `VivaStatus` value in the
  low 32 bits, which is what a C caller reading `int32` sees); the Unix backend
  returns `int32`. The ABI and status values are unchanged.
- The test harness supports Windows alongside Unix. `loader_windows_test.go`
  loads the DLL with `LoadLibrary`/`GetProcAddress`/`FreeLibrary`
  (`golang.org/x/sys/windows`) and calls plugin exports through
  `purego.SyscallN`. `capi/test.sh` and `buildClient` produce Windows DLLs with
  `-shared`, default to `gcc` on MINGW/MSYS/CYGWIN and include `windows` in the
  test build tags; `capi/test.sh`'s `native_path` converts MSYS temporary paths
  with `cygpath -m` for Windows-native Go and gcc (while `buildClient` runs in
  native Go and receives native paths from `os.MkdirTemp`).

## CI vs manual coverage

- **CI (`.github/workflows/ci.yml`)**:
  - Linux (`test` job, `ubuntu-latest`): includes `github.com/vivaui/viva/capi`
    via `.github/scripts/test-packages.sh`, installs the Vulkan/Pango runtime
    dependencies for pixel-parity tests, and runs `sh capi/test.sh`
    (`capigen -check`, `purego` and `-tags capi_cgo` against the same compiled
    shared libraries).
  - macOS (`darwin` job, `macos-latest`): runs `sh capi/test.sh` (both backends
    and `capigen -check`) plus `go test -tags vivahead ./capi/ -count=1` for
    offscreen pixel parity.
- **Manual only (not gated by CI)**:
  - Windows amd64 (`sh capi/test.sh` and `go test ./capi/...`), Linux arm64
    container runs, and the frame/list/memo benchmarks in `capi/BENCHMARKS.md`.

## Notes and limits

- Calling convention: `viva.h` declares `VIVA_CALL` as `__cdecl` on Windows.
  On x64 Windows there is a single ABI, and both backends and the MinGW-built
  DLL interoperated with it in these runs.
- Plugin exports on Windows: `VIVA_PLUGIN_EXPORT` in `viva.h` expands to
  `__declspec(dllexport)` on Windows and `visibility("default")` on GCC/clang
  elsewhere, so plugins export `viva_plugin_open` and their own functions on
  toolchains that do not auto-export (for example MSVC). The C test clients use
  it; the MSVC target path was checked with `clang --target=x86_64-pc-windows-msvc
  -fsyntax-only`, not run on Windows. `VIVA_API` is still empty on Windows
  unless `VIVA_BUILDING_HOST` is defined.
- Targets are 64-bit only; 32-bit targets are unsupported and untested.
- Not validated: Windows arm64, MSVC, macOS x86_64, and Linux distributions
  other than Debian 12 arm64. Windows was verified on a real machine, not in
  CI.
