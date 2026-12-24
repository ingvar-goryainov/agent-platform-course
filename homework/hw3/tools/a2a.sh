#!/usr/bin/env bash
# a2a.sh USER COMMAND... : port-forward to the gateway, TOKEN and VKEY in this process only
. "$(dirname "$0")/env.sh"
kubectl --context kind-platform -n agentgateway-system port-forward svc/agentgateway-proxy 18091:8080 >/dev/null 2>&1 & pf=$!; trap 'kill $pf' EXIT; sleep 2
export GW=http://127.0.0.1:18091 AGENT=kagent/tools-demo
export VKEY=$(kc -n kagent get secret agentgateway-virtual-keys -o jsonpath='{.data.mcp}' | base64 -d)
export TOKEN=$($LABS/L3.3-keycloak-authz/get-token.sh $1); shift
cd $LABS/L3.5-a2a-client; eval "$@"
