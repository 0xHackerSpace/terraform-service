BINARY      := terraform-service
BUILD_DIR   := bin
MAIN        := ./cmd/api
DOCKER_IMAGE := terraform-service
DOCKER_TAG   := latest

# Embed the version and build metadata in the binary-free way: as ldflags on a
# future version package. Kept minimal for now.
GO_FILES := $(shell find . -name '*.go' -not -path './vendor/*')

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show the available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

.PHONY: run
run: ## Run the API locally
	go run $(MAIN)

.PHONY: build
build: ## Build the API binary into ./bin
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BUILD_DIR)/$(BINARY) $(MAIN)

.PHONY: test
test: ## Run the test suite with the race detector
	go test -race ./...

.PHONY: test-cover
test-cover: ## Run the tests and report coverage
	# -coverpkg=./... attributes coverage across packages: the transport
	# subpackages are exercised by tests that live in internal/transport/http.
	go test -race -coverpkg=./... -coverprofile=coverage.out -covermode=atomic ./...
	go tool cover -func=coverage.out | tail -1
	@echo "HTML report: go tool cover -html=coverage.out"

.PHONY: fmt
fmt: ## Format the code
	go fmt ./...

.PHONY: vet
vet: ## Run go vet
	go vet ./...

.PHONY: lint
lint: ## Run golangci-lint (falls back to fmt+vet when it is not installed)
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not found; running gofmt and go vet instead"; \
		test -z "$$(gofmt -l . )" || { gofmt -l .; exit 1; }; \
		go vet ./...; \
	fi

.PHONY: tidy
tidy: ## Tidy and verify the module dependencies
	go mod tidy
	go mod verify

.PHONY: check
check: fmt vet lint test ## Run every local check

.PHONY: clean
clean: ## Remove build and coverage artefacts
	rm -rf $(BUILD_DIR) coverage.out

.PHONY: docker-build
docker-build: ## Build the container image
	docker build -t $(DOCKER_IMAGE):$(DOCKER_TAG) .

.PHONY: docker-run
docker-run: ## Run the container image on port 8080
	docker run --rm -p 8080:8080 --env-file .env.example $(DOCKER_IMAGE):$(DOCKER_TAG)
