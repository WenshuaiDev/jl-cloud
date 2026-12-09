#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT_DIR"
source "$ROOT_DIR/scripts/resolve-buf.sh"

for module_dir in iot-platform/contracts iot-platform/controlapi; do
  echo "==> generating ${module_dir}"
  (cd "$module_dir" && "$BUF_BIN" generate . --template buf.gen.yaml)
done
