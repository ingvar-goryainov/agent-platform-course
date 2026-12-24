cd client
export A2A_URL=$GW/agents/$AGENT A2A_TOKEN=$TOKEN A2A_VKEY=$VKEY
echo "== 1. new session"; out=$(A2A_TEXT='Use get-sum to add 2 and 3.' go run .); echo "$out"
ctx=$(sed -n 's/.*context=\([^ ]*\).*/\1/p' <<<"$out" | head -1)
echo "== 2. same context: the Session continues"; A2A_CONTEXT_ID=$ctx A2A_TEXT='What did I ask you to add, and what was the result?' go run .
echo "== 3. streaming"; A2A_STREAM=1 A2A_TEXT='Use get-sum to add 4 and 5.' go run .
