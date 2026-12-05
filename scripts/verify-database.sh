#!/usr/bin/env bash
# Runs the PostgreSQL and Redis tests against dedicated, disposable servers.
#
# PostgreSQL and Redis run from pinned images. Redis and the Go test container
# join the PostgreSQL container's network namespace, so every service is on
# 127.0.0.1 and nothing listens on the host. The tests create their own
# databases and key prefixes, and fail when a service is unavailable.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=database.env
. scripts/database.env

postgres_image="${POSTGRES_IMAGE:-$POSTGRES_IMAGE_DEFAULT}"
redis_image="${REDIS_IMAGE:-$REDIS_IMAGE_DEFAULT}"
go_image="${GO_IMAGE:-golang:$(awk '/^go /{print $2}' go.mod)}"
postgres="ferret-examples-postgres-$$"
redis="ferret-examples-redis-$$"

cleanup() {
	docker rm -f "$redis" "$postgres" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

echo "Starting $postgres_image and $redis_image" >&2
docker run --detach --rm --name "$postgres" \
	--env POSTGRES_USER="$POSTGRES_FIXTURE_USER" \
	--env POSTGRES_PASSWORD="$POSTGRES_FIXTURE_PASSWORD" \
	--env POSTGRES_INITDB_ARGS="$POSTGRES_FIXTURE_INITDB_ARGS" \
	--env POSTGRES_DB=postgres \
	--tmpfs /var/lib/postgresql \
	"$postgres_image" >/dev/null
docker run --detach --rm --name "$redis" --network "container:$postgres" \
	"$redis_image" redis-server --save "" --appendonly no >/dev/null

# Readiness is checked by the tests themselves with bounded polling.
# Module and build caches persist in named volumes between local runs.
docker run --rm \
	--network "container:$postgres" \
	--volume "$PWD:/src" \
	--volume ferret-examples-gomod:/go/pkg/mod \
	--volume ferret-examples-gobuild:/root/.cache/go-build \
	--workdir /src \
	--env FERRET_EXAMPLES_POSTGRES_URL="postgres://$POSTGRES_FIXTURE_USER:$POSTGRES_FIXTURE_PASSWORD@127.0.0.1:5432/postgres?sslmode=disable" \
	--env FERRET_EXAMPLES_REDIS_URL="redis://127.0.0.1:6379/0" \
	--env GOFLAGS=-mod=readonly \
	"$go_image" \
	go test -race -tags database -count=1 -run '^TestDatabase' -v ./internal/...
