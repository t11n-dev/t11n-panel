VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DEV_CFG := dev/config.json

.PHONY: web build release dev-agent dev-panel dev-web test clean

## web: build the Vue SPA into internal/webui/dist (embedded by go:embed)
web:
	cd frontend && pnpm install --frozen-lockfile && pnpm build
	touch internal/webui/dist/.gitkeep

## build: local binary for this machine
build: web
	go build -ldflags "$(LDFLAGS)" -o bin/t11n ./cmd/t11n

## release: static linux binaries + checksums in dist/
release:
	rm -rf dist && mkdir -p dist
	for arch in amd64 arm64; do \
	  CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o dist/t11n ./cmd/t11n && \
	  tar -czf dist/t11n-linux-$$arch.tar.gz -C dist t11n && rm dist/t11n; \
	done
	cd dist && sha256sum *.tar.gz > SHA256SUMS 2>/dev/null || shasum -a 256 *.tar.gz > SHA256SUMS

test:
	go vet ./... && go test ./...

## dev-*: run each in its own terminal (config: dev/config.json, see README)
dev-agent:
	go run ./cmd/t11n agent -config $(DEV_CFG)
dev-panel:
	go run ./cmd/t11n panel -config $(DEV_CFG)
dev-web:
	cd frontend && pnpm dev

clean:
	rm -rf bin dist dev/data
