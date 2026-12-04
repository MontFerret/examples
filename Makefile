.PHONY: build fmt fmt-check lint test test-race verify

build:
	mkdir -p bin
	go build -mod=readonly -o bin/ferret-examples ./cmd/ferret-examples

fmt:
	gofmt -w cmd internal

fmt-check:
	@unformatted="$$(gofmt -l cmd internal)" || exit; \
		if [ -n "$$unformatted" ]; then printf '%s\n' "$$unformatted"; exit 1; fi

lint:
	go vet -mod=readonly ./...

test:
	go test -mod=readonly ./...

test-race:
	go test -mod=readonly -race ./...

verify: fmt-check lint build test test-race
