# C ABI frame benchmarks

Comparative per-frame measurements for the experimental 64-bit C ABI in
`capi/`. Results were collected on the machine and with the commands listed
below; treat them as relative measurements rather than performance guarantees.
One scene is declared three ways and measured with and without `ui.MemoOn`:

- **go** — the list declared as plain Go controls.
- **purego** — the same list declared by a C plugin (`testdata/viva_bench.c`)
  mounted on the default purego backend (one process-level callback).
- **cgo** — the same C plugin on the `-tags capi_cgo` backend (one exported
  trampoline).

## Scene

One page, 520×420 logical pixels. The host view is a padded column holding a
`Go tick: N` text (so the host repaints every frame) and the list:

- 333 rows, each row a `Row` with two texts and one button:
  `Row N: item`, `Detail N: tick T`, `Mark done N`.

The C plugin (`testdata/viva_bench.c`) declares the same 333 rows, texts and
buttons through `viva.h` only. The Go variant uses `ui.KeyInt` row keys and the
same labels.

Two modes:

- **static** — the list content does not change between frames. With Memo on,
  the list/slot is declared once and every later frame hits the cache.
- **update** — the tick in the second text changes every frame; the C slot's
  revision is bumped (`Instance.Invalidate`) so Memo misses and redeclares.

`TestBenchSceneParity` checks the Go and C declarations produce the same 999
labels; `TestBenchMemoSkipsStaticScene` checks the memo variants really skip
static redeclaration.

## Machine and commands

- Machine: Apple M4 (10 cores), 24 GiB RAM, macOS 27.4, Darwin 27.4.0 arm64,
  `go1.27.4 darwin/arm64`.
- The machine was shared with other work during the runs, so wall times are
  noisy; every group was run with `-count=5` and the median is reported.
  Allocation counts are stable across runs.

```sh
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkFrame$' -benchmem -count=5 ./capi/
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkFrame$' -benchmem -count=5 -tags capi_cgo ./capi/
```

`op` is one painted frame (`ns/op` converted to µs, `B/op` and `allocs/op` are
per frame).

## Baseline (before purego allocation work)

### Default build (purego backend)

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| static | go | 465.7 | 20477 | 1234 |
| static | go-memo | 143.8 | 23 | 1 |
| static | purego | 1580.5 | 190264 | 5757 |
| static | purego-memo | 153.5 | 23 | 1 |
| update | go | 974.8 | 22653 | 1497 |
| update | go-memo | 1028.4 | 22626 | 1494 |
| update | purego | 1587.4 | 190366 | 5758 |
| update | purego-memo | 2977.3 | 190364 | 5757 |

### `-tags capi_cgo` build (cgo backend)

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| static | go | 872.7 | 20477 | 1234 |
| static | go-memo | 192.2 | 23 | 1 |
| static | cgo | 1522.4 | 19506 | 1422 |
| static | cgo-memo | 188.7 | 23 | 1 |
| update | go | 1230.3 | 22527 | 1481 |
| update | go-memo | 1356.8 | 22404 | 1466 |
| update | cgo | 2252.5 | 19609 | 1423 |
| update | cgo-memo | 2572.8 | 19609 | 1423 |

Observations:

- Static memo hits cost about 20–25 bytes and 1 allocation per frame (the
  host's `Go tick` text) and skip the whole 333-row declaration.
- The default purego backend allocates about 190 KB/frame (5757 allocs) against
  about 19.5 KB/frame (1422 allocs) for cgo on the same plugin and scene. The
  gap is the per-callback reflect path inside purego (see below).
- Update mode makes Memo miss every frame, so `-memo` is slower than the
  non-memo variant in both backends (the slot's Memo bookkeeping adds work
  without ever skipping a declaration).

## Purego allocation profile and optimisation

### Where the allocations come from

`-memprofile` of `BenchmarkFrame/static/purego` (`go tool pprof -alloc_objects
-top`), before any change:

| Source | Share of sampled allocations | Cause |
|---|---:|---|
| `purego.callbackWrap` + `reflect.Value.call` + `reflect.unsafe_New` | ~70% | Every C→Go `VivaCall` goes through `purego.NewCallback`, whose trampoline builds `[]reflect.Value` and calls the Go function via `reflect.Value.Call`. `reflect.Value.call` allocates the argument frame with `unsafe_New` because the callback has a return value (so it cannot use the frame pool) and allocates the result slice. The scene makes 1333 such calls per frame (333 rows + 666 texts + 333 buttons + 1 column). |
| `capi.readStr` | ~17% | One `string(bytes)` copy per text/button label (666 per frame). Required by the contract: the plugin's span is borrowed and the host keeps the copy. |
| `capi.puregoBackend.CallTwo` | ~13% | `purego.SyscallN(fn, a, b)` is variadic with `//go:uintptrescapes`, so the two arguments are boxed into a heap slice on every host→plugin call (`draw` + 334 children callbacks per frame). |
| `capi.(*scope).elementKey` (`fmt.Sprint`) | ~6% | One string allocation per keyed element (`Row` and `Button`, 666 per frame). |

CPU profiling also shows `app.ThreadID()` (one `syscall.RawSyscall(372)` per
`dispatch`, ~102 ns each on this machine, ~1333 calls/frame) taking a large
share of CPU in both backends. It is kept: the wrong-thread rejection depends
on it and the current ABI passes no thread token from C; avoiding it would
require an ABI change.

### What changed

- `scope.setKey` now names nested elements with `ui.KeyInt(int(key))` instead
  of building a decimal string with `fmt.Sprint`. Nested keys are unique among
  their parent's children, so the numeric key is enough; top-level keys still
  use the `mountKey + ":" + key` string. This removes one allocation (and the
  `fmt` call) for every keyed element in both backends.
- The backend's `callPointer`/`callTwo`/`callSix` entry points are bound once
  in `init` instead of going through the `backend` interface on every call.

Nothing in `viva.h`, `spec.go` or the generated files changed; the ABI is
untouched.

### After (same commands, median of 5)

Default build (purego backend):

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| static | go | 668.8 | 20477 | 1234 |
| static | go-memo | 249.9 | 23 | 1 |
| static | purego | 1359.5 | 189032 | 5337 |
| static | purego-memo | 153.0 | 23 | 1 |
| update | go | 1210.9 | 22522 | 1481 |
| update | go-memo | 1294.0 | 22547 | 1484 |
| update | purego | 2590.2 | 189133 | 5337 |
| update | purego-memo | 1917.8 | 189125 | 5337 |

`-tags capi_cgo` build (cgo backend):

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| static | go | 1208.1 | 20477 | 1234 |
| static | go-memo | 337.0 | 23 | 1 |
| static | cgo | 1486.7 | 18804 | 1002 |
| static | cgo-memo | 259.0 | 23 | 1 |
| update | go | 2674.9 | 21454 | 1348 |
| update | go-memo | 1067.6 | 22534 | 1483 |
| update | cgo | 1885.4 | 18916 | 1003 |
| update | cgo-memo | 1639.5 | 18913 | 1003 |

### Before → after

| Build | Variant | allocs/frame before → after | B/frame before → after |
|---|---|---:|---:|
| purego | static/purego | 5757 → 5337 (-420, -7.3%) | 190264 → 189032 (-1232) |
| purego | update/purego | 5758 → 5337 (-421) | 190366 → 189133 |
| cgo | static/cgo | 1422 → 1002 (-420, -29.5%) | 19506 → 18804 (-702) |
| cgo | update/cgo | 1423 → 1003 (-420) | 19609 → 18916 |

Wall-clock times on this shared machine are dominated by host load (the same
variant moved by 2–3× between runs), so the allocation counts are the stable
measure of the change. Both backends lose the same 420 key allocations per
frame.

### What remains and options

The remaining purego gap against cgo (~4300 allocs/frame, ~170 KB/frame) is
the purego v0.11.1 callback path itself: `callbackWrap`'s `[]reflect.Value`
slice, `reflect.Value.call`'s argument frame allocation and result slice, plus
`SyscallN`'s variadic slice on each host→plugin call. None of it is reachable
from this repository without changing the library or the ABI:

- Upstream purego: a reflect-free callback entry for a fixed small signature,
  or a callback API that reuses a preallocated argument frame. That would
  remove most of the gap without touching `viva.h`.
- ABI-level batching (e.g. declaring a row's children in one call) would cut
  the number of C→Go callbacks, but changes the ABI and is out of scope here.
- Using `-tags capi_cgo` keeps cgo at ~1000 allocs/frame for the same plugin.
- `app.ThreadID()` per declaration is a CPU cost, not an allocation; it could
  be removed by passing a thread token from C (needs a C shim or ABI change).

## Content versions and partial invalidation (`VIVA_OP_MEMO`)

`capi/testdata/viva_bench_memo.c` declares the same 333-row scene as
`viva_bench.c`, but every row is its own `VIVA_OP_MEMO` subtree with a plugin
content version. The Go reference (`bench_memo_test.go`) uses one `ui.MemoOn`
per row. Each frame paints after `Invalidate()`:

- **partial**: only row 0's version moves — 1 row children callback runs, the
  other 332 rows reuse their cached declarations.
- **full**: every row's version moves — all 333 row children callbacks run.

`TestBenchMemoSceneParity` checks the C and Go scenes produce the same labels,
and `TestBenchMemoPartialInvalidationCounts` checks the cache-miss/cache-hit
callback counts (partial: `rows+1` total with row 0 at 2 and untouched rows at
1; full: `rows*2` total).

Commands:

```
go test -run '^$' -bench '^BenchmarkPartialInvalidation$' -benchmem -count=3 ./capi/
go test -run '^$' -bench '^BenchmarkPartialInvalidation$' -benchmem -count=3 -tags capi_cgo ./capi/
```

Median of 3 runs (shared, loaded machine; wall-clock moves with load):

Default build (purego backend):

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| partial | go | 546.9 | 86 | 5 |
| partial | purego | 1180.8 | 42307 | 1022 |
| full | go | 1858.7 | 22271 | 1450 |
| full | purego | 4009.6 | 189253 | 5338 |

`-tags capi_cgo` build (cgo backend):

| Mode | Variant | µs/frame (median) | B/frame | allocs/frame |
|---|---|---:|---:|---:|
| partial | go | 370.6 | 87 | 5 |
| partial | cgo | 1075.5 | 447 | 8 |
| full | go | 2047.5 | 21998 | 1415 |
| full | cgo | 1747.0 | 19051 | 1004 |

Compared with a full content-version bump, partial invalidation cuts the
purego backend from 5338 to 1022 allocs/frame (-80.9%) and from 189 KB to
42 KB/frame, and the cgo backend from 1004 to 8 allocs/frame. The remaining
partial cost is the host draw entry, the 333 memo hits and the one row's
declarations; the untouched rows never cross the ABI again.

## Virtualized List benchmark

`BenchmarkListFrame` measures a fixed 520×420 page holding a `Go tick` text and
one virtualized List whose row is 32 px high with a single 320 px button
(`Row N`). The plugin is `testdata/viva_list_client.c`, declaring row count and
row height through `VIVA_OP_LIST` and borrowing its row callback for the
declaration only. Every frame declares the List afresh: the Go variant paints
its normal `ui.List`, the C variant calls `slot.Draw()` without a Memo wrapper,
so both pay for the visible range plus `VIVA_LIST_OVERSCAN` on each side. The
row count is varied between 1,000 and 1,000,000 to show that the per-frame cost
does not follow the total row count.

`TestBenchListParity` checks both declarations paint the same visible row
labels.

```sh
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkListFrame$' -benchmem -count=5 ./capi/
GOFLAGS=-p=2 go test -run '^$' -bench '^BenchmarkListFrame$' -benchmem -count=5 -tags capi_cgo ./capi/
```

### Default build (purego backend)

| Rows | Variant | µs/frame (median) | B/frame | allocs/frame |
|---:|---|---:|---:|---:|
| 1,000 | go | 36.5 | 111 | 15 |
| 1,000 | purego | 67.4 | 6,127 | 143 |
| 1,000,000 | go | 36.1 | 111 | 15 |
| 1,000,000 | purego | 58.0 | 6,121 | 142 |

### `-tags capi_cgo` build (cgo backend)

| Rows | Variant | µs/frame (median) | B/frame | allocs/frame |
|---:|---|---:|---:|---:|
| 1,000 | go | 35.3 | 111 | 15 |
| 1,000 | cgo | 47.8 | 2,033 | 40 |
| 1,000,000 | go | 22.0 | 111 | 15 |
| 1,000,000 | cgo | 24.1 | 2,032 | 40 |

Observations:

- Raising the List from 1,000 to 1,000,000 rows leaves allocations and
  callback count flat: the host calls the row callback only for the visible
  range plus the two-row overscan on each side. The wall-time differences
  between the two row counts are dominated by machine load; allocation counts
  are identical apart from the purego callback path's small variation.
- Every frame stays in tens of microseconds for both Go and C declarations.
  Purego pays about 140 allocations per frame (the reflect-based callback path
  already documented above) against 40 for cgo, while Go allocates 15.
- The plugin path allocates per frame only for its test client's row payload
  and the labels it builds in C; the host keeps no plugin pointer, row callback
  or row data across draws.
