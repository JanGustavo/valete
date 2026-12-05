BINARY       := valete
BINDIR       ?= $(HOME)/.local/bin
BASH_COMPDIR ?= $(HOME)/.local/share/bash-completion/completions
VERSION      ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT       ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE         ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS      := -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build install install-completion test vet fmt check clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/valete

install: build install-completion
	mkdir -p $(BINDIR)
	install -m 0755 $(BINARY) $(BINDIR)/$(BINARY)

install-completion: build
	mkdir -p $(BASH_COMPDIR)
	./$(BINARY) completion bash > $(BASH_COMPDIR)/$(BINARY)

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
