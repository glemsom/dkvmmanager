# DKVM Manager Makefile
# Containerized builds using Docker

# ============================================================================
# Version and Build Configuration
# ============================================================================

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
# Canonical version source is VERSION file at repo root.
# version_gen.go is generated from VERSION — single source of truth.
# The bump-version target regenerates it automatically.
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

OUTPUT  := dkvmmanager

# ============================================================================
# Docker Configuration
# ============================================================================

# Pinned digests for reproducible builds (updated: 2027-01-01)
GOLANG_IMAGE := golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa
ALPINE_IMAGE := alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

DOCKER_GO := docker run --rm -w /build -v $(shell pwd):/build $(GOLANG_IMAGE) go

# ============================================================================
# Targets
# ============================================================================

.PHONY: generate-mod
generate-mod: ## Generate go.mod and go.sum in Docker, copy to host
	@echo "Generating go.mod and go.sum in Docker container..."
	@docker run --rm -w /build -v $(shell pwd):/build \
		$(GOLANG_IMAGE) sh -c '\
		apk add --no-cache git; \
		if [ ! -f go.mod ]; then \
			go mod init github.com/glemsom/dkvmmanager; \
		fi; \
		go mod download; \
		go mod tidy'
	@chown $$(id -u):$$(id -g) go.mod go.sum 2>/dev/null || true
	@echo "Done: go.mod and go.sum generated."

.PHONY: generate-version
generate-version: ## Generate internal/version/version_gen.go from VERSION file
	@printf '%s\n' '// Code generated from VERSION file. DO NOT EDIT.' '' 'package version' '' '// Version holds the current version of the application.' '// Can be overridden at build time using -ldflags.' 'var Version = "$(shell cat VERSION)" // x-release-please-version' > internal/version/version_gen.go
	@echo "Generated internal/version/version_gen.go from VERSION"

.PHONY: coverage
coverage: ## Run tests with coverage (HTML report in coverage.html)
	@echo "Running tests with coverage..."
	@docker run --rm -w /build -v $(shell pwd):/build \
		golang:1.27-alpine sh -c '\
			go test -v -coverprofile=/build/coverage.out ./... 2>&1 | tee /tmp/coverage.log; \
			if [ -f /build/coverage.out ]; then \
				go tool cover -html=/build/coverage.out -o /build/coverage.html; \
			fi; \
		' || true
	@echo ""; \
	if [ -f coverage.out ]; then \
		go tool cover -func=coverage.out | tail -1; \
		echo "\nHTML report: file://$(shell pwd)/coverage.html"; \
	else \
		echo "Error: coverage.out not generated on host"; \
	fi

.PHONY: test-short
test-short: ## Run tests with -short flag (skips integration tests)
	@$(MAKE) test TEST_FLAGS="-short"

.PHONY: build
build: ## Build application in Docker using go.mod/go.sum from host
	@echo "Building $(OUTPUT)..."
	@docker build \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE="$(DATE)" \
		--target builder \
		-t dkvmmanager:build .
	@docker run --rm -v $(shell pwd):/output --entrypoint cp dkvmmanager:build /build/$(OUTPUT) /output/
	@docker rmi dkvmmanager:build 2>/dev/null || true
	@echo "Built: $(OUTPUT)"

.PHONY: test
# Go test flags can be passed via TEST_FLAGS (e.g. make test TEST_FLAGS="-v -run TestName")
# Use COVER=1 to enable coverage (e.g. make test COVER=1)
test: generate-mod generate-version ## Run go vet and all tests (COVER=1 for coverage, TEST_FLAGS for extra args)
	@echo "=== Running go vet and tests ==="
	@docker run --rm -w /build -v $(shell pwd):/build -e GOCACHE=/tmp/go-cache \
		--user $$(id -u):$$(id -g) \
		$(GOLANG_IMAGE) \
		sh -c '\
			echo "Running go vet..."; \
			go vet ./... > /tmp/vet.log 2>&1; \
			VET_EXIT=$$?; \
			cat /tmp/vet.log; \
			if [ "$$VET_EXIT" -ne 0 ]; then \
				echo "go vet failed"; \
				exit $$VET_EXIT; \
			fi; \
			echo ""; \
			echo "Running tests..."; \
			FLAGS="$(TEST_FLAGS)"; \
			if [ "$(COVER)" = "1" ]; then FLAGS="$$FLAGS -cover"; fi; \
			go test $$FLAGS ./... > /tmp/test.log 2>&1; \
			EXIT=$$?; \
			cat /tmp/test.log; \
			PASS=$$(grep -c "^ok" /tmp/test.log || true); \
			FAIL=$$(grep -c "^FAIL" /tmp/test.log || true); \
			echo ""; \
			echo "=== Test Summary ==="; \
			echo "Passed:  $$PASS"; \
			echo "Failed:  $$FAIL"; \
			echo "==================="; \
			if [ "$$FAIL" -gt 0 ]; then \
				echo ""; \
				grep "^FAIL" /tmp/test.log; \
			fi; \
			exit $$EXIT; \
		'

.PHONY: run-dry
.PHONY: bump-version
bump-version: ## Bump version in VERSION and regenerate version_gen.go (usage: make bump-version NEW_VERSION=0.1.31)
	@if [ -z "$(NEW_VERSION)" ]; then echo "Usage: make bump-version NEW_VERSION=0.1.31"; exit 1; fi
	@printf '%s' "$(NEW_VERSION)" > VERSION
	@$(MAKE) generate-version
	@echo "Version bumped to $(NEW_VERSION) — VERSION and version_gen.go updated"
run-dry: build ## Build and run in dry-run mode (shows QEMU args without launching)
	@./$(OUTPUT) -dry-run

.PHONY: clean
clean: ## Remove build artifacts
	rm -f $(OUTPUT)

.PHONY: help
help: ## Show this help message
	@echo ""
	@echo "╔═══════════════════════════════════════════════════════════════╗"
	@echo "║              DKVM Manager - Build Targets                     ║"
	@echo "╚═══════════════════════════════════════════════════════════════╝"
	@echo ""
	@echo "Usage:"
	@echo "  make <target>    Run a build target"
	@echo "  make help       Show this help message"
	@echo ""
	@echo "Targets:"
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*## "}; {printf "  %-18s %s\n", $$1, $$2}'
	@echo ""
	@echo "Run 'make' without a target to build."
