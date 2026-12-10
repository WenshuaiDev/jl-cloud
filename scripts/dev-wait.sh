#!/usr/bin/env bash
set -euo pipefail

wait_service() {
  local container=$1
  local deadline=$((SECONDS + 90))
  while (( SECONDS < deadline )); do
    local status running health
    status=$(docker inspect -f '{{.State.Status}}' "$container" 2>/dev/null || echo missing)
    running=$(docker inspect -f '{{.State.Running}}' "$container" 2>/dev/null || echo false)
    health=$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$container" 2>/dev/null || echo none)
    if [[ "$status" == "running" && "$running" == "true" && ( "$health" == "healthy" || "$health" == "none" ) ]]; then
      echo "==> ${container}: ready"
      return 0
    fi
    if [[ "$status" == "exited" || "$status" == "dead" ]]; then
      echo "==> ${container}: unexpected status ${status}" >&2
      docker logs "$container" 2>&1 | tail -80 >&2 || true
      return 1
    fi
    sleep 1
  done
  echo "timed out waiting for ${container}" >&2
  return 1
}

wait_one_shot() {
  local container=$1
  local deadline=$((SECONDS + 90))
  while (( SECONDS < deadline )); do
    local status code
    status=$(docker inspect -f '{{.State.Status}}' "$container" 2>/dev/null || echo missing)
    if [[ "$status" == "exited" ]]; then
      code=$(docker inspect -f '{{.State.ExitCode}}' "$container")
      if [[ "$code" == "0" ]]; then
        echo "==> ${container}: completed"
        return 0
      fi
      echo "==> ${container}: init failed with exit code ${code}" >&2
      docker logs "$container" 2>&1 | tail -80 >&2 || true
      return 1
    fi
    sleep 1
  done
  echo "timed out waiting for ${container}" >&2
  return 1
}

for container in jl-cloud-dev-kafka jl-cloud-dev-postgres jl-cloud-dev-timescaledb jl-cloud-dev-emqx jl-cloud-dev-valkey jl-cloud-dev-seaweedfs; do
  wait_service "$container"
done
for container in jl-cloud-dev-kafka-init jl-cloud-dev-seaweedfs-init; do
  wait_one_shot "$container"
done
