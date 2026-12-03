export VERSION=$(shell cat .version)
LDFLAGS=-X main.Version=$(VERSION)

.PHONY: help web build run release package whisper whisper-stop whisper-cpu clean check

.DEFAULT_GOAL := help

help: ## Show this help message
	@echo "Bot Makefile"
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n\nTargets:\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

web: web/node_modules ## Build the web UI (requires Node.js)
	@cd web && npm run build
	@touch web/dist/.gitkeep

web/node_modules: web/package.json web/package-lock.json
	@cd web && npm ci
	@touch web/node_modules

build: web ## Build the main binary
	@go build -ldflags "$(LDFLAGS)" -o bin/tekstobot ./cmd/tekstobot

run: web ## Run the backend locally
	@go run -ldflags "$(LDFLAGS)" ./cmd/tekstobot

release: web ## Build the optimized production binary
	@CGO_ENABLED=0 go build -ldflags "-s -w $(LDFLAGS)" -trimpath -o bin/tekstobot ./cmd/tekstobot

package: release ## Create RPM package using nfpm
	@nfpm pkg --packager rpm --target .

check: ## Vet and test the Go code
	@go vet ./... && go test ./...

WHISPER_RUN=mkdir -p ~/.cache/huggingface && podman run -d --name faster-whisper-server \
	--security-opt=label=disable \
	-p 8000:8000 \
	-e MODEL_NAME=medium \
	-v ~/.cache/huggingface:/root/.cache/huggingface

whisper: ## Boot Whisper container (GPU via podman)
	@$(WHISPER_RUN) --device nvidia.com/gpu=all fedirz/faster-whisper-server:latest-cuda

whisper-cpu: ## Boot Whisper container in CPU mode
	@$(WHISPER_RUN) fedirz/faster-whisper-server:latest-cpu

whisper-stop: ## Destroy Whisper container
	@podman stop faster-whisper-server && podman rm faster-whisper-server

clean: ## Remove bin directory and media data
	@rm -rf bin/tekstobot data/media
