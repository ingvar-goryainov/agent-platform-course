card=$GW/agents/$AGENT/.well-known/agent-card.json
p() { echo "== $1"; shift; curl -s -m 15 -w '\n   HTTP %{http_code}\n' "$@" | head -c 300; }
code() { echo "== $1"; shift; curl -s -m 15 -o /dev/null -w '   HTTP %{http_code}\n' "$@"; }
code "a. no virtual key, good token" $card -H "Authorization: Bearer $TOKEN"
p    "b. virtual key, no token" $card -H "x-api-key: $VKEY"
p    "c. virtual key, a string that is not a token" $card -H "x-api-key: $VKEY" -H "Authorization: Bearer not-a-token"
p    "d. virtual key, token with a changed signature" $card -H "x-api-key: $VKEY" -H "Authorization: Bearer ${TOKEN%.*}.$(printf 'A%.0s' $(seq 1 342))"
EXP=$(kc -n kagent get secret gateway-mcp-auth -o jsonpath='{.data.Authorization}' | base64 -d | cut -d' ' -f2)
echo "   expired token: $(( $(date +%s) - $(jq -Rr 'split(".")[1]|gsub("-";"+")|gsub("_";"/")|@base64d|fromjson|.exp' <<<"$EXP") )) s after exp"
p    "e. virtual key, expired token (the one of L3.3 step 5)" $card -H "x-api-key: $VKEY" -H "Authorization: Bearer $EXP"
echo "== f. audience: the token alice got through platform-cli"; $HW/tools/claims.sh <<<"$TOKEN" | jq -c '{aud,azp}'
code "   ...is it accepted for the agents?" $card -H "x-api-key: $VKEY" -H "Authorization: Bearer $TOKEN"
echo "== g. Go client with a wrong token"; (cd client && A2A_URL=$GW/agents/$AGENT A2A_TOKEN=not-a-token A2A_VKEY=$VKEY go run . 2>&1 | head -3)
