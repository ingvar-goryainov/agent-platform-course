#!/usr/bin/env bash
. "$(dirname "$0")/env.sh"
T=$LABS/L3.3-keycloak-authz/get-token.sh
tools() { JWT=$1 $HW/tools/raw.sh bob tools/list '{}' | sed 's/^data: //' | grep '^{' | jq -c '[.result.tools[].name]'; }
cd $REPO/course/platform
echo "== task users -- revoke bob mcp-admin; remove carol"
task users -- revoke bob mcp-admin
task users -- remove carol
OLD=$($T bob); iat=$(date +%s)
echo "== task users -- apply"; task users -- apply; echo "apply took $(( $(date +%s)-iat )) s"
echo "== old token of bob, $(( $(date +%s)-iat )) s old (lifetime 300 s)"; $HW/tools/claims.sh <<<"$OLD" | jq -c .roles; echo "tools/list: $(tools $OLD)"
NEW=$($T bob); echo "== new token of bob"; $HW/tools/claims.sh <<<"$NEW" | jq -c .roles; echo "tools/list: $(tools $NEW)"
echo "== carol, removed from Git: still in Keycloak, still signs in?"
$HW/tools/kcadm.sh exists carol; $HW/tools/kcadm.sh roles carol; $T carol | $HW/tools/claims.sh
