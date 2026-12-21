GO := mise exec -- go
BIN_DIR := bin
VERSION ?= 0.5.0

.PHONY: web build build-core build-windows build-android test run install-service install-plugin

web:
	cd web && npm run build

build: web build-core

build-core:
	mkdir -p $(BIN_DIR)
	cd core && $(GO) build -trimpath -ldflags="-s -w" -o ../$(BIN_DIR)/hourglass ./cmd/hourglass

build-windows: web
	mkdir -p $(BIN_DIR)
	cd core && GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w -H=windowsgui" -o ../$(BIN_DIR)/hourglass-windows-amd64.exe ./cmd/hourglass
	cp $(BIN_DIR)/hourglass-windows-amd64.exe core/cmd/hourglass-setup/assets/hourglass.exe
	cd core && GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w -H=windowsgui" -o ../$(BIN_DIR)/Hourglass-Setup-$(VERSION).exe ./cmd/hourglass-setup
	rm -f core/cmd/hourglass-setup/assets/hourglass.exe

build-linux-arm64: web
	mkdir -p $(BIN_DIR)
	cd core && GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags="-s -w" -o ../$(BIN_DIR)/hourglass-linux-arm64 ./cmd/hourglass

test:
	cd core && $(GO) vet ./... && $(GO) test -race ./...
	cd web && npm test

run:
	cd core && $(GO) run ./cmd/hourglass run

install-service: build
	install -Dm755 $(BIN_DIR)/hourglass $(HOME)/.local/bin/hourglass
	install -Dm644 core/packaging/hourglass.service $(HOME)/.config/systemd/user/hourglass.service
	install -Dm644 core/packaging/hourglass-digest.service $(HOME)/.config/systemd/user/hourglass-digest.service
	install -Dm644 core/packaging/hourglass-digest.timer $(HOME)/.config/systemd/user/hourglass-digest.timer
	systemctl --user daemon-reload
	systemctl --user enable --now hourglass.service hourglass-digest.timer

install-plugin:
	mkdir -p $(HOME)/.config/omarchy/plugins/akslcw.hourglass/i18n
	cp -r omarchy-plugin/akslcw.hourglass/* $(HOME)/.config/omarchy/plugins/akslcw.hourglass/
	omarchy plugin validate $(HOME)/.config/omarchy/plugins/akslcw.hourglass

build-android:
	cd android && ANDROID_HOME="$${ANDROID_HOME:-$(HOME)/Android/Sdk}" mise exec java@temurin-17.0.20+101 -- ./gradlew assembleRelease --no-daemon
	mkdir -p $(BIN_DIR)
	cp android/app/build/outputs/apk/release/app-release.apk $(BIN_DIR)/hourglass-android.apk
