#!/usr/bin/env bash
# tasks.sh AGENT CONTEXT_ID : tool calls and answers of a Session, read over A2A from the controller
. "$(dirname "$0")/env.sh"
kubectl --context kind-platform -n kagent port-forward svc/kagent-controller 18083:8083 >/dev/null 2>&1 & pf=$!; trap 'kill $pf' EXIT; sleep 2
curl -s http://127.0.0.1:18083/agents/kagent/$1 -H 'A2A-Version: 1.0' -H 'Content-Type: application/json' -H 'X-User-Id: admin@kagent.dev' \
  -d '{"jsonrpc":"2.0","id":"1","method":"ListTasks","params":{"contextId":"'$2'","includeArtifacts":true,"historyLength":50}}' |
  jq -c '.result.tasks[] | {state:.status.state, parts:[ (.history[]?, .artifacts[]?) | .parts[]? | (.data // .text) | if type=="object" then {name,args,response} else .[0:120] end ]}'
