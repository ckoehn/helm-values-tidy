BINARY  := helm-values-tidy
BIN_DIR := bin
GO      ?= go

# Built with the current Go toolchain, so it can read packages from new Go
# releases (a globally installed binary built with an older Go can't).
GOLANGCI_LINT_VERSION ?= v2.15.0
GOLANGCI_LINT ?= $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# GoReleaser for `make snapshot` / `make release-check`. Keep in sync with
# the version in .github/workflows/release.yml.
GORELEASER_VERSION ?= v2.20.3
GORELEASER ?= $(GO) run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION)

# Extra flags for `make demo` (see testdata/values.yaml).
DEMO_FLAGS ?= --free-form nodeSelector --free-form '*.labels'

# Remote chart used by `make demo-remote`. The version is pinned so the
# expected results in testdata/cert-manager-values.yaml stay valid.
REMOTE_CHART   ?= oci://quay.io/jetstack/charts/cert-manager
REMOTE_VERSION ?= v1.21.3
REMOTE_VALUES  ?= testdata/cert-manager-values.yaml
REMOTE_FLAGS   ?=

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: build
build: ## Build the binary into ./bin
	$(GO) build -o $(BIN_DIR)/$(BINARY) .

.PHONY: install
install: ## Install the binary into $GOBIN
	$(GO) install .

.PHONY: test
test: ## Run unit tests
	$(GO) test -race ./...

.PHONY: cover
cover: ## Run tests with coverage and print a summary
	@mkdir -p $(BIN_DIR)
	$(GO) test -race -coverprofile=$(BIN_DIR)/cover.out ./...
	$(GO) tool cover -func=$(BIN_DIR)/cover.out | tail -1

.PHONY: fmt
fmt: ## Format all Go code
	gofmt -w .

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

.PHONY: lint
lint: ## Run golangci-lint
	$(GOLANGCI_LINT) run ./...

.PHONY: tidy
tidy: ## Tidy go.mod/go.sum
	$(GO) mod tidy

.PHONY: check
check: vet lint test ## Run vet, lint and tests (use before committing)
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed on:"; gofmt -l .; exit 1)

.PHONY: demo
demo: ## Run against the local test chart
	$(GO) run . -f testdata/values.yaml $(DEMO_FLAGS) testdata/parent

.PHONY: demo-write
demo-write: ## Run --write on a copy of the test values and show the diff
	@mkdir -p $(BIN_DIR)
	cp testdata/values.yaml $(BIN_DIR)/values.yaml
	$(GO) run . -w -f $(BIN_DIR)/values.yaml $(DEMO_FLAGS) testdata/parent >/dev/null
	diff -u testdata/values.yaml $(BIN_DIR)/values.yaml || true

.PHONY: demo-remote
demo-remote: ## Run against a remote OCI chart with the test values (needs network)
	$(GO) run . -f $(REMOTE_VALUES) --version $(REMOTE_VERSION) $(REMOTE_FLAGS) $(REMOTE_CHART)

.PHONY: snapshot
snapshot: ## Build release archives locally into ./dist (GoReleaser dry run)
	$(GORELEASER) release --snapshot --clean

.PHONY: release-check
release-check: ## Validate .goreleaser.yaml
	$(GORELEASER) check

.PHONY: release-notes
release-notes: ## Print the release notes for VERSION from CHANGELOG.md
	@test -n "$(VERSION)" || (echo "usage: make release-notes VERSION=X.Y.Z"; exit 1)
	@scripts/release-notes.sh $(VERSION)

.PHONY: clean
clean: ## Remove build artifacts
	rm -rf $(BIN_DIR) dist
