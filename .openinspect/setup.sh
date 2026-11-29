#!/usr/bin/env bash
# OpenInspect runs this when it builds the repo image, so sessions start with
# the toolchain, dependencies and git hooks already in place.
set -euo pipefail

GO_VERSION="1.26.11"
GOLANGCI_VERSION="v2.15.0"
ARCH="$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')"

if ! go version 2>/dev/null | grep -q "go${GO_VERSION}"; then
  curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz" | tar -C /usr/local -xz
fi
export PATH="/usr/local/go/bin:${HOME}/go/bin:${PATH}"

if ! command -v golangci-lint >/dev/null 2>&1; then
  curl -fsSL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh \
    | sh -s -- -b "${HOME}/go/bin" "${GOLANGCI_VERSION}"
fi

for module in pkg/httpx services/inventory services/orders; do
  (cd "${module}" && go mod download)
done

make hooks
