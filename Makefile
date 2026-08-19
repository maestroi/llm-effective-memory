.PHONY: build test fmt vet install dist smoke

PREFIX ?= $(HOME)/go/bin
BINARY := agent-memory
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/maestroi/llm-effective-memory/internal/mcp.Version=$(VERSION)

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/memory-mcp

test:
	go test ./...

fmt:
	gofmt -w $(shell find . -name '*.go' -not -path './.git/*')

vet:
	go vet ./...

install: build
	mkdir -p $(PREFIX)
	install -m 755 bin/$(BINARY) $(PREFIX)/$(BINARY)
	cp $(PREFIX)/$(BINARY) $(PREFIX)/memory-mcp
	@echo "installed $(PREFIX)/$(BINARY) ($(VERSION))"
	@$(PREFIX)/$(BINARY) version

dist:
	scripts/build-release.sh

smoke: build
	tmpdir=$$(mktemp -d) && \
	git -C $$tmpdir init -q && \
	git -C $$tmpdir config user.email t@example.com && \
	git -C $$tmpdir config user.name t && \
	./bin/$(BINARY) init --root $$tmpdir --instructions && \
	./bin/$(BINARY) status --root $$tmpdir && \
	rm -rf $$tmpdir
