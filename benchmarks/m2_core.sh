#!/bin/sh

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)

. "$root/benchmarks/run.sh"
run_benchmarks "$root" ./internal/input 1s 1 HitTest10KMiss FocusNext10K
run_benchmarks "$root" ./text 1s 1 CursorMoveMixedText ReplaceComposition
run_benchmarks "$root" ./app 1s 1 PainterLabelledPage PainterLabelledPageOneChanged
if [ "$(go env GOOS)" = darwin ]; then
    run_benchmarks "$root" ./internal/platform/darwin 1s 1 MeasureTextMixed TextEngineWidthHit TextEngineWidthMiss
fi
