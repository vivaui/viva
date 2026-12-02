# CPU renderer: offscreen frames and a window without Metal

Measured 2026-12-01. The CPU renderer (`internal/raster`, driven by
`internal/softscene`) draws a window on a macOS machine with no Metal device and
draws headless screenshots on any machine with `VIVA_SOFTWARE_RENDERING=1`. The
numbers below say what a frame costs; they are evidence for budgets, not a
comparison across machines.

## Machines

| Machine | Renderer | Notes |
| --- | --- | --- |
| Apple M2 Pro (macOS 15, arm64) | CPU, headless | Development host |
| Intel macOS 14.8.5 virtual machine (4 vCPU) | CPU, headless and window | VMware SVGA, no Metal device; the case the fallback exists for |

## Offscreen frames

The benchmarks render a 1000x700 logical-pixel scene at scale 1 and include the
pixel copy `Render` returns. They run on the development host:

```sh
go test -tags vivahead ./internal/platform/darwin -run '^$' \
  -bench 'BenchmarkCPUOffscreen' -benchtime 2s -count=2
```

| Scene | Contents | M2 Pro | Intel VM |
| --- | --- | --- | --- |
| Page | 200 rectangles, 20 proportional labels | 0.48 ms | 1.2–1.5 ms |
| Terminal | 1 rectangle, 40 fixed-pitch lines | 1.67 ms | 3.0 ms |

The benchmarks report 2.8 MB and one allocation per frame: the copy of the
canvas `Render` returns. Painting a steady frame allocates nothing; the scene
keeps each label's picture while its content and scale are unchanged.

On the Intel VM the same scenes were also timed with a small program built from
the same package, sixty steady frames per run:

| Scene | Create | First frame | Steady frame |
| --- | --- | --- | --- |
| Page | 0.06–0.43 ms | 1.7–2.5 ms | 1.21–1.53 ms |
| Terminal | 0.35–0.66 ms | 4.8–6.5 ms | 2.96–3.03 ms |

The first steady run on a cold process took 23 ms for its first frame; later runs
showed the numbers above.

## A window without Metal

A Motty window at 1400x900 logical pixels (1x) was driven on the Intel VM while
the app printed the time each present took, split into painting the damaged
region and handing the canvas to the view. The app decides when to redraw, so
present intervals here are its pacing, not a renderer limit: it coalesces
terminal output and repaints the caret every ~530 ms.

| Stretch | Presents | Present time p50 | p95 | max | Paint p50 |
| --- | --- | --- | --- | --- | --- |
| Terminal output and typing | 29 | 3.7 ms | 7.2 ms | 16.8 ms | 1.7 ms |
| Scrollback scrolling | 9 | 3.3 ms | 3.4 ms | 4.2 ms | 1.2 ms |

Present time is paint plus building the layer's image and copying the damaged
rectangle into it. A frame of this size (1.26 M device pixels) stays within a
60 Hz budget on a 4-vCPU virtual machine without a GPU.

## Headless end to end

The `-tags vivahead` build of Motty renders on the same Intel VM without Metal:
`texts`, `layout` and `shot` at scale 2 (2800x1800) returned the window's scene
and a screenshot identical in structure to the window's.

## Limits

- The Intel VM has four cores and no GPU; its numbers do not describe a
  supported Mac.
- The window probe was a temporary instrumentation of the present path. It
  measures paint and presentation, not compositor latency or input-to-screen
  delay.
- Offscreen numbers include the screenshot copy; a window does not pay it.
