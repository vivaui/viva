---
title: Performance and size
summary: The budgets and long-term goals Viva is built to, what has actually been measured, the gap between them, and what to avoid in your own code.
order: 15
group: more
---

Viva is built for small binaries and low idle cost. Those are **design targets**, not claims. Every result below comes from a report in the repository, on the machine and build named in it. Treat them as baselines for that machine rather than promises about yours.

## Budgets

For a minimal native application:

| Budget | Target |
| --- | --- |
| Stripped executable | at most 4 MiB (review above 8 MiB) |
| Idle CPU, GPU submissions and presents | effectively zero |
| Framework goroutines while idle | at most 2 |
| An unchanged frame | no layout, no scene rebuild, no GPU submit |

Startup and memory are tracked on two lines. The **budget** is the acceptance line: going over it is a regression. The **goal** is the long-term target: it may be missed for a while, but every release reports the gap.

| Metric | Budget (acceptance) | Goal (long term) |
| --- | --- | --- |
| Warm start to first interactive frame | at most 400 ms | at most 50 ms |
| Idle resident memory | at most 32 MiB | at most 15 MiB |

When goals conflict, the order is low memory, then runtime performance, then small artifacts, then correctness, then ergonomics and cross-platform consistency, and last the optional browser target.

## What has been measured

M0 is the minimal macOS window: a Metal clear and present with no components. Measured on Apple silicon, macOS 15.5, Go 1.26.5, built with `-trimpath -ldflags='-s -w -buildid='`.

| Metric | Result | Budget | Verdict |
| --- | --- | --- | --- |
| Stripped executable (M0, no `ui`) | 1,697,506 bytes | at most 4 MiB | pass |
| Settled CPU | 0.0% | effectively zero | pass |
| Idle GPU submissions | 0 after initial present | zero | pass |
| Physical footprint after a real Metal present | 26.3–26.8 MiB | at most 32 MiB | pass (goal 15 MiB missed) |
| First scheduled frame | 123.075–373.643 ms | at most 400 ms warm | pass (goal 50 ms missed) |

An earlier 15 MiB figure was taken before any Metal command was submitted, and was rejected as a baseline. The fixed cost of AppKit and Metal has not yet been separated from Viva's own, so the startup and memory budgets sit at the measured envelope: going over them is a regression. The 15 MiB and 50 ms goals stand, and the report records the gap to each. The full reports, with machine details and reproduction commands, are in the repository's `docs/benchmarks/`.

Binary size has since grown past that baseline. A stripped `hello` built with `viva build` (one `ui` page, one button), measured 2026-12-12 on Apple M2 Pro at `087d332d`:

| Program | Target | Size | Budget |
| --- | --- | --- | --- |
| `hello` | macOS arm64 | 5,992,546 bytes | above the 4 MiB budget |
| `hello` | Windows amd64 | 6,504,448 bytes | above the 4 MiB budget |
| `hello` | Linux amd64 | 6,889,701 bytes | above the 4 MiB budget |
| component showcase | macOS arm64 | 10,076,706 bytes | above the 8 MiB review line |

The hello figures are stable across runs; the showcase moves with every component commit. The report is `docs/benchmarks/2026-12-12-release-sizes-darwin-arm64.md`; the growth is attributed in `2026-11-12-size-attribution-darwin-arm64.md`.

The retained scene (M1) drains an unchanged 10,000-node scene in 2.012 ns with no allocations, and updates one node of 10,000 in 12.39 ns with no allocations.

## What to avoid in your own code

Viva can only keep the idle cost at zero if the application does too.

- **Do not repaint on a timer.** Call `Invalidator.Invalidate` when state changes, and let the window sleep otherwise.
- **Do not allocate in `Paint`.** It runs on every repaint, and the framework's own steady-state paths are written to allocate as little as possible, close to nothing. Reuse buffers and keep per-frame work proportional to what changed.
- **Keep callbacks short.** They run on the window thread. Do slow work on another goroutine and publish the result through `OnWake`.
- **Link only what you use.** Optional subsystems live in their own packages and build tags, so an unused one adds no code to your binary.
- **Put `ui.Memo` beside a long list, not around it.** A `Memo` paints everything inside it so that it can copy it later, including the rows of a `ui.Scroll` that are out of sight. With 10,000 rows, wrapping the whole `Scroll` took a click elsewhere on the page from 81 µs to 1,768 µs (headless driver, Linux amd64). Leave the rows to `ui.Each`. On a page of a few buttons a `Memo` costs more than it saves.
- **Give repeated controls a width when you know it.** In releases after v0.7.2, a button or single-line text with a `Width` is measured only when it is drawn. Without one, the first frame needs the width of every label, including those far out of sight.
- **Use `crypto` for secrets only.** Importing a package such as `crypto/sha256`, `crypto/md5` or `crypto/rand` links a 32 MiB buffer from Go's FIPS entropy source. In a Windows 11 VM it raised the private working set of a new executable's first run from about 11 to 43 MiB. A cache file name or an ordinary ID can use `hash/fnv`, `hash/crc32` or `math/rand/v2`; passwords, keys, tokens and signatures cannot. An application that uses TLS or SSH links it anyway. After v0.7.2 Viva no longer links it into every application.

## Text working sets

The platform text engine shares shaped lines between measurement, caret queries,
hit-testing, and drawing. Its cache is bounded: currently 1,024 lines per style on
Windows, Linux, and the browser, and 2,048 on macOS. Different text, font sizes, or
weights use different entries; regular and italic text have separate caches.
Font changes invalidate the affected lines. Native memory per entry also depends
on the length and complexity of the text.

Once a working set fits and is cached, repeated queries reuse those lines without
shaping or allocating again. An oversized working set cannot all stay resident.
A recency window and frequency-based admission protect reused lines from
one-pass scans, rather than clearing a whole generation at once; misses still
require platform shaping. Keep large lists virtualized and avoid measuring an
entire history on every repaint. Cache retention is not a substitute for that.

## Reproducing

The `benchmarks/` directory holds the scripts behind the macOS and Linux baselines, and every report names the command that produced it. `viva build` reports a program's size on its own, separate from anything around it.
