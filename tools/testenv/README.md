# Test environment

`tools/testenv` wraps shared Linux desktops used for real-window and platform
tests. Each target runs the same harness on its own desktop session.

The desktops live on a local network and their control APIs have no
authentication. Use them for throwaway work and keep credentials, keys and
personal files out of the test environments.

Set each target's control API URL in `tools/testenv/local.sh`, which git ignores.
The scripts source that file and use the configured URL directly. Keep the
corresponding noVNC and VNC addresses there for manual desktop checks.

Windows is not part of this harness. Run the Windows build on a real Windows
machine and record what was not automated.

## Targets

| Target | Desktop | API URL variable |
| --- | --- | --- |
| `linux` | Default Linux desktop | `VIVA_LINUX_ENV` |
| `kylin` | Kylin Desktop V10 SP1 (2503), UKUI/X11, x86_64 | `VIVA_KYLIN_ENV` |
| `uos` | UnionTech UOS Desktop 20 Professional (1070), DDE/X11, x86_64 | `VIVA_UOS_ENV` |

Each prefix (`VIVA_LINUX`, `VIVA_KYLIN`, `VIVA_UOS`) accepts the same settings.
`_GOARCH` defaults to `amd64`, `_DISPLAY` to `:0`, and `_RUNTIME_DIR` to
`/run/user/1000`. Set `_XAUTHORITY` when the desktop uses an X authorization
file. For the Kylin and UOS sessions, set it to `/home/user/.Xauthority`, set
`_XMODIFIERS` to `@im=fcitx` and set `_GTK_IM_MODULE` to `fcitx`.

## HTTP API

The machine serves:

- `POST /execute` with JSON `{"command": [...], "shell": false}`
- `POST /setup/upload` with form fields `file_path` and `file_data`
- `GET /screenshot`, returning a 1920x1080 PNG

Calls are synchronous and cut off after about a minute. Start long work in the
background and read its log. Disk changes persist until the environment is
recreated.

Cross-compile on the build machine with `GOOS=linux` and `CGO_ENABLED=0`, then
upload and run on the desktop. Use the target's `_GOARCH` for the build.

## Commands

```sh
tools/testenv/exec.sh kylin 'command'
tools/testenv/upload.sh uos LOCAL REMOTE
tools/testenv/screenshot.sh uos out.png
tools/testenv/go-test.sh kylin ./internal/pkg [flags]  # cross-compile tests, run them there
```

`tools/visualparity/run_all.sh` uses the default `linux` target and
`VIVA_LINUX_ENV`.

## Linux notes

- `go-test.sh` and `tools/conformance/run.sh` inject the configured desktop
  settings and use the session bus socket in the selected runtime directory.
  `exec.sh` runs the given command with the API service's environment.
- Vulkan drivers vary by desktop. The private `/tmp/viva-vulkan` copy is used
  when present on amd64. Set `VIVA_SOFTWARE_RENDERING=1` in the remote process
  to exercise the CPU renderer explicitly.

## Platform conformance

`tools/conformance/run.sh kylin` and `tools/conformance/run.sh uos` build and run
`cmd/viva-conformance` on the named desktop. `all` runs the Mac and default
`linux` targets. See [`docs/conformance.md`](../../docs/conformance.md) for the
scenarios and manual checks.
