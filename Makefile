.PHONY: build database-services fixtures fmt fmt-check lint test test-race verify verify-browser verify-database

build:
	mkdir -p bin
	go build -mod=readonly -o bin/ferret-examples ./cmd/ferret-examples

fixtures:
	go run -mod=readonly ./cmd/ferret-fixtures --addr 127.0.0.1:8080

fmt:
	gofmt -w cmd internal

fmt-check:
	@unformatted="$$(gofmt -l cmd internal)" || exit; \
		if [ -n "$$unformatted" ]; then printf '%s\n' "$$unformatted"; exit 1; fi

lint:
	go vet -mod=readonly ./...
	go vet -mod=readonly -tags browser ./...
	go vet -mod=readonly -tags database ./...

test:
	go test -mod=readonly ./...

test-race:
	go test -mod=readonly -race ./...

verify: fmt-check lint build test test-race

# Requires Docker. Starts a disposable Chromium and runs the browser tests.
verify-browser:
	./scripts/verify-browser.sh

# Requires Docker. Starts disposable PostgreSQL and Redis servers and runs the
# database tests. Fails when a server is unavailable; nothing is skipped.
verify-database:
	./scripts/verify-database.sh

# Requires Docker. Serves disposable PostgreSQL and Redis on loopback for
# running the database examples by hand.
database-services:
	./scripts/database-services.sh
