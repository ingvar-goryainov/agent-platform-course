#!/usr/bin/env bash
# kcadm.sh exists|roles USER | revoke USER ROLE | delete USER : Keycloak Admin API, as the console calls it
. "$(dirname "$0")/env.sh"
sec() { kc -n keycloak get secret keycloak-initial-admin -o jsonpath="{.data.$1}" | base64 -d; }
B=http://keycloak.localhost:8080; R=$B/admin/realms/platform
T=$(curl -s -d grant_type=password -d client_id=admin-cli --data-urlencode "username=$(sec username)" --data-urlencode "password=$(sec password)" $B/realms/master/protocol/openid-connect/token | jq -r .access_token)
A=(-H "Authorization: Bearer $T" -H 'content-type: application/json')
id=$(curl -s "${A[@]}" "$R/users?username=$2&exact=true" | jq -r '.[0].id // empty')
[ -n "$id" ] || { echo "$2: no such user in the realm"; exit 0; }
case $1 in
  exists) curl -s "${A[@]}" $R/users/$id | jq -c '{username,enabled}';;
  roles) echo "$2: $(curl -s "${A[@]}" $R/users/$id/role-mappings/realm | jq -c '[.[].name|select(startswith("mcp-"))]')";;
  revoke) body=$(curl -s "${A[@]}" $R/roles/$3 | jq -c '[{id,name}]'); curl -s -o /dev/null -w "DELETE role mapping $3 of $2: HTTP %{http_code}\n" -X DELETE "${A[@]}" $R/users/$id/role-mappings/realm -d "$body";;
  delete) curl -s -o /dev/null -w "DELETE user $2: HTTP %{http_code}\n" -X DELETE "${A[@]}" $R/users/$id;;
esac
