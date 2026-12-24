#!/usr/bin/env bash
. "$(dirname "$0")/env.sh"
t() { local s=$(date +%s.%N); echo "$(date +%T) \$ kagent sandbox $*"; kag sandbox "$@" 2>&1; local rc=$?; echo "   -> exit $rc after $(echo "$(date +%s.%N) - $s" | bc | cut -c1-5) s"; }
mine() { kag sandbox list 2>&1 | awk '/kagent\/probe-park/'; }
id() { mine | awk -v s="$1" '$3==s{print $1}' | head -1; }
t create probe-park --request-id park-a --name park-a --ttl 20m; A=$(id RUNTIME_STATE_READY)
echo "--- the worker is full: a second create"; t create probe-park --request-id park-b --name park-b --ttl 20m; mine
echo "--- suspend A, create C in its place"; t suspend $A; t create probe-park --request-id park-c --name park-c --ttl 20m; C=$(id RUNTIME_STATE_READY)
echo "--- resume A while C holds the worker"; t resume $A; mine
echo "--- free the place, do nothing for 60 s"; t delete $C; sleep 60; mine
echo "--- resume A again"; t resume $A; t exec $A -- python -c 'print("A runs")'
for i in $(mine | awk '!/DELETED/{print $1}'); do kag sandbox delete $i >/dev/null 2>&1; done; echo "--- after cleanup"; mine
