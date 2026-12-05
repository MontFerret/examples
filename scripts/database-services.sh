#!/usr/bin/env bash
# Starts disposable PostgreSQL and Redis servers on loopback for running the
# database examples by hand. Stop them with Ctrl+C; their data is not kept.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=database.env
. scripts/database.env

postgres_image="${POSTGRES_IMAGE:-$POSTGRES_IMAGE_DEFAULT}"
redis_image="${REDIS_IMAGE:-$REDIS_IMAGE_DEFAULT}"
postgres_port="${POSTGRES_PORT:-5432}"
redis_port="${REDIS_PORT:-6379}"
postgres="ferret-examples-postgres-dev"
redis="ferret-examples-redis-dev"

cleanup() {
	docker rm -f "$redis" "$postgres" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

docker run --detach --rm --name "$postgres" --publish "127.0.0.1:$postgres_port:5432" \
	--env POSTGRES_USER="$POSTGRES_FIXTURE_USER" \
	--env POSTGRES_PASSWORD="$POSTGRES_FIXTURE_PASSWORD" \
	--env POSTGRES_INITDB_ARGS="$POSTGRES_FIXTURE_INITDB_ARGS" \
	--env POSTGRES_DB=examples \
	--tmpfs /var/lib/postgresql \
	"$postgres_image" >/dev/null
docker run --detach --rm --name "$redis" --publish "127.0.0.1:$redis_port:6379" \
	"$redis_image" redis-server --save "" --appendonly no >/dev/null

echo "PostgreSQL: postgres://$POSTGRES_FIXTURE_USER:<fixture password>@127.0.0.1:$postgres_port/examples?sslmode=disable (see scripts/database.env)" >&2
echo "Redis:      redis://127.0.0.1:$redis_port/0" >&2
echo "Press Ctrl+C to stop and remove both containers." >&2
docker logs --follow "$postgres" >/dev/null 2>&1 || true
