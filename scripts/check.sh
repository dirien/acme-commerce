#!/usr/bin/env bash
# Same gate as `make check`, for machines without make (some agent runners).
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT="$PWD"
for s in inventory orders; do (cd "services/$s" && go generate ./...); done
git diff --exit-code -- '*.gen.go' || { echo "generated code is stale: run go generate and commit"; exit 1; }
for m in pkg/httpx services/inventory services/orders test/e2e; do
  echo "lint $m"; (cd "$m" && golangci-lint run --config "$ROOT/.golangci.yml" --build-tags=e2e ./...)
done
for m in pkg/httpx services/inventory services/orders; do (cd "$m" && go test -race -count=1 ./...); done
