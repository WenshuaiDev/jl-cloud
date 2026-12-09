#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <module-dir>" >&2
  exit 2
fi

MODULE_DIR=$1
ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$MODULE_DIR"

internal_modules=(
  github.com/WenshuaiDev/jl-cloud/shared/stream
  github.com/WenshuaiDev/jl-cloud/shared/platform
  github.com/WenshuaiDev/jl-cloud/iot-platform/contracts
  github.com/WenshuaiDev/jl-cloud/iot-platform/controlapi
  github.com/WenshuaiDev/jl-cloud/iot-platform/pipeline
)
internal_paths=(
  "$ROOT_DIR/shared/stream"
  "$ROOT_DIR/shared/platform"
  "$ROOT_DIR/iot-platform/contracts"
  "$ROOT_DIR/iot-platform/controlapi"
  "$ROOT_DIR/iot-platform/pipeline"
)

cleanup() {
  for module in "${internal_modules[@]}"; do
    go mod edit -dropreplace="$module" 2>/dev/null || true
  done
}
trap cleanup EXIT

for i in "${!internal_modules[@]}"; do
  go mod edit -replace="${internal_modules[$i]}=${internal_paths[$i]}"
done
GOWORK=off go mod tidy
