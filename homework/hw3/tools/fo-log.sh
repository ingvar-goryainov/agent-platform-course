#!/usr/bin/env bash
# fo-log.sh : the gateway's access log for the route /failover: time, status, provider, model
. "$(dirname "$0")/env.sh"
kc -n agentgateway-system logs deploy/agentgateway-proxy --since=15m | grep 'route=agentgateway-system/llm-failover' | awk '{t=$1; s=p=m="-"; for(i=2;i<=NF;i++){split($i,a,"="); if(a[1]=="http.status")s=a[2]; if(a[1]=="gen_ai.provider.name")p=a[2]; if(a[1]=="gen_ai.request.model")m=a[2]} print t, s, p, m}'
