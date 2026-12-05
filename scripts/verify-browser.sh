#!/usr/bin/env bash
# Runs the browser-backed tests against a dedicated, disposable Chromium.
#
# Chromium runs in the pinned MontFerret image. The tests run in a Go
# container that joins the browser container's network namespace, so the
# browser reaches the fixture server on 127.0.0.1 exactly as the tests do.
# No personal browser profile or host browser is involved.
set -euo pipefail

cd "$(dirname "$0")/.."

chromium_image="${CHROMIUM_IMAGE:-ghcr.io/montferret/chromium:156.0.8078.80}"
go_image="${GO_IMAGE:-golang:$(awk '/^go /{print $2}' go.mod)}"
name="ferret-examples-chromium-$$"

cleanup() {
	docker rm -f "$name" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

echo "Starting $chromium_image" >&2
docker run --detach --rm --platform linux/amd64 --name "$name" "$chromium_image" >/dev/null

# Module and build caches persist in named volumes between local runs.
docker run --rm \
	--network "container:$name" \
	--volume "$PWD:/src" \
	--volume ferret-examples-gomod:/go/pkg/mod \
	--volume ferret-examples-gobuild:/root/.cache/go-build \
	--workdir /src \
	--env FERRET_EXAMPLES_CDP=http://127.0.0.1:9222 \
	--env GOFLAGS=-mod=readonly \
	"$go_image" \
	go test -race -tags browser -count=1 -run '^TestBrowser' -v ./internal/cli
