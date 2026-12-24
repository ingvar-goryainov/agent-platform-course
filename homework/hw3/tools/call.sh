#!/usr/bin/env bash
# call.sh publish|echo : run platform/call.py inside the workbench sandbox
. "$(dirname "$0")/env.sh"
kag sandbox exec $(cat $S/l36-id) -- python -c "$(cat $LABS/L3.6-credential-brokering/platform/call.py)" $1 2>&1 | grep -v '^Process'
