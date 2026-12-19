# Shared by the benchmark suites. Name each required benchmark explicitly.
# go test exits successfully for an empty match, including after a package move.
run_benchmarks() (
    set -eu
    root=$1 pkg=$2 duration=$3 count=$4
    shift 4
    names=$(IFS='|'; echo "$*")
    result=$(mktemp)
    trap 'rm -f "$result"' EXIT
    if ! go test -C "$root" "$pkg" -run '^$' -bench "^Benchmark($names)$" -benchmem -count="$count" -benchtime="$duration" >"$result"; then
        cat "$result" >&2
        exit 1
    fi
    awk -v names="$names" -v count="$count" -v pkg="$pkg" '
        /^Benchmark/ && $2 ~ /^[0-9]+$/ && / ns\/op/ {
            name = $1
            sub(/-[0-9]+$/, "", name)
            samples[name]++
            sub(/\/.*/, "", name)
            ran[name] = 1
        }
        END {
            n = split(names, wanted, /[|]/)
            for (i=1; i<=n; i++) if (!ran["Benchmark" wanted[i]]) {
                print pkg ": missing benchmark " wanted[i]
                failed = 1
            }
            for (name in samples) if (samples[name] != count) {
                print pkg ": " name " returned " samples[name] " samples, expected " count
                failed = 1
            }
            exit failed
        }
    ' "$result" >&2 || exit 1
    cat "$result"
)
