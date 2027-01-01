#!/bin/bash
# Save a PNG of the test environment's desktop.   screenshot.sh TARGET OUT.png
set -eu
. "$(dirname "$0")/env.sh"
testenv_select "${1:-}"
curl -fsS -m 30 -o "$2" "$testenv_url/screenshot"
