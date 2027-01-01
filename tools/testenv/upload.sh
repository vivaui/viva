#!/bin/bash
# Copy a local file into the test environment.
#
#   upload.sh TARGET LOCAL /home/user/NAME
set -eu
. "$(dirname "$0")/env.sh"
testenv_select "${1:-}"
curl -fsS -X POST "$testenv_url/setup/upload" --form-string "file_path=$3" -F "file_data=@$2" >/dev/null
