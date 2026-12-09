# shellcheck shell=bash
if command -v buf >/dev/null 2>&1; then
  BUF_BIN=buf
elif [[ -x "$(go env GOPATH)/bin/buf" ]]; then
  BUF_BIN="$(go env GOPATH)/bin/buf"
else
  echo "buf not found; run make tools or install buf" >&2
  exit 1
fi
