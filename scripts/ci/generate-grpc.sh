#!/usr/bin/env bash
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
schema=internal/grpcapi/nodev1
protoc -I "$schema" --go_out="paths=source_relative:$schema" \
  --go-grpc_out="paths=source_relative:$schema" "$schema/node.proto"
