#!/usr/bin/env bash
. "$(dirname "$0")/env.sh"
T=$LABS/L3.3-keycloak-authz/get-token.sh
tools() { JWT=$1 $HW/tools/raw.sh bob tools/list '{}' | sed 's/^data: //' | grep '^{' | jq -c '[.result.tools[].name]'; }
cd $REPO/course/platform
OLD=$($T bob)
echo "== before: bob's token"; $HW/tools/claims.sh <<<"$OLD"
echo "== task users -- grant bob mcp-admin; add carol (throwaway)"
task users -- grant bob mcp-admin
task users -- add carol --roles mcp-user --first Carol --last Throwaway
git -C $REPO diff -U0 -- course/platform/components/keycloak/values.yaml
echo "== task users -- status"; task users -- status
echo "== task users -- apply"; t=$(date +%s); task users -- apply; echo "apply took $(( $(date +%s)-t )) s"
echo "== old token (issued before the change)"; $HW/tools/claims.sh <<<"$OLD" | jq -c .roles; echo "tools/list: $(tools $OLD)"
NEW=$($T bob); echo "== new token"; $HW/tools/claims.sh <<<"$NEW" | jq -c .roles; echo "tools/list: $(tools $NEW)"
echo "== carol signs in"; $T carol | $HW/tools/claims.sh
