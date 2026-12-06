BINARY       := valete
BINDIR       ?= $(HOME)/.local/bin
BASH_COMPDIR ?= $(HOME)/.local/share/bash-completion/completions
VERSION      ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT       ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE         ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

# Flags padrão de desenvolvimento
LDFLAGS      := -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

# Flags de otimização máxima para o Release
# -s: Omete a tabela de símbolos (remover informações de debug)
# -w: Omete as informações de DWARF (impede uso de debuggers como gdb/delve)
RELEASE_LDFLAGS := $(LDFLAGS) -s -w

.PHONY: build release install install-completion test vet fmt check clean

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/valete

# Alvo Release: Otimiza tamanho, remove debug e comprime se o upx estiver instalado
release:
	GOOS=linux GOARCH=amd64 go build \
		-gcflags="all=-B -C" \
		-ldflags "$(RELEASE_LDFLAGS)" \
		-trimpath \
		-o $(BINARY) ./cmd/valete
	@if command -v upx > /dev/null; then \
		echo "Comprimindo binário com UPX..."; \
		upx --brute $(BINARY); \
	else \
		echo "UPX não instalado. Para reduzir ainda mais o tamanho, instale o 'upx'."; \
	fi

install: release install-completion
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
