#!/bin/bash
# The Compose healthcheck of the cells prototype's servers and router: 0 when
# GET <path> (default /api/v1/readyz) on this container's port 8080 answers
# 200. Bash's /dev/tcp, because the image carries no HTTP client.
set -eu
exec 3<>/dev/tcp/127.0.0.1/8080
printf 'GET %s HTTP/1.0\r\nHost: localhost\r\n\r\n' "${1:-/api/v1/readyz}" >&3
IFS= read -r -t 5 status <&3
[[ "$status" == HTTP/1.?" 200 "* ]]
