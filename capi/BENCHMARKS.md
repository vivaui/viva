# C ABI frame benchmarks

Comparative per-frame measurements for the experimental 64-bit C ABI in
`capi/`. These numbers are **manual local snapshots** collected on the machine,
Go version and integrated tree described below — they are **not** run or gated
by CI (see `capi/PLATFORMS.md` for what `.github/workflows/ci.yml` verifies on
every change). Treat them as relative measurements rather than performance
guarantees.

One scene is declared three ways and measured with and without `ui.MemoOn`:

- **go** — the scene declared as plain Go controls.
- **purego** — the same scene declared by a C plugin (`testdata/viva_bench.c`,
  `testdata/viva_bench_memo.c` or `testdata/viva_list_client.c`) mounted on the
  default purego backend (one process-level callback).
- **cgo** — the same C plugin on the `-tags capi_cgo` backend (one exported C
  trampoline).

## Environment and methodology

- Integrated tree: `capi/review-combined` (all 8 slices over base `2b491989`,
  including post-review fixes for scope path isolation, memo hit path deferral,
  icon command caching and Darwin pthread thread-identity lookup).
- Machine: Apple M4 (10 cores), 24 GiB RAM, macOS 27.4, Darwin arm64,
  `go1.27.4 darwin/arm64`.
- Every table reports the median of 3 runs (`-count=3`) with `GOFLAGS=-p=2`.
  Wall-clock times move with host load; allocation counts (`allocs/frame`) and
  allocated bytes (`B/frame`) are deterministic across runs.
- `op` is one painted frame (`ns/op` converted to µs; `B/op` and `allocs/op`
  are per frame).
- **Go vs C string-formatting parity**: in `bench_test.go` and
  `bench_memo_test.go`, the Go reference prebuilds static labels
  (`Row N: item`, `Mark done N`, `Row N`, and `Detail N: tick 0` in `static`
  mode) so Go's static baseline does not pay per-frame `fmt.Sprintf` heap
  allocations while C formats into stack buffers with `snprintf`. In `update`
  and `partial`/`full` modes, the Go reference formats the changing
  `Detail N: tick T` line with `fmt.Sprintf` on the Go heap, whereas C formats
  into a stack buffer and the host copies the borrowed UTF-8 span into Go
  memory per the ABI ownership contract (with bounded reuse in
  `displayTextCache` for the first 128 static display spans).

## Full-scene frame benchmark (`BenchmarkFrame`)

One page, 520×420 logical pixels. The host view is a padded column holding a
`Go tick: N` text (so the host repaints every frame) and 333 rows, each a `Row`
with two texts and one button (`Row N: item`, `Detail N: tick T`,
`Mark done N`):

- **static** — row content does not change between frames. With Memo on, the
  list/slot is declared once and every later frame hits the cache.
- **update** — the tick in the second text changes every frame; the C slot's
  revision is bumped (`Instance.Invalidate`) so Memo misses and redeclares.

`TestBenchSceneParity` verifies that Go and C emit the same 999 labels;
`TestBenchMemoSkipsStaticScene` verifies that static Memo frames skip
redeclaration.

```sh
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkFrame$' -benchmem -count=3 ./capi/
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkFrame$' -benchmem -count=3 -tags capi_cgo ./capi/
```

### Default build (purego backend)

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| static | go | 363.0 | 23 | 1 |
| static | go-memo | 66.6 | 23 | 1 |
| static | purego | 944.4 | 211,598 | 5,222 |
| static | purego-memo | 70.5 | 23 | 1 |
| update | go | 445.1 | 11,054 | 714 |
| update | go-memo | 443.2 | 11,053 | 714 |
| update | purego | 1,027.3 | 212,671 | 5,266 |
| update | purego-memo | 1,068.0 | 212,642 | 5,266 |

### `-tags capi_cgo` build (cgo backend)

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| static | go | 460.7 | 23 | 1 |
| static | go-memo | 87.5 | 23 | 1 |
| static | cgo | 631.8 | 45,530 | 1,222 |
| static | cgo-memo | 87.2 | 23 | 1 |
| update | go | 545.8 | 11,006 | 708 |
| update | go-memo | 558.7 | 10,995 | 707 |
| update | cgo | 741.8 | 46,607 | 1,266 |
| update | cgo-memo | 753.4 | 46,599 | 1,266 |

Observations:

- Static Memo hits cost 23 B and 1 allocation per frame (the host's `Go tick`
  text) in both backends and skip the entire 333-row declaration (~70–87 µs).
- On full uncached declarations (`static/cgo` vs `static/purego`), cgo stays at
  1,222 allocs / 45.5 KB per frame, whereas purego allocates 5,222 allocs /
  211.6 KB per frame. The ~4,000-allocation gap comes from upstream
  `ebitengine/purego`'s per-callback reflection marshaling (`callbackWrap`,
  `reflect.Value.call`, `reflect.unsafe_New`) across 1,333 C→Go `VivaCall`
  invocations per frame.
- On `update`, Memo misses every frame, so `purego-memo` (1,068.0 µs) and
  `cgo-memo` (753.4 µs) are slightly slower than their non-memo counterparts
  (1,027.3 µs and 741.8 µs) due to Memo bookkeeping overhead with zero skips.
- Current host-side optimizations already integrated in this stack:
  - Nested keys use `ui.KeyInt(int(key))` instead of formatting a decimal
    string per keyed child; `elementKeyLabel` caches `"n:0"`..`"n:9"`, and
    `apiMemo` defers path-label formatting until a Memo miss.
  - Display strings in `readDisplayStr` reuse validated copies through a
    bounded 128-entry `displayTextCache`; vector icons reuse validated
    `[]gfx.PathCommand` slices through a bounded 128-entry `iconCommandCache`.
  - Anchor tables are recycled via `sync.Pool`, purego call words are reused on
    the stack without heap-escaping variadic slices where possible, and Darwin
    resolves caller thread identity directly via `pthread_threadid_np` (in the
    cgo C trampoline and Darwin purego helper) without changing the C ABI
    (non-Darwin targets fall back to `app.ThreadID()`).

## Content versions and partial invalidation (`BenchmarkPartialInvalidation`)

`capi/testdata/viva_bench_memo.c` declares the same 333-row scene, with each
row wrapped in its own `VIVA_OP_MEMO` subtree carrying a plugin content
version. The Go reference (`bench_memo_test.go`) uses one `ui.MemoOn` per row.
Each frame paints after `Invalidate()`:

- **partial**: only row 0's version moves — 1 row children callback runs, and
  the other 332 rows reuse their cached declarations.
- **full**: every row's version moves — all 333 row children callbacks run.

`TestBenchMemoSceneParity` and `TestBenchMemoPartialInvalidationCounts` verify
label parity and exact miss/hit counts.

```sh
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkPartialInvalidation$' -benchmem -count=3 ./capi/
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkPartialInvalidation$' -benchmem -count=3 -tags capi_cgo ./capi/
```

### Default build (purego backend)

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| partial | go | 165.1 | 55 | 3 |
| partial | purego | 361.1 | 42,554 | 1,018 |
| full | go | 507.7 | 11,019 | 710 |
| full | purego | 1,020.6 | 185,492 | 5,251 |

### `-tags capi_cgo` build (cgo backend)

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| partial | go | 164.2 | 55 | 3 |
| partial | cgo | 280.9 | 729 | 6 |
| full | go | 508.1 | 11,019 | 710 |
| full | cgo | 602.0 | 19,469 | 1,251 |

Compared with a full content-version bump, partial invalidation cuts purego
from 5,251 to 1,018 allocs/frame (-80.6%) and from 185.5 KB to 42.6 KB/frame,
and cuts cgo from 1,251 to 6 allocs/frame (-99.5%) and from 19.5 KB to 729 B/frame.

## Virtualized List benchmark (`BenchmarkListFrame`)

`BenchmarkListFrame` measures a fixed 520×420 page holding a `Go tick` text and
one virtualized List whose rows are 32 px high with a single 320 px button
(`Row N`). The plugin is `testdata/viva_list_client.c`, declaring row count and
row height through `VIVA_OP_LIST` via `slot.Draw()` (no Memo wrapper). Row
count is varied from 1,000 to 1,000,000 to confirm per-frame cost is O(visible
rows + overscan), independent of total row count. `TestBenchListParity` checks
visible label parity.

```sh
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkListFrame$' -benchmem -count=3 ./capi/
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkListFrame$' -benchmem -count=3 -tags capi_cgo ./capi/
```

### Default build (purego backend)

| Rows | Variant | µs/frame (median) | B/frame | allocs/frame |
|---:|---|---:|---:|---:|
| 1,000 | go | 12.2 | 23 | 1 |
| 1,000 | purego | 22.9 | 5,589 | 124 |
| 1,000,000 | go | 12.3 | 23 | 1 |
| 1,000,000 | purego | 24.0 | 5,577 | 124 |

### `-tags capi_cgo` build (cgo backend)

| Rows | Variant | µs/frame (median) | B/frame | allocs/frame |
|---:|---|---:|---:|---:|
| 1,000 | go | 14.5 | 23 | 1 |
| 1,000 | cgo | 16.0 | 1,954 | 37 |
| 1,000,000 | go | 12.7 | 23 | 1 |
| 1,000,000 | cgo | 13.2 | 1,952 | 36 |

Raising the list from 1,000 to 1,000,000 rows keeps time and allocations flat:
the host invokes the borrowed row callback only for the visible viewport plus
`VIVA_LIST_OVERSCAN` rows on each side.

## Vector icon cache reuse (`BenchmarkIconDraw`)

`BenchmarkIconDraw` measures repeated frame paints of the C icon scene
(`testdata/viva_content_client.c`, scene 1). With the bounded per-instance
`iconCommandCache` reusing validated `[]gfx.PathCommand` backing arrays, both
`capi`'s command decoding and `gfx`'s pointer-keyed icon cache hit in steady
state (verified at 0 allocs/run in
`TestIconCommandCacheReusesStableSliceAndHitsGfxCache`):

| Backend | µs/frame (median) | B/frame | allocs/frame |
|---|---:|---:|---:|
| purego | 7.0 | 2,022 | 35 |
| cgo | 3.4 | 656 | 2 |

## Further optimization options

- For production builds where a C toolchain is acceptable, prefer
  `-tags capi_cgo` for update-heavy, scrolling or custom-layout plugins.
- Closing the remaining purego gap without changing the C ABI requires upstream
  `ebitengine/purego` support for reflect-free or frame-reusing callbacks.
- ABI-level batching (declaring multiple child elements per host call) would
  reduce cross-boundary call count in both backends, but requires an ABI
  extension and is out of scope for this experimental contract.
