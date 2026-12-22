#!/bin/sh
# Runs the benchmarks that guard Viva's paint and input paths and either records
# them in the history of this machine or checks them against it.
#
#   benchmarks/history.sh record m2-pro physical
#   benchmarks/history.sh check  m2-pro physical
#
# The history of a machine is docs/benchmarks/history/<label>.jsonl. Results of
# different machine labels, CPUs, operating systems or kinds (physical, vm,
# software-gpu) are never compared. Run it on a quiet machine: each benchmark runs
# five times and the median is kept.
set -eu

mode=${1:?usage: history.sh record|check LABEL physical|vm|software-gpu}
label=${2:?machine label}
kind=${3:?physical, vm or software-gpu}
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)

output=$(mktemp)
trap 'rm -f "$output"' EXIT

. "$root/benchmarks/run.sh"
run_benchmarks "$root" ./gfx 2000x 5 DrawIcon DrawIconCached DrawIconDirect DrawIconTransformed DrawIconCachedMoving DrawIconTransformedBitmap RowIdentity MountID IDByWord >>"$output"
run_benchmarks "$root" ./app 2000x 5 ClickThroughTheEventPass PointerMoveWithoutPointerListeners PainterButtonPointer >>"$output"
run_benchmarks "$root" ./internal/input 2000x 5 HitTest10KMiss FocusNext10K >>"$output"

if [ -n "${MOTTY:-}" ]; then
    run_benchmarks "$MOTTY" ./internal/workbench 300x 5 PaintSettingsWorkspace >>"$output"
fi

go run -C "$root" ./tools/perfhistory "$mode" -machine "$label" -kind "$kind" -dir "$root/docs/benchmarks/history" <"$output"
