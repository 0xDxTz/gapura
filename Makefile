VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
PKG     := github.com/0xDxTz/game-panel/internal/version
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT)

.PHONY: build go web types dev check test clean

build: web go                                    ## one binary with the UI inside

go:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/gapura ./cmd/gapura

web/node_modules: web/package-lock.json
	cd web && npm ci && touch node_modules

web: web/node_modules
	cd web && npm run build

types:                                           ## Go API types -> TypeScript
	go run github.com/gzuidhof/tygo@v0.2.21 generate

dev: web/node_modules
	@trap 'kill 0' INT TERM EXIT; \
	go run ./cmd/gapura serve --data ./data --dev & \
	(cd web && npm run dev) & wait

test:
	go test ./...

check: web/node_modules
	test -z "$$(gofmt -l cmd internal templates web/*.go)"
	go vet ./...
	go test -race ./...
	cd web && npm run check && npm test && npm run build

clean:
	rm -rf bin web/dist/assets
