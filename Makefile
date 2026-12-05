.PHONY: build fixtures fmt fmt-check lint test test-race verify verify-browser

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

test:
	go test -mod=readonly ./...

test-race:
	go test -mod=readonly -race ./...

verify: fmt-check lint build test test-race

# Requires Docker. Starts a disposable Chromium and runs the browser tests.
verify-browser:
	./scripts/verify-browser.sh
