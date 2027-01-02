# MothX Native — pure Go desktop app built with MyGo.
#
# The app is a nested Go module. Use these targets from native/, or the
# matching native-* targets in the repository's root Makefile.

GO ?= go
MYGO ?= $(GO) tool mygo
OUT ?= build
BIN ?= $(OUT)/mothx-native
CGO_ENABLED ?= 0
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo unknown)
NATIVE_LDFLAGS ?= -s -w -X github.com/egoist/mygo.production=1 -X main.NativeBuildVersion=$(VERSION)
RUNTIME_LDFLAGS ?= -s -w -X main.version=$(VERSION) -X github.com/oschina/mothx/internal/version.Version=$(VERSION) -X github.com/oschina/mothx/internal/ua.Version=$(VERSION)
HOST_OS ?= $(shell $(GO) env GOOS)
HOST_ARCH ?= $(shell $(GO) env GOARCH)
RUNTIME_SUBDIR = $(HOST_OS)-$(HOST_ARCH)/bin
RUNTIME_EXE = $(if $(filter windows,$(HOST_OS)),.exe,)
RUNTIME_FILES = resources/$(RUNTIME_SUBDIR)/mothx$(RUNTIME_EXE)
ifeq ($(HOST_OS),windows)
RUNTIME_FILES += resources/$(RUNTIME_SUBDIR)/mothx-runner.exe
endif
export CGO_ENABLED

.DEFAULT_GOAL := help

.PHONY: help dev run build install test test-race vet fmt tidy dist dist-linux dist-linux-arm64 dist-darwin dist-windows dist-windows-arm64 runtime-helper-host runtime-helper-linux-amd64 runtime-helper-linux-arm64 runtime-helper-darwin-universal runtime-helper-windows-amd64 runtime-helper-windows-arm64 clean

help:
	@echo "MothX Native"
	@echo ""
	@echo "  make dev           Run the app with the development inspector"
	@echo "  make run           Same as dev"
	@echo "  make build         Build a stripped binary into $(BIN)"
	@echo "  make install       Install mothx-native and its runtime under GOBIN"
	@echo "  make test          Run transcript and headless UI tests"
	@echo "  make test-race     Run tests with the race detector"
	@echo "  make vet           Run go vet and MyGo lifetime/goroutine checks"
	@echo "  make fmt           Format Go sources"
	@echo "  make tidy          Tidy the module"
	@echo "  make dist          Package the app for the current platform"
	@echo "  make dist-linux    Package linux/amd64 (deb, rpm, tar.gz, PKGBUILD)"
	@echo "  make dist-linux-arm64 Package linux/arm64"
	@echo "  make dist-darwin   Package darwin/universal"
	@echo "  make dist-windows  Package windows/amd64"
	@echo "  make dist-windows-arm64 Package windows/arm64"
	@echo "  make runtime-helper-host Build the bundled mothx runtime for this host"
	@echo "  make clean         Remove $(OUT)/, .mygo/, and stray binaries"
	@echo ""
	@echo "Runtime selection: --mothx-bin, the persisted Settings > Runtime choice,"
	@echo "MOTHX_BIN, bundled resources, PATH, or the repository's ../bin/mothx fallback."

dev: runtime-helper-host
	$(GO) run -ldflags "$(NATIVE_LDFLAGS)" .

run: dev

build: runtime-helper-host
	@mkdir -p "$(OUT)"
	$(GO) build -trimpath -tags mygo_noinspector \
		-ldflags "$(NATIVE_LDFLAGS)" -o "$(BIN)" .

# MyGo resolves resources relative to the executable. Preserve the platform
# layout so the installed app can find its matching runtime.
install: build
	@set -eu; \
	bindir="$$($(GO) env GOBIN)"; \
	test -n "$$bindir" || { echo "Cannot determine GOBIN" >&2; exit 1; }; \
	mkdir -p "$$bindir/$(RUNTIME_SUBDIR)"; \
	install -m 755 $(RUNTIME_FILES) "$$bindir/$(RUNTIME_SUBDIR)/"; \
	install -m 755 "$(BIN)" "$$bindir/mothx-native$(RUNTIME_EXE)"; \
	echo "Installed $$bindir/mothx-native$(RUNTIME_EXE)"

ifeq ($(shell uname -s 2>/dev/null),Linux)
NATIVE_TEST_SCOPE := sh ./test-scope.sh
endif

.PHONY: test-compat
test test-race test-compat: export GOMAXPROCS := 1
test test-race test-compat: export GOMEMLIMIT ?= 640MiB

test-compat:
	$(NATIVE_TEST_SCOPE) $(GO) test -short -count=1 -p=1 -parallel=1 -timeout=60s ./internal/acp

test:
	$(NATIVE_TEST_SCOPE) $(GO) test -p=1 -parallel=1 ./...

test-race:
	CGO_ENABLED=1 $(NATIVE_TEST_SCOPE) $(GO) test -race -p=1 -parallel=1 ./...

vet:
	$(GO) vet ./...
	$(MYGO) vet .

fmt:
	gofmt -w .

tidy:
	$(GO) mod tidy

dist: runtime-helper-host
	MYGO_LDFLAGS="-X main.NativeBuildVersion=$(VERSION)" $(MYGO) build -version "$(VERSION)"

dist-linux: runtime-helper-linux-amd64
	GOFLAGS="-tags=mygo_nowebview" MYGO_LDFLAGS="-X main.NativeBuildVersion=$(VERSION)" $(MYGO) build -version "$(VERSION)" -platform linux/amd64

dist-linux-arm64: runtime-helper-linux-arm64
	GOFLAGS="-tags=mygo_nowebview" MYGO_LDFLAGS="-X main.NativeBuildVersion=$(VERSION)" $(MYGO) build -version "$(VERSION)" -platform linux/arm64

dist-darwin: runtime-helper-darwin-universal
	GOFLAGS="-tags=mygo_nowebview" MYGO_LDFLAGS="-X main.NativeBuildVersion=$(VERSION)" $(MYGO) build -version "$(VERSION)" -platform darwin/universal

dist-windows: runtime-helper-windows-amd64
	GOFLAGS="-tags=mygo_nowebview" MYGO_LDFLAGS="-X main.NativeBuildVersion=$(VERSION)" $(MYGO) build -version "$(VERSION)" -platform windows/amd64

dist-windows-arm64: runtime-helper-windows-arm64
	GOFLAGS="-tags=mygo_nowebview" MYGO_LDFLAGS="-X main.NativeBuildVersion=$(VERSION)" $(MYGO) build -version "$(VERSION)" -platform windows/arm64

runtime-helper-host:
ifeq ($(HOST_OS),windows)
	cd .. && CGO_ENABLED=0 GOOS=windows GOARCH=$(HOST_ARCH) $(GO) build -trimpath -o native/resources/$(RUNTIME_SUBDIR)/mothx-runner.exe github.com/startvibecoding/mothx-runner/cmd/mothx-runner
endif
	cd .. && CGO_ENABLED=0 GOOS=$(HOST_OS) GOARCH=$(HOST_ARCH) $(GO) build -trimpath -ldflags "$(RUNTIME_LDFLAGS)" -o native/resources/$(RUNTIME_SUBDIR)/mothx$(RUNTIME_EXE) ./cmd/mothx

runtime-helper-linux-amd64:
	cd .. && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(RUNTIME_LDFLAGS)" -o native/resources/linux-amd64/bin/mothx ./cmd/mothx

runtime-helper-linux-arm64:
	cd .. && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(RUNTIME_LDFLAGS)" -o native/resources/linux-arm64/bin/mothx ./cmd/mothx

runtime-helper-darwin-universal:
	cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build -trimpath -ldflags "$(RUNTIME_LDFLAGS)" -o native/resources/darwin-arm64/bin/mothx ./cmd/mothx
	cd .. && CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 $(GO) build -trimpath -ldflags "$(RUNTIME_LDFLAGS)" -o native/resources/darwin-amd64/bin/mothx ./cmd/mothx

runtime-helper-windows-amd64:
	$(MAKE) runtime-helper-host HOST_OS=windows HOST_ARCH=amd64

runtime-helper-windows-arm64:
	$(MAKE) runtime-helper-host HOST_OS=windows HOST_ARCH=arm64

clean:
	@rm -rf $(OUT)
	@rm -rf .mygo
	@rm -rf resources/*/bin
	@rm -f native native.exe
