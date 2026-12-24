#!/usr/bin/env bash
# expiry.sh : the status of the step 5 token every 10 s, with its age relative to "exp"
. "$(dirname "$0")/env.sh"
JWT=$(kc -n kagent get secret gateway-mcp-auth -o jsonpath='{.data.Authorization}' | base64 -d | cut -d' ' -f2)
exp=$(jq -Rr 'split(".")[1]|gsub("-";"+")|gsub("_";"/")|@base64d|fromjson|.exp' <<<"$JWT")
for i in $(seq 1 14); do
  out=$(JWT=$JWT $HW/tools/raw.sh bob tools/list '{}'); code=$(tail -1 <<<"$out")
  echo "$(( $(date +%s) - exp )) s after exp: $code"
  case "$code" in *401*) grep -v '^HTTP' <<<"$out" | head -2; break;; esac
  sleep 8
done
