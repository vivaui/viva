#!/bin/sh
# Compares the benchmarks of this checkout with those of a base checkout.
#
#   .github/scripts/compare-benchmarks.sh ../base
#
# The base is measured first and this checkout after it, minutes apart on a
# shared machine, so a machine that got busier in between looks like a
# regression. One that is reported is measured again in the other order, and
# fails only when it is there both times. Allocation counts do not drift: a
# benchmark that allocates more is reported both times.
set -eu

base=${1:?usage: compare-benchmarks.sh BASE_CHECKOUT}
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT

measure_base() { VIVA_ROOT=$base ./benchmarks/ci.sh "$out/base$1.txt"; }
measure_head() { ./benchmarks/ci.sh "$out/head$1.txt"; }

# compare writes the names reported in round $1 and succeeds when there are none.
compare() {
    status=0
    go run ./tools/perfhistory compare -require-base -threshold 0.20 -min-ns 100 \
        "$out/base$1.txt" <"$out/head$1.txt" >"$out/report$1.txt" 2>&1 || status=$?
    cat "$out/report$1.txt"
    sed -n 's/^REGRESSION \([^ ]*\):.*/\1/p' "$out/report$1.txt" | sort -u >"$out/names$1.txt"
    if [ "$status" -ne 0 ] && [ ! -s "$out/names$1.txt" ]; then
        echo "the comparison itself failed" >&2
        exit "$status"
    fi
    [ "$status" -eq 0 ]
}

measure_base 1
measure_head 1
if compare 1; then
    exit 0
fi

echo "--- measuring again, this checkout first"
measure_head 2
measure_base 2
if compare 2; then
    echo "not there the second time: the machine, not the change"
    exit 0
fi
again=$(comm -12 "$out/names1.txt" "$out/names2.txt")
if [ -z "$again" ]; then
    echo "no benchmark was reported both times: the machine, not the change"
    exit 0
fi
echo "reported both times:" >&2
echo "$again" >&2
exit 1
