.DEFAULT_GOAL := help
-include .make.local

HOOKLENS_ADDR ?= $(or $(HOOKGLOW_ADDR),127.0.0.1:8080)
export BUILD_MAC BUILD_HOSTNAME

.PHONY: help run build fmt fmt-check vet test check ci package verify clean
.PHONY: docker-check docker-build docker-run docker-stop docker-logs

help: ## List available commands
	@awk 'BEGIN {FS=":.*## "} /^[a-z-]+:.*## / {printf "  make %-16s %s\n", $$1, $$2}' Makefile

run: ## Run from source on localhost (override HOOKLENS_ADDR to change)
	HOOKLENS_ADDR="$(HOOKLENS_ADDR)" go run ./server

build: ## Build ./hooklens with the embedded dashboard
	go build -trimpath -o hooklens ./server

fmt: ## Format all Go files
	gofmt -w server ui

fmt-check: ## Check formatting without editing
	@files=$$(gofmt -l server ui) || exit 1; test -z "$$files" || { echo "$$files"; exit 1; }

vet: ## Run Go static checks
	go vet ./...

test: ## Run tests with race detection
	go test -race ./...

check: fmt-check vet test ## Check formatting, vet and test

ci: check build ## Run the full CI workflow

package: ## Test and package Linux and macOS binaries for amd64 and arm64
	./scripts/package.sh

verify: ## Verify release checksums
	cd dist && shasum -a 256 -c SHA256SUMS

clean: ## Remove local build and release outputs
	@test ! -d dist/.lock || { echo "Packaging in progress"; exit 1; }
	rm -f hooklens dist/hooklens-linux-amd64 dist/hooklens-linux-arm64 dist/hooklens-darwin-amd64 dist/hooklens-darwin-arm64 dist/LICENSE dist/SHA256SUMS

docker-check: ## Verify the remote Docker host and builder
docker-build: ## Build hooklens:latest on the verified build Mac
docker-run: ## Start the image on the build Mac's loopback port 8080
docker-stop: ## Stop the remote Hooklens container
docker-logs: ## Show logs from the remote Hooklens container
docker-check docker-build docker-run docker-stop docker-logs:
	@./scripts/docker.sh $@
