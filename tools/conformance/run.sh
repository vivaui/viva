#!/bin/bash
# Build viva-conformance for a platform, run it there, and print its report.
#
#   tools/conformance/run.sh mac        run on this Mac (opens real windows)
#   tools/conformance/run.sh linux      run on the default Linux test desktop
#   tools/conformance/run.sh kylin      run on the Kylin desktop
#   tools/conformance/run.sh uos        run on the UOS desktop
#   tools/conformance/run.sh all        run mac and the default Linux target
#
# Windows conformance runs by hand on a real Windows machine; see
# docs/conformance.md.
#
# Configure the Linux desktops in tools/testenv/local.sh. Exit status is 1 if
# any platform reported a FAIL or could not be reached.
set -u
root=$(cd "$(dirname "$0")/../.." && pwd)
testenv="$root/tools/testenv"
. "$testenv/env.sh"
out=$(mktemp -d) || exit 1
trap 'rm -rf -- "$out"' EXIT
status=0

run_mac() {
	(cd "$root" && go build -o "$out/mac" ./cmd/viva-conformance) && (cd "$out" && ./mac)
}

run_linux() (
	target=$1
	testenv_select "$target" || exit 1
	(cd "$root" && GOOS=linux GOARCH=$testenv_arch CGO_ENABLED=0 go build -trimpath -o "$out/linux" ./cmd/viva-conformance) || exit 1
	remote_dir=$("$testenv/exec.sh" "$target" 'mktemp -d /tmp/viva-conformance.XXXXXXXX') || exit 1
	trap '"$testenv/exec.sh" "$target" "rm -rf -- $(printf %q "$remote_dir")"' EXIT
	"$testenv/upload.sh" "$target" "$out/linux" "$remote_dir/viva-conformance" || exit 1
	"$testenv/exec.sh" "$target" "set -e
cd $(printf '%q' "$remote_dir")
$(testenv_desktop_setup)
chmod +x ./viva-conformance
timeout 50 ./viva-conformance"
)

run() {
	echo "== $1"
	shift
	local report
	if ! report=$("$@" 2>&1) || [ -z "$report" ] || grep -q '^FAIL' <<< "$report"; then
		status=1
	fi
	printf '%s\n' "$report"
}

case "${1:-}" in
mac) run mac run_mac ;;
linux | kylin | uos) run "$1" run_linux "$1" ;;
all) run mac run_mac; run linux run_linux linux ;;
*) echo "usage: $0 {mac|linux|kylin|uos|all}" >&2; exit 2 ;;
esac
exit $status
