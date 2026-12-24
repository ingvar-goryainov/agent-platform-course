#!/usr/bin/env bash
. "$(dirname "$0")/env.sh"
t0=$1; ok=0
for i in $(seq 1 28); do
  s=$(date +%s); r=$($HW/tools/call.sh publish | head -1 | cut -c1-90); echo "$(( s - t0 )) s after the Secrets changed: $r"
  case "$r" in *200*) ok=$((ok+1)); [ $ok -ge 3 ] && break;; *) ok=0;; esac
  d=$(( 15 - ($(date +%s) - s) )); [ $d -gt 0 ] && sleep $d
done
