VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
PKG     := github.com/0xDxTz/gapura/internal/version
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT)

OUT     ?= bin/gapura

.PHONY: build go web demo site site-dev types dev check test joins budget release-local clean

build: web go                                    ## one binary with the UI inside

go:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o $(OUT) ./cmd/gapura

web/node_modules: web/package-lock.json
	cd web && npm ci && touch node_modules

web: web/node_modules
	cd web && npm run build

demo: web/node_modules                           ## static demo in web/dist-demo, no server needed
	cd web && npm run build:demo

site/node_modules: site/package-lock.json
	cd site && npm ci && touch node_modules

site: web/node_modules site/node_modules         ## landing page and demo in site/dist, see site/README.md
	cd site && npm run check && npm run build

site-dev: site/node_modules                      ## landing page with hot reload on :4321, without the demo
	cd site && npm run dev

types:                                           ## Go API types -> TypeScript
	go run github.com/gzuidhof/tygo@v0.2.21 generate

dev: web/node_modules
	@trap 'kill 0' INT TERM EXIT; \
	go run ./cmd/gapura serve --data ./data --dev & \
	(cd web && npm run dev) & wait

test:
	go test ./...

# TEST is Java, JavaSleep, JavaRelay, Worlds, Velocity, Bedrock, BedrockRelay, PaperAfterBedrock, Terraria, TShock, Mumble or Luanti.
joins:                                           ## real players in real games, see tests/joins/README.md
	@[ -n "$(TEST)" ] || { echo "Say which: make joins TEST=Bedrock"; exit 2; }
	$(MAKE) go OUT=bin/joins/gapura VERSION=v0.0.0
	$(MAKE) go OUT=bin/joins/gapura-newer VERSION=v0.0.1
	cd tests/joins && GAPURA_BIN=$(CURDIR)/bin/joins/gapura GAPURA_BIN_NEW=$(CURDIR)/bin/joins/gapura-newer \
	  GAPURA_TEST_MINECRAFT_EULA=true JOINS_KEEP=$(CURDIR)/bin/joins go test -count 1 -v -timeout 30m -run '^Test$(TEST)$$' .

check: web/node_modules budget
	test -z "$$(gofmt -l cmd internal templates web/*.go)"
	go vet ./...
	go test -race ./...
	cd web && npm run check && npm test && npm run build

budget: web/node_modules                         ## is the first page load still small enough?
	cd web && npx vite build --manifest --emptyOutDir --outDir node_modules/.budget --logLevel error
	cd web && npx vite build --mode status --manifest .vite/status.json --outDir node_modules/.budget --logLevel error
	node .github/scripts/bundle-budget.mjs web/node_modules/.budget

release-local: web                               ## the files of a release, in dist/
	VERSION='$(VERSION)' sh packaging/release.sh

clean:
	rm -rf bin dist web/dist/assets web/dist-demo site/dist
