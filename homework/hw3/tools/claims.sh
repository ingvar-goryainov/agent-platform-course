#!/usr/bin/env bash
# claims.sh : JWT on stdin, prints selected claims only
jq -Rc 'split(".")[1] | gsub("-";"+") | gsub("_";"/") | @base64d | fromjson | {iss, aud, sub, azp, roles: [.realm_access.roles[] | select(startswith("mcp-"))], lifetime_s: (.exp - .iat)}'
