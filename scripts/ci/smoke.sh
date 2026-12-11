#!/usr/bin/env bash
set -euo pipefail

dir=${1:?usage: smoke.sh RUNTIME_DIR}
socket="$dir/node.sock"
for (( attempt=0; attempt<100; attempt++ )); do
  [[ ! -S $socket ]] || break
  sleep .05
done
curl=(curl -fsS --max-time 15 --unix-socket "$socket")
"${curl[@]}" -H 'Content-Type: application/json' --data '{"config":"{}"}' http://localhost/v1/start |
  jq -e '.started == true and .core_version == "26.10.21" and (.execution_id | length > 0)' >/dev/null
"${curl[@]}" http://localhost/v1/stats/runtime | jq -e '.num_goroutine > 0' >/dev/null
"${curl[@]}" -X POST http://localhost/v1/stop
"${curl[@]}" http://localhost/v1/info | jq -e '.started == false' >/dev/null
XRAY_NODE_PACKAGE_RUNTIME="$dir" go test -count=1 -run '^TestPackagedTransports$' ./internal/grpcapi
