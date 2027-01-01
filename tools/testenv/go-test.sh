#!/bin/bash
# Cross-compile a package's tests, run them in the test environment, print the
# verdicts. The environment has no Go; the test binary does not need it.
#
#   go-test.sh TARGET ./internal/pkg [test flags]     (run from a Go module)
#
# Tests that open windows need the desktop session, which the environment has,
# and a Vulkan driver: the private copy under /tmp/viva-vulkan when there is
# one, otherwise the system's (mesa-vulkan-drivers). With neither, graphics tests skip.
set -eu
here=$(dirname "$0")
. "$here/env.sh"
platform=${1:-}
testenv_select "$platform"
package=$2
shift 2
out=$(mktemp -d)
trap 'rm -rf -- "$out"' EXIT
GOOS=linux GOARCH=$testenv_arch CGO_ENABLED=0 go test -c -o "$out/t" "$package"
remote_dir=$("$here/exec.sh" "$platform" 'mktemp -d /tmp/viva-gotest.XXXXXXXX')
trap '"$here/exec.sh" "$platform" "rm -rf -- $(printf %q "$remote_dir")"; rm -rf -- "$out"' EXIT
"$here/upload.sh" "$platform" "$out/t" "$remote_dir/t"
test_command=$(printf '%q ' timeout 100 ./t -test.count=1 "$@")
"$here/exec.sh" "$platform" "set -e -o pipefail
cd $(printf '%q' "$remote_dir")
mkdir home
export HOME=\$PWD/home SHELL=/bin/bash
$(testenv_desktop_setup)
chmod +x ./t
$test_command 2>&1 | tail -40"
