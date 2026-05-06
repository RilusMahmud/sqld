BIN := bin/sqld
PKG := ./cmd/sqld

.PHONY: all build test test-integration vet lint clean tidy

all: build

build:
	go build -o $(BIN) $(PKG)

test:
	go test ./...

test-integration:
	@which duckdb >/dev/null || (echo "duckdb not on PATH; skipping integration tests"; exit 0)
	go test -tags=integration ./...

vet:
	go vet ./...

lint:
	golangci-lint run

tidy:
	go mod tidy

clean:
	rm -rf bin
