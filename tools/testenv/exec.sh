#!/bin/bash
# Run one command in a test environment and print its output.
#
#   exec.sh TARGET 'bash command'
#
# The call is synchronous and the environment cuts it off after about a minute;
# start long work in the background and read its log. Output with control
# characters breaks the reply, so filter logs to printable text.
set -eu
. "$(dirname "$0")/env.sh"
testenv_select "${1:-}"
python3 - "$2" "$testenv_url" <<'PY'
import json, sys, urllib.request
text, url = sys.argv[1:3]
body = json.dumps({"command": ["bash", "-c", text], "shell": False}).encode()
request = urllib.request.Request(url + "/execute", data=body, headers={"Content-Type": "application/json"})
reply = json.load(urllib.request.urlopen(request, timeout=120))
print(reply.get("output") or "", end="")
print(reply.get("error") or "", end="", file=sys.stderr)
sys.exit(0 if reply.get("returncode") == 0 else 1)
PY
