.PHONY: build build-serve test vet fmt clean help

GO ?= go
PANEL_OUT ?= deploy/bin/x28panel
SERVE_OUT ?= dist/x28serve.exe

help:
	@echo "Kullanilabilir komutlar:"
	@echo "  make build        - x28panel (linux/arm64) derle -> deploy/bin/x28panel"
	@echo "  make build-serve  - x28serve (host) derle -> dist/x28serve.exe"
	@echo "  make test         - go test ./..."
	@echo "  make vet          - go vet ./..."
	@echo "  make fmt          - gofmt -l . (degisiklik yapmaz, listeler)"
	@echo "  make clean        - dist/ altini temizle (deploy/bin ve third_party korunur)"
	@echo "Windows'ta kanonik yol: scripts/build.ps1 ve scripts/test.ps1"

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "-s -w" -o $(PANEL_OUT) ./cmd/x28panel

build-serve:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-s -w" -o $(SERVE_OUT) ./cmd/x28serve

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

clean:
	rm -rf dist
