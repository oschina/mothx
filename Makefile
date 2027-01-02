.PHONY: help build build-all install test test-all test-ui test-npm test-pypi fuzz lint fmt clean run serve docs-llms docs-models
.PHONY: ui-install ui-build ui-dev ui-preview
.PHONY: native-build native-install native-dev native-test test-compat native-vet native-fmt native-dist native-dist-linux native-dist-linux-arm64 native-dist-darwin native-dist-windows native-dist-windows-arm64 native-clean
.PHONY: build-linux build-linux-loong64 build-linux-musl build-darwin build-windows
.PHONY: build-freebsd build-openbsd build-netbsd
.PHONY: dist dist-linux dist-darwin dist-windows
.PHONY: dist-freebsd dist-openbsd dist-netbsd
.PHONY: dist-linux-loong64
.PHONY: dist-deb dist-tarball dist-zip dist-installers
.PHONY: npm-clean clean-all checksums
.PHONY: npm-version npm-binaries npm-packages npm-packages-if-needed npm-pack npm-verify-platforms npm-publish-all npm-publish-pre npm-publish
.PHONY: build-all-if-needed
.PHONY: pypi-version pypi-packages pypi-pack pypi-publish pypi-publish-pre

# Variables
BINARY_NAME=mothx
VERSION=$(or $(GITEE_BRANCH),$(shell git describe --tags --always --dirty 2>/dev/null),unknown)
FUZZTIME ?= 10s
PRE_VERSION=$(if $(filter %-pre,$(VERSION)),$(VERSION),$(VERSION)-pre)
LDFLAGS=-ldflags "-s -w -X main.version=$(VERSION) -X github.com/oschina/mothx/internal/version.Version=$(VERSION) -X github.com/oschina/mothx/internal/ua.Version=$(VERSION)"
GOBUILD_FLAGS=-trimpath
DIST_DIR=dist
CHECKSUM_FILE=$(DIST_DIR)/checksums.txt

# Cross-platform artifacts produced by `build-all` and consumed by the npm
# platform packages (keep in sync with scripts/build-npm-packages.sh).
PLATFORM_BINARIES = \
	bin/mothx-linux-amd64 bin/mothx-linux-arm64 bin/mothx-linux-loong64 \
	bin/mothx-linux-ppc64le bin/mothx-linux-s390x bin/mothx-linux-riscv64 \
	bin/mothx-linux-musl-amd64 bin/mothx-linux-musl-arm64 \
	bin/mothx-darwin-amd64 bin/mothx-darwin-arm64 \
	bin/mothx-windows-amd64.exe bin/mothx-windows-arm64.exe \
	bin/mothx-runner-windows-amd64.exe bin/mothx-runner-windows-arm64.exe \
	bin/mothx-freebsd-amd64 bin/mothx-freebsd-arm64 \
	bin/mothx-openbsd-amd64 bin/mothx-openbsd-arm64 \
	bin/mothx-netbsd-amd64

PYTHON ?= python3
NPM ?= npm
NPM_PUBLISH_IF_NEEDED = NPM="$(NPM)" node scripts/npm-publish-if-needed.js

# Python venv for PyPI builds (isolated from system Python)
PYPI_VENV := $(CURDIR)/pypi/.venv-build
PYPI_PYTHON := $(PYPI_VENV)/bin/python

# Create venv and install build deps (idempotent — only runs if venv is missing)
$(PYPI_VENV)/bin/python:
	@echo "Creating PyPI build venv..."
	python3 -m venv $(PYPI_VENV)
	$(PYPI_VENV)/bin/pip install -q --upgrade "setuptools>=77.0.0" build twine
	@echo "PyPI build deps ready: $(PYPI_VENV)"

# UPX compression (only for Linux x86_64 binaries)
USE_UPX ?= true
ifeq ($(shell which upx 2>/dev/null),)
USE_UPX = false
endif
ifeq ($(USE_UPX),true)
UPX_CMD = upx -9
else
UPX_CMD = @true
endif

# Platforms and architectures (verified to compile; 32-bit blocked by larksuite SDK)
# linux:    amd64 arm64 loong64 ppc64le s390x riscv64
# darwin:   amd64 arm64
# windows:  amd64 arm64
# freebsd:  amd64 arm64
# openbsd:  amd64 arm64
# netbsd:   amd64

# Default target
help:
	@echo "VibeCoding Build System"
	@echo ""
	@echo "Build targets:"
	@echo "  build            Build for current platform"
	@echo "  build-linux      Build for Linux (amd64, arm64, loong64, ppc64le, s390x, riscv64)"
	@echo "  build-linux-loong64 Build for Linux LoongArch64"
	@echo "  build-linux-musl Build for Linux musl (amd64, arm64)"
	@echo "  build-darwin     Build for macOS (amd64, arm64)"
	@echo "  build-windows    Build for Windows (amd64, arm64)"
	@echo "  build-freebsd    Build for FreeBSD (amd64, arm64)"
	@echo "  build-openbsd    Build for OpenBSD (amd64, arm64)"
	@echo "  build-netbsd     Build for NetBSD (amd64)"
	@echo "  build-all        Build for all platforms and architectures"
	@echo ""
	@echo "Distribution targets:"
	@echo "  dist           Build all distribution packages"
	@echo "  dist-linux     Build Linux packages (tar.gz + deb)"
	@echo "  dist-darwin    Build macOS packages (tar.gz)"
	@echo "  dist-windows   Build Windows packages (zip)"
	@echo "  dist-freebsd   Build FreeBSD packages (tar.gz)"
	@echo "  dist-openbsd   Build OpenBSD packages (tar.gz)"
	@echo "  dist-netbsd    Build NetBSD packages (tar.gz)"
	@echo "  dist-linux-loong64 Build Linux LoongArch64 packages"
	@echo "  dist-deb       Build Debian packages only"
	@echo "  dist-tarball   Build tarball packages only"
	@echo "  dist-zip       Build zip packages only"
	@echo "  dist-installers Build self-extracting Windows/macOS installers"
	@echo ""
	@echo "NPM targets:"
	@echo "  npm-version       Sync version to npm package"
	@echo "  npm-packages      Build platform-specific npm packages"
	@echo "  npm-verify-platforms Verify published platform packages exist"
	@echo "  npm-pack          Pack mothx-installer, compatibility package, and all platform packages"
	@echo "  npm-publish-all   Publish mothx-installer, compatibility package, and all platform packages (reuses a validated bin/ build)"
	@echo "                    when present; set NPM_FORCE_BUILD=1 to force a rebuild)"
	@echo "  npm-publish-pre   Publish pre-release packages"
	@echo "  npm-binaries      [Legacy] Build all binaries into single package"
	@echo "  npm-publish       [Legacy] Publish main package only"
	@echo "  npm-clean         Remove npm package build artifacts"
	@echo ""
	@echo "MothX Native targets (primary desktop app):"
	@echo "  native-build       Build the native UI app for the current platform"
	@echo "  native-install     Install mothx-native and its runtime under GOBIN"
	@echo "  native-dev         Run the native UI app"
	@echo "  native-test        Run native UI tests"
	@echo "  test-compat        Check paths, sparse settings and Native ACP transport"
	@echo "  native-vet         Run Go vet and MyGo lifetime checks"
	@echo "  native-dist        Package the native app for the current platform"
	@echo "  native-dist-linux  Package the native app for Linux amd64"
	@echo "  native-dist-linux-arm64 Package the native app for Linux arm64"
	@echo "  native-dist-darwin Package the native app for macOS universal"
	@echo "  native-dist-windows Package the native app for Windows amd64"
	@echo "  native-dist-windows-arm64 Package the native app for Windows arm64"
	@echo "  native-clean       Remove native build artifacts"
	@echo ""
	@echo "Serve UI targets:"
	@echo "  ui-install        Install Serve Web UI dependencies"
	@echo "  ui-build          Build Serve Web UI into ui/dist"
	@echo "  ui-dev            Run Serve Web UI dev server"
	@echo "  ui-preview        Preview built Serve Web UI"
	@echo ""
	@echo "PyPI targets:"
	@echo "  pypi-version      Sync version to PyPI package"
	@echo "  pypi-packages     Build platform-specific PyPI wheels"
	@echo "  pypi-pack         Pack all PyPI wheels"
	@echo "  pypi-publish      Publish PyPI wheels"
	@echo "  pypi-publish-pre  Publish pre-release PyPI wheels"
	@echo ""
	@echo "Other targets:"
	@echo "  install        Install via go install"
	@echo "  test           Run tests"
	@echo "  test-all       Run Go, Web UI, native, npm, and PyPI tests"
	@echo "  test-ui        Run Web UI unit tests"
	@echo "  test-native    Run MothX Native tests"
	@echo "  test-npm       Run npm installer tests"
	@echo "  test-pypi      Run PyPI installer tests"
	@echo "  fuzz           Run fuzz targets (set FUZZTIME to change duration)"
	@echo "  lint           Run linter"
	@echo "  fmt            Format code"
	@echo "  clean          Remove Go build artifacts (bin/)"
	@echo "  clean-all      Remove everything including dist, npm, and native output"
	@echo "  checksums      Generate checksums for all dist files"
	@echo "  run            Build and run"
	@echo "  serve          Build and start serve mode"
	@echo "  docs-llms      Generate llms.txt indexes and full documentation files"
	@echo "  docs-models    Generate docs/provider-model-list.md from the built-in provider presets"
	@echo "  help           Show this help"

docs-llms:
	$(PYTHON) docs/scripts/generate-llms.py

docs-models:
	$(PYTHON) docs/scripts/generate-models.py

# Build for current platform
build:
	go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME) ./cmd/mothx
ifeq ($(shell go env GOOS),linux)
	chmod go-w bin/$(BINARY_NAME)
endif
ifeq ($(shell go env GOOS),windows)
	go build $(GOBUILD_FLAGS) -o bin/mothx-runner.exe github.com/startvibecoding/mothx-runner/cmd/mothx-runner
endif

# Platform builds
build-linux:
	@echo "Building for Linux..."
	@mkdir -p bin
	GOOS=linux GOARCH=amd64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-amd64 ./cmd/mothx
	GOOS=linux GOARCH=arm64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-arm64 ./cmd/mothx
	GOOS=linux GOARCH=loong64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-loong64 ./cmd/mothx
	GOOS=linux GOARCH=ppc64le go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-ppc64le ./cmd/mothx
	GOOS=linux GOARCH=s390x go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-s390x ./cmd/mothx
	GOOS=linux GOARCH=riscv64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-riscv64 ./cmd/mothx
	@echo "Compressing Linux x86_64 binary with UPX..."
	$(UPX_CMD) bin/$(BINARY_NAME)-linux-amd64

build-linux-loong64:
	@echo "Building for Linux LoongArch64..."
	@mkdir -p bin
	GOOS=linux GOARCH=loong64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-loong64 ./cmd/mothx

# musl: static build with CGO_ENABLED=0
build-linux-musl:
	@echo "Building for Linux musl..."
	@mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-musl-amd64 ./cmd/mothx
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-linux-musl-arm64 ./cmd/mothx
	@echo "Compressing Linux x86_64 musl binary with UPX..."
	$(UPX_CMD) bin/$(BINARY_NAME)-linux-musl-amd64

build-darwin:
	@echo "Building for macOS..."
	@mkdir -p bin
	GOOS=darwin GOARCH=amd64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-darwin-amd64 ./cmd/mothx
	GOOS=darwin GOARCH=arm64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-darwin-arm64 ./cmd/mothx

build-windows:
	@echo "Building for Windows..."
	@mkdir -p bin
	GOOS=windows GOARCH=amd64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-windows-amd64.exe ./cmd/mothx
	GOOS=windows GOARCH=arm64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-windows-arm64.exe ./cmd/mothx
	GOOS=windows GOARCH=amd64 go build $(GOBUILD_FLAGS) -o bin/mothx-runner-windows-amd64.exe github.com/startvibecoding/mothx-runner/cmd/mothx-runner
	GOOS=windows GOARCH=arm64 go build $(GOBUILD_FLAGS) -o bin/mothx-runner-windows-arm64.exe github.com/startvibecoding/mothx-runner/cmd/mothx-runner

build-freebsd:
	@echo "Building for FreeBSD..."
	@mkdir -p bin
	GOOS=freebsd GOARCH=amd64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-freebsd-amd64 ./cmd/mothx
	GOOS=freebsd GOARCH=arm64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-freebsd-arm64 ./cmd/mothx

build-openbsd:
	@echo "Building for OpenBSD..."
	@mkdir -p bin
	GOOS=openbsd GOARCH=amd64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-openbsd-amd64 ./cmd/mothx
	GOOS=openbsd GOARCH=arm64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-openbsd-arm64 ./cmd/mothx

build-netbsd:
	@echo "Building for NetBSD..."
	@mkdir -p bin
	GOOS=netbsd GOARCH=amd64 go build $(GOBUILD_FLAGS) $(LDFLAGS) -o bin/$(BINARY_NAME)-netbsd-amd64 ./cmd/mothx

# Build all platforms
build-all: build-linux build-linux-musl build-darwin build-windows build-freebsd build-openbsd build-netbsd
	@echo ""
	@echo "Build complete! Binaries in bin/"
	@printf 'version=%s\nrevision=%s\n' "$(VERSION)" "$$(git rev-parse HEAD 2>/dev/null || echo unknown)" > bin/.build-provenance
	@ls -lh bin/

# Install
install:
	go install $(GOBUILD_FLAGS) $(LDFLAGS) ./cmd/mothx
ifeq ($(shell go env GOOS),windows)
	go install $(GOBUILD_FLAGS) github.com/startvibecoding/mothx-runner/cmd/mothx-runner
endif

# Go tests (the historical default, including race detection)
test:
	go test -v -race ./...

# Cross-surface test suite. Keep the Go target above stable for contributors
# who only have the Go toolchain; this target verifies every maintained client
# and installer entry point as well.
test-all: test test-ui test-native test-npm test-pypi

test-ui:
	cd ui && $(NPM) test

test-native:
	$(MAKE) -C native test

test-npm:
	node --test scripts/*.test.js

test-pypi:
	PYTHONPATH=$(CURDIR)/pypi/src $(PYTHON) -m unittest discover -s pypi/tests -v

# Fuzz tests must run one package at a time because Go fuzzing does not accept
# multiple packages in a single invocation.
fuzz:
	go test ./internal/agent -run='^$$' -fuzz=FuzzSystemPromptProjectContext -fuzztime=$(FUZZTIME)
	go test ./internal/agent -run='^$$' -fuzz=FuzzSystemPromptGuidelines -fuzztime=$(FUZZTIME)
	go test ./internal/esm -run='^$$' -fuzz=. -fuzztime=$(FUZZTIME)
	go test ./internal/mcp -run='^$$' -fuzz=. -fuzztime=$(FUZZTIME)
	go test ./internal/tools -run='^$$' -fuzz=FuzzOptionalIntInRange -fuzztime=$(FUZZTIME)
	go test ./internal/tools -run='^$$' -fuzz=FuzzGrepToolExecute -fuzztime=$(FUZZTIME)
	go test ./internal/util -run='^$$' -fuzz=. -fuzztime=$(FUZZTIME)

# Controlled knowledge-base quality benchmark (proposal Phase C4). Writes the
# metric baseline to knowledge-benchmark.json and enforces regression thresholds.
knowledge-benchmark:
	scripts/knowledge-benchmark.sh

# Serve Web UI
ui-install:
	cd ui && $(NPM) ci

ui-build:
	cd ui && $(NPM) run build

ui-dev: build
	@echo "Starting serve backend on 127.0.0.1:7872..."
	@trap 'kill $${BACKEND_PID} 2>/dev/null; exit' INT TERM; \
	./bin/$(BINARY_NAME) serve --port 127.0.0.1:7872 --verbose & \
	BACKEND_PID=$$!; \
	for i in 1 2 3 4 5; do \
		if curl -s http://127.0.0.1:7872/health >/dev/null 2>&1; then break; fi; \
		sleep 1; \
	done; \
	cd ui && $(NPM) run dev; \
	EXIT_CODE=$$?; \
	kill $${BACKEND_PID} 2>/dev/null; \
	wait $${BACKEND_PID} 2>/dev/null; \
	exit $${EXIT_CODE}

native-build:
	$(MAKE) -C native build VERSION=$(VERSION)

native-install:
	$(MAKE) -C native install VERSION=$(VERSION)

native-dev:
	$(MAKE) -C native dev VERSION=$(VERSION)

native-test:
	$(MAKE) -C native test

test-compat:
	go test -short -p=1 -parallel=1 -timeout=60s -run '^Test(PathSeparator|JoinPath|NormalizePath|SaveGlobalSettingsPatchPreservesSparseFile)$$' ./internal/platform ./internal/config
	$(MAKE) -C native test-compat

native-vet:
	$(MAKE) -C native vet

native-fmt:
	$(MAKE) -C native fmt

native-dist:
	$(MAKE) -C native dist VERSION=$(VERSION)

native-dist-linux:
	$(MAKE) -C native dist-linux VERSION=$(VERSION)

native-dist-linux-arm64:
	$(MAKE) -C native dist-linux-arm64 VERSION=$(VERSION)

native-dist-darwin:
	$(MAKE) -C native dist-darwin VERSION=$(VERSION)

native-dist-windows:
	$(MAKE) -C native dist-windows VERSION=$(VERSION)

native-dist-windows-arm64:
	$(MAKE) -C native dist-windows-arm64 VERSION=$(VERSION)

native-clean:
	$(MAKE) -C native clean

ui-preview:
	cd ui && $(NPM) run preview

# Lint
# golangci-lint defaults to one worker per logical CPU, which can blow past a
# laptop's memory on this module, so cap the workers and the Go heap. Override
# on demand, e.g. `make lint LINT_CONCURRENCY=4 GOMEMLIMIT=4GiB`.
# Requires a golangci-lint built with a Go version >= the module's go directive.
LINT_CONCURRENCY ?= 2
LINT_TIMEOUT ?= 30m
GOMEMLIMIT ?= 6GiB
lint:
	GOMEMLIMIT=$(GOMEMLIMIT) GOGC=25 golangci-lint run -j $(LINT_CONCURRENCY) --timeout=$(LINT_TIMEOUT) ./...

# Format
fmt:
	gofmt -w .
	goimports -w .

# Clean
clean:
	rm -rf bin/

# NPM package build output: packed tarballs, platform package binaries,
# the generated postinstall wrapper, and installed dependencies.
npm-clean:
	rm -f npm/*.tgz npm/mothx/*.tgz npm/packages/*/*.tgz
	rm -rf npm/packages/*/bin npm/mothx/bin npm/node_modules npm/mothx/node_modules

# Clean all build output, including the npm and native artifacts.
clean-all: clean native-clean npm-clean
	rm -rf $(DIST_DIR)
	rm -f debug.log
	rm -rf pypi/dist pypi/build pypi/*.egg-info $(PYPI_VENV)

# Run
run: build
	./bin/$(BINARY_NAME)

# Start serve mode
serve: ui-build build
	./bin/$(BINARY_NAME) serve

# Distribution: tar.gz for Unix-like platforms
dist-tarball: build-linux build-linux-musl build-darwin build-freebsd build-openbsd build-netbsd
	@echo ""
	@echo "Creating tarball packages..."
	@for arch in amd64 arm64 loong64 ppc64le s390x riscv64; do \
		echo "  Packaging $(BINARY_NAME)-linux-$${arch}.tar.gz..."; \
		./scripts/build-tarball.sh linux $${arch} $(VERSION); \
	done
	@for arch in amd64 arm64; do \
		echo "  Packaging $(BINARY_NAME)-darwin-$${arch}.tar.gz..."; \
		./scripts/build-tarball.sh darwin $${arch} $(VERSION); \
	done
	@echo "  Packaging $(BINARY_NAME)-linux-musl-amd64.tar.gz..."; \
	./scripts/build-tarball.sh linux-musl amd64 $(VERSION)
	@echo "  Packaging $(BINARY_NAME)-linux-musl-arm64.tar.gz..."; \
	./scripts/build-tarball.sh linux-musl arm64 $(VERSION)
	@for arch in amd64 arm64; do \
		echo "  Packaging $(BINARY_NAME)-freebsd-$${arch}.tar.gz..."; \
		./scripts/build-tarball.sh freebsd $${arch} $(VERSION); \
	done
	@for arch in amd64 arm64; do \
		echo "  Packaging $(BINARY_NAME)-openbsd-$${arch}.tar.gz..."; \
		./scripts/build-tarball.sh openbsd $${arch} $(VERSION); \
	done
	@echo "  Packaging $(BINARY_NAME)-netbsd-amd64.tar.gz..."; \
	./scripts/build-tarball.sh netbsd amd64 $(VERSION)

# Distribution: deb for Linux
dist-deb: build-linux build-linux-musl
	@echo ""
	@echo "Creating Debian packages..."
	@for arch in amd64 arm64 loong64; do \
		echo "  Packaging $(BINARY_NAME)_$(VERSION)_$${arch}.deb..."; \
		./scripts/build-deb.sh $${arch} $(VERSION); \
	done
	@echo "  Packaging $(BINARY_NAME)_$(VERSION)_amd64-musl.deb..."; \
	./scripts/build-deb.sh amd64-musl $(VERSION)
	@echo "  Packaging $(BINARY_NAME)_$(VERSION)_arm64-musl.deb..."; \
	./scripts/build-deb.sh arm64-musl $(VERSION)

# Distribution: zip for Windows
dist-zip: build-windows
	@echo ""
	@echo "Creating Windows zip packages..."
	@for arch in amd64 arm64; do \
		echo "  Packaging $(BINARY_NAME)-windows-$${arch}.zip..."; \
		./scripts/build-zip.sh $${arch} $(VERSION); \
	done

# Distribution: self-extracting installers for non-developer desktop users.
# These are intentionally Linux-buildable and do not require Windows/macOS signing tools.
dist-installers: build-windows build-darwin
	@echo ""
	@echo "Creating self-extracting desktop installers..."
	./scripts/build-self-extract-installers.sh $(VERSION)

# Platform distributions
dist-linux: dist-deb dist-tarball
	@echo "Linux packages complete!"

dist-linux-loong64: build-linux-loong64
	@echo ""
	@echo "Creating Linux LoongArch64 packages..."
	./scripts/build-tarball.sh linux loong64 $(VERSION)
	./scripts/build-deb.sh loong64 $(VERSION)
	@echo "Linux LoongArch64 packages complete!"

dist-darwin: dist-tarball
	@echo "macOS packages complete!"

dist-windows: dist-zip
	@echo "Windows packages complete!"

dist-freebsd: build-freebsd
	@echo ""
	@echo "Creating FreeBSD packages..."
	@for arch in amd64 arm64; do \
		echo "  Packaging $(BINARY_NAME)-freebsd-$${arch}.tar.gz..."; \
		./scripts/build-tarball.sh freebsd $${arch} $(VERSION); \
	done
	@echo "FreeBSD packages complete!"

dist-openbsd: build-openbsd
	@echo ""
	@echo "Creating OpenBSD packages..."
	@for arch in amd64 arm64; do \
		echo "  Packaging $(BINARY_NAME)-openbsd-$${arch}.tar.gz..."; \
		./scripts/build-tarball.sh openbsd $${arch} $(VERSION); \
	done
	@echo "OpenBSD packages complete!"

dist-netbsd: build-netbsd
	@echo ""
	@echo "Creating NetBSD packages..."
	./scripts/build-tarball.sh netbsd amd64 $(VERSION)
	@echo "NetBSD packages complete!"

# Generate checksums
checksums:
	@echo "Generating checksums..."
	@cd $(DIST_DIR) && \
	find . -type f \( -name "*.tar.gz" -o -name "*.deb" -o -name "*.zip" \) | sort | \
	while read f; do \
		sha256sum "$$f"; \
	done > checksums.txt
	@echo "Checksums written to $(CHECKSUM_FILE)"
	@cat $(CHECKSUM_FILE)

# Build all distribution packages
dist: dist-linux dist-darwin dist-windows dist-freebsd dist-openbsd dist-netbsd checksums
	@echo ""
	@echo "=========================================="
	@echo "All distribution packages built!"
	@echo ""
	@echo "Location: $(DIST_DIR)/"
	@echo ""
	@ls -lh $(DIST_DIR)/*/* 2>/dev/null || true
	@echo ""
	@echo "Checksums: $(CHECKSUM_FILE)"
	@echo "=========================================="

# NPM targets
npm-version:
	./scripts/sync-npm-version.sh $(VERSION)

# Legacy: build all binaries into single package (use npm-packages instead)
npm-binaries: build-all
	@echo "WARNING: npm-binaries is deprecated, use npm-packages instead" >&2
	./scripts/build-npm.sh

# Build platform-specific packages
npm-packages: build-all
	./scripts/build-npm-packages.sh

# Reuse a completed local cross-platform build instead of recompiling every
# platform. The check refuses stale artifacts: the provenance stamped by
# build-all must match the current version, git revision, and dirty state, and
# no non-test build input may be newer than the oldest binary.
build-all-if-needed:
	@if [ "$(NPM_FORCE_BUILD)" = "1" ]; then \
		echo "NPM_FORCE_BUILD=1: rebuilding all platform binaries"; \
		$(MAKE) build-all || exit $$?; \
	elif reason=$$(scripts/check-npm-build-reuse.sh "$(VERSION)" $(PLATFORM_BINARIES)); then \
		echo "$$reason"; \
	else \
		echo "$$reason"; \
		echo "Rebuilding platform binaries..."; \
		$(MAKE) build-all || exit $$?; \
	fi

npm-packages-if-needed: build-all-if-needed
	./scripts/build-npm-packages.sh

# Pack main packages + platform packages
npm-pack: npm-version npm-packages
	@echo "Packing platform packages..."
	@set -e; for d in npm/packages/*/; do \
		if [ -f "$$d/package.json" ]; then \
			echo "  Packing $$(basename $$d)..."; \
			cd "$$d" && npm pack && cd - > /dev/null; \
			mv "$$d"/*.tgz npm/ 2>/dev/null || true; \
		fi; \
	done
	@echo "Packing mothx-installer package..."
	cd npm/mothx && npm pack
	mv npm/mothx/*.tgz npm/ 2>/dev/null || true
	@echo "Packing compatibility package..."
	cd npm && npm pack
	@echo "Done. Tarballs in npm/"

# Publish platform packages first, then main packages
npm-verify-platforms:
	node scripts/verify-npm-platform-packages.js npm/mothx/package.json

npm-publish-all: npm-version npm-packages-if-needed
	@echo "Publishing platform packages..."
	@set -e; for d in npm/packages/*/; do \
		if [ -f "$$d/package.json" ]; then \
			echo "  Publishing $$(basename $$d)..."; \
			$(NPM_PUBLISH_IF_NEEDED) --tag latest "$$d"; \
		fi; \
	done
	$(MAKE) npm-verify-platforms
	@echo "Publishing mothx-installer package..."
	$(NPM_PUBLISH_IF_NEEDED) --tag latest npm/mothx
	@echo "Publishing compatibility package..."
	$(NPM_PUBLISH_IF_NEEDED) --tag latest npm
	@echo "Published all packages!"

# Publish pre-release
npm-publish-pre:
	./scripts/sync-npm-version.sh $(PRE_VERSION)
	$(MAKE) npm-packages VERSION=$(PRE_VERSION)
	@echo "Publishing platform packages (pre-release)..."
	@set -e; for d in npm/packages/*/; do \
		if [ -f "$$d/package.json" ]; then \
			echo "  Publishing $$(basename $$d)..."; \
			$(NPM_PUBLISH_IF_NEEDED) --tag next "$$d"; \
		fi; \
	done
	$(MAKE) npm-verify-platforms
	@echo "Publishing mothx-installer package (pre-release)..."
	$(NPM_PUBLISH_IF_NEEDED) --tag next npm/mothx
	@echo "Publishing compatibility package (pre-release)..."
	$(NPM_PUBLISH_IF_NEEDED) --tag next npm
	@echo "Published all packages (pre-release)!"

# Legacy: publish main package only (use npm-publish-all instead)
npm-publish: npm-version npm-binaries
	@echo "WARNING: npm-publish is deprecated, use npm-publish-all instead" >&2
	$(NPM_PUBLISH_IF_NEEDED) --tag latest npm

# PyPI targets

# Target-specific variable: use the isolated venv for all PyPI operations
pypi-version: PYTHON := $(PYPI_PYTHON)
pypi-packages: PYTHON := $(PYPI_PYTHON)
pypi-pack: PYTHON := $(PYPI_PYTHON)
pypi-publish: PYTHON := $(PYPI_PYTHON)
pypi-publish-pre: PYTHON := $(PYPI_PYTHON)

pypi-version: $(PYPI_VENV)/bin/python
	PYTHON="$(PYTHON)" ./scripts/sync-pypi-version.sh $(VERSION)

# Build platform-specific wheels
pypi-packages: build-all $(PYPI_VENV)/bin/python
	PYTHON="$(PYTHON)" ./scripts/build-pypi-packages.sh

# Pack PyPI wheels
pypi-pack: pypi-version pypi-packages
	@echo "Done. Wheels in pypi/dist/"

# Publish PyPI wheels
pypi-publish: pypi-pack $(PYPI_VENV)/bin/python
	$(PYTHON) -m twine upload pypi/dist/*.whl

# Publish PyPI pre-release wheels
pypi-publish-pre:
	PYTHON="$(PYPI_PYTHON)" ./scripts/sync-pypi-version.sh $(PRE_VERSION)
	$(MAKE) pypi-packages VERSION=$(PRE_VERSION) PYTHON=$(PYPI_PYTHON)
	$(PYPI_PYTHON) -m twine upload pypi/dist/*.whl
