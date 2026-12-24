#!/usr/bin/env bash
. "$(dirname "$0")/env.sh"
job() { kc -n keycloak get job keycloak-realm-config -o jsonpath='{.metadata.uid}' | cut -c1-8; }
app() { kc -n argocd get application keycloak -o jsonpath='{.status.sync.status}/{.status.health.status}'; }
$HW/tools/kcadm.sh roles bob
$HW/tools/kcadm.sh revoke bob mcp-user
for i in 0 1 2 3 4; do echo "$(date +%T)  $($HW/tools/kcadm.sh roles bob)  Job $(job)  Application $(app)"; [ $i = 4 ] || sleep 60; done
echo "new token:"; $LABS/L3.3-keycloak-authz/get-token.sh bob | $HW/tools/claims.sh | jq -c .roles
