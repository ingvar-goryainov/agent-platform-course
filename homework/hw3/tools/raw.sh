#!/usr/bin/env bash
# raw.sh USER METHOD PARAMS : one MCP call through the gateway, with the HTTP status
. "$(dirname "$0")/env.sh"
kubectl --context kind-platform -n agentgateway-system port-forward svc/agentgateway-proxy 18092:8080 >/dev/null 2>&1 & pf=$!; trap 'kill $pf' EXIT; sleep 2
VK=$(kc -n kagent get secret agentgateway-virtual-keys -o jsonpath='{.data.mcp}' | base64 -d)
JWT=${JWT:-$($LABS/L3.3-keycloak-authz/get-token.sh $1)}
H=(-H 'content-type: application/json' -H 'accept: application/json, text/event-stream' -H "x-api-key: $VK" -H "authorization: Bearer $JWT")
SID=$(curl -s -D - -o /dev/null "${H[@]}" -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"0"}}}' http://127.0.0.1:18092/mcp/course-tools | tr -d '\r' | awk 'tolower($1)=="mcp-session-id:"{print $2}')
[ -z "$SID" ] || H+=(-H "mcp-session-id: $SID")
curl -s -o /dev/null "${H[@]}" -d '{"jsonrpc":"2.0","method":"notifications/initialized"}' http://127.0.0.1:18092/mcp/course-tools
curl -s -w '\nHTTP %{http_code}\n' "${H[@]}" -d '{"jsonrpc":"2.0","id":4,"method":"'$2'","params":'"$3"'}' http://127.0.0.1:18092/mcp/course-tools
