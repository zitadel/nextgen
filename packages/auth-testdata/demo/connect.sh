#!/bin/sh
# Tells the chat window about the to-do server, so that nobody has to set it up.
set -eu
chat=http://localhost:3000
until curl -sf -o /dev/null "$chat/health"; do sleep 2; done
until [ "$(curl -s -o /dev/null -w '%{http_code}' http://localhost:3002/mcp)" != 000 ]; do sleep 2; done
send() {
  curl --fail-with-body -sS -H 'Content-Type: application/json' -H "Authorization: Bearer ${token:-}" --data "$2" "$chat$1"
}
token=$(send /api/v1/auths/signin '{"email":"admin@localhost","password":"admin"}' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
# No release notes over the chat window at the first visit.
version=$(curl -sf "$chat/api/version" | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')
send /api/v1/users/user/settings/update "{\"ui\":{\"version\":\"$version\",\"showChangelog\":false}}" >/dev/null
info=$(send '/api/v1/configs/oauth/clients/register?type=mcp' \
  '{"url":"http://localhost:3002/mcp","client_id":"todos","client_secret":"demo-secret"}' |
  sed -n 's/.*"oauth_client_info":"\([^"]*\)".*/\1/p')
send /api/v1/configs/connectors "{\"TOOL_SERVER_CONNECTIONS\":[{\"type\":\"mcp\",\"url\":\"http://localhost:3002/mcp\",\"path\":\"\",\"auth_type\":\"oauth_2.1_static\",\"key\":\"\",\"config\":{\"enable\":true},\"info\":{\"id\":\"todos\",\"name\":\"To-dos\",\"oauth_client_id\":\"todos\",\"oauth_client_secret\":\"demo-secret\",\"oauth_client_info\":\"$info\"}}]}" >/dev/null
echo "Ready. Open $chat and sign in. To sign in as another user: $chat/oauth/clients/mcp:todos/authorize"
