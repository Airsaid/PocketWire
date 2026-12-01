PREFIX ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/Airsaid/PocketWire/internal/cli.version=$(VERSION:v%=%)

GOLANGCI_LINT_VERSION := v2.15.0

.PHONY: build test check lint install

build:
	go build -ldflags "$(LDFLAGS)" -o bin/pocketwire ./cmd/pocketwire

test:
	go vet ./...
	go test ./...

check:
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
	go test -race ./...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

install:
	go build -ldflags "$(LDFLAGS)" -o $(PREFIX)/bin/pocketwire ./cmd/pocketwire
	@echo "installed $(PREFIX)/bin/pocketwire"
