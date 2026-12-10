#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT_DIR"

failures=0
check_absent() {
  local description=$1
  local pattern=$2
  shift 2
  if rg -n "$pattern" "$@" >/tmp/architecture-check.out 2>/dev/null; then
    echo "architecture violation: ${description}" >&2
    cat /tmp/architecture-check.out >&2
    failures=$((failures + 1))
  fi
}

check_absent \
  "shared modules must not import iot-platform" \
  'github\.com/WenshuaiDev/jl-cloud/iot-platform' \
  shared --glob '*.go'

check_absent \
  "shared/platform must not define YAML configuration schema fields" \
  'yaml:"' \
  shared/platform --glob '*.go' --glob '!**/*_test.go'

check_absent \
  "shared/platform must not define environment-bound configuration fields" \
  'env:"' \
  shared/platform --glob '*.go' --glob '!**/*_test.go'

check_absent \
  "pipeline must not import infrastructure, transports, or shared/platform" \
  'github\.com/(twmb/franz-go|jackc/pgx|redis/go-redis|aws/aws-sdk-go-v2|go-kratos/kratos|WenshuaiDev/jl-cloud/shared/platform)' \
  iot-platform/pipeline --glob '*.go'

check_absent \
  "business service code must not import object-store vendor SDKs" \
  'github\.com/(aws/aws-sdk-go-v2|minio/minio-go)' \
  iot-platform/services --glob '*.go'

check_absent \
  "GORM is forbidden" \
  'gorm\.io/gorm' \
  . --glob '*.go' --glob '!iot-platform/*/gen/**'

for service in iot-access iot-core iot-data; do
  for other in iot-access iot-core iot-data; do
    [[ "$service" == "$other" ]] && continue
    check_absent \
      "service ${service} must not import service ${other}" \
      "github\\.com/WenshuaiDev/jl-cloud/iot-platform/services/${other}" \
      "iot-platform/services/${service}" --glob '*.go'
  done
done

if rg -n '^replace\b' --glob 'go.mod' . >/tmp/architecture-check.out 2>/dev/null; then
  echo "architecture violation: committed go.mod files must not contain local replace directives" >&2
  cat /tmp/architecture-check.out >&2
  failures=$((failures + 1))
fi

if [[ -d monitoring ]]; then
  check_absent \
    "monitoring must not import IoT service internals" \
    'github\.com/WenshuaiDev/jl-cloud/iot-platform/services' \
    monitoring --glob '*.go'
fi

if [[ $failures -ne 0 ]]; then
  exit 1
fi
echo "architecture checks passed"
