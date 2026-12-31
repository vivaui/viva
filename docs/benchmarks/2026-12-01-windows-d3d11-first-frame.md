# D3D11 memory and timing at Motty's first frame on Windows

With a fresh Motty profile on an Intel Iris Xe, changing how Viva uploads
rectangles, constants and label textures reduced the median private working
set immediately after the first `Present` from **118.66 MiB to 56.05 MiB**.
At entry to the renderer for that scene, both builds used about 44.3 MiB.

Both builds used [Motty `2aab32b6`](https://github.com/t8y2/motty/commit/2aab32b627b2352ef405ffbd630e2f85eea83a5e).
The table compares Viva main (`db30adab`) with the upload change (measured
as `7fbfb134`, with the same source tree as `32156655`).
All values are per-build medians. Each interval is calculated per launch before
taking its median.

The benchmark compared D3D11's `UpdateSubresource` with the reusable upload
buffer and mapped writes. Viva now uses the latter by default. A Windows
window can select `UpdateSubresource` by setting
`config.D3D11LegacyUploads = true` before opening. Each window keeps the
requested policy through device recovery.

| Timing, 16 pairs | Main | Optimized |
| --- | ---: | ---: |
| Process creation to first scene entering the renderer | 706.30 ms | 680.61 ms |
| Scene entry to first DXGI `Present` call | 29.20 ms | 21.87 ms |
| Time inside the first `Present` call | 2.20 ms | 2.00 ms |
| Scene entry to first successful `Present` return | 31.52 ms | 23.87 ms |
| Process creation to first successful `Present` return | 738.29 ms | 702.25 ms |

The scene-to-return interval was shorter in 15 of 16 pairs. The median of the
paired reductions was 8.37 ms. Total startup was shorter in 12 of 16 pairs,
with individual differences ranging from 212.66 ms faster to 59.56 ms slower.
Much of the difference in total startup preceded the first scene.

| Memory, 8 separate pairs | Main | Optimized |
| --- | ---: | ---: |
| Private working set at scene entry | 44.29 MiB | 44.30 MiB |
| Private working set at first `Present` return | 118.66 MiB | 56.05 MiB |
| Private working set increase over that interval | 74.26 MiB | 11.29 MiB |
| Private committed memory at first `Present` return | 185.17 MiB | 122.90 MiB |
| Go heap bytes allocated over the interval | 2.39 MiB | 2.39 MiB |
| Go heap allocations over the interval | 762 | 761 |

The optimized build used 61.44–64.70 MiB less private working set at first
`Present` return in each of the eight pairs.

## Measurement method

- Windows 10 22H2 (build 19045), windows/amd64, Go 1.26.11, Intel Iris Xe
  driver 27.20.100.9664. Each launch used D3D11 hardware and DirectComposition.
  The first draw in every run was 1400 × 900, with 4,503 rectangles and 21 labels.
- Build the same Motty checkout with each Viva revision, using
  `go build -buildvcs=false -trimpath -ldflags=-H=windowsgui ./cmd/motty`.
  Use the same probes in both builds. For each launch, use a fresh empty
  `MOTTY_DATA_DIR` and show the window with `SW_SHOWNOACTIVATE`. Leave OS
  caches warm. In each batch, warm up each build once and then alternate the
  order of the two builds in consecutive pairs.
- Record `time.Now()` at the first nonempty window scene entering
  `renderer.apply`, immediately before the swap chain's `Present` call in
  `renderer.presentWithSync`, and immediately after it succeeds. Use the
  creation time from `GetProcessTimes` for elapsed time since process creation.
  The endpoint measures submission to DXGI. Display scanout occurs separately.
- In a separate batch, read `PROCESS_MEMORY_COUNTERS_EX2.PrivateWorkingSetSize`
  and `PrivateUsage` with `K32GetProcessMemoryInfo` at scene entry and at
  `Present` return. Read `runtime.MemStats.TotalAlloc` and `Mallocs` at the same
  points. Keeping these reads out of the timing batch avoids timing their overhead.

[Per-launch data in nanoseconds, bytes and allocation counts](./2026-12-01-windows-d3d11-first-frame.csv).
Pair 0 in each batch contains the excluded warm-ups. Position gives the run
order within a pair.
