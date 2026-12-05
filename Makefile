BINARY := valete
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build test vet fmt check clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/valete

test:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

check:
	gofmt -l cmd internal
	go vet ./...
	go test -race ./...

clean:
	rm -f $(BINARY) coverage.out
