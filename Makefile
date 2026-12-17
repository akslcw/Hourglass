GO := mise exec -- go
BIN_DIR := bin

.PHONY: web build build-core build-windows test run

web:
	cd web && npm run build

build: web build-core

build-core:
	mkdir -p $(BIN_DIR)
	cd core && $(GO) build -trimpath -ldflags="-s -w" -o ../$(BIN_DIR)/hourglass ./cmd/hourglass

build-windows: web
	mkdir -p $(BIN_DIR)
	cd core && GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w" -o ../$(BIN_DIR)/hourglass.exe ./cmd/hourglass

test:
	cd core && $(GO) vet ./... && $(GO) test -race ./...
	cd web && npm test

run:
	cd core && $(GO) run ./cmd/hourglass run
