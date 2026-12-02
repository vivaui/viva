# Windows: windows share one Direct3D device and text rasterizer

## Change

Every window used to make its own Direct3D 11 device and its own
DirectWrite/Direct2D text rasterizer. Windows now draw with one device per
driver (hardware or WARP) and one rasterizer. Each window still has its own swap
chain, pipeline objects and textures. The device and the rasterizer close with
the last window. A window whose device is lost moves to a new one without taking
the device the others draw with. When no window has drawn text for the idle trim
delay, an idle trim also gives back the rasterizer's scratch bitmaps (up to
8 MB each). The offscreen renderer keeps a device and rasterizer of its own.

## Environment

- Physical Windows 11 (26100), Intel Iris Xe, 2880x1800 at 200% scale.
- An application with a main window and a second, ordinary top-level window
  (an SSH client's file transfer window), measured 25 s after each step.
- Process private working set (what Task Manager shows as memory) and private
  commit, read with `GetProcessMemoryInfo` / `Win32_PerfRawData_PerfProc_Process`.
- Date: 2026-12-02.

## Device cost on its own

A program that only calls `D3D11CreateDevice` (hardware, BGRA support) on this
machine: the first device adds 23 MB private working set and 47 MB commit, and
each further one adds 12 MB private working set and 20–30 MB commit.

## Results

| Step | Before | After |
|---|---|---|
| Main window, one terminal | 84.9 MB / 166 MB commit | 79.1 MB / 160 MB commit |
| Second window opened | 144.5 MB / 243 MB commit (+59.6 MB) | 101.1 MB / 188 MB commit (+22.0 MB) |
| Second window closed | 97.9 MB | 96.1 MB |
| Second window opened again | 148.5 MB / 247 MB commit | 99.6 MB / 207 MB commit |

The Go heap is part of these numbers and is about the same in both builds. A
second window's own swap chain sits in GPU memory, which on this integrated GPU
is not part of the process's private working set.

## Not measured

Discrete GPUs, WARP-only machines and 100% scale were not measured. On WARP the
swap chains and textures are in process memory, so a second window still costs
its own buffers there.
