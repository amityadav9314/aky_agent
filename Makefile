.PHONY: build run cli test lint proto clean proto-clean tidy check install-lint sort_imports

# Variables
LINT_BIN := golangci-lint

proto:
	@echo "Generating gRPC code..."
	mkdir -p gen/agent
	protoc --proto_path=proto \
	       --go_out=gen/agent --go_opt=paths=source_relative \
	       --go-grpc_out=gen/agent --go-grpc_opt=paths=source_relative \
	       agent.proto

build: proto
	@echo "Tidying dependencies..."
	go mod tidy
	@echo "Building binaries..."
	go build ./...

run:
	go run ./cmd/server

cli:
	go run ./cmd/cli

test:
	go test ./...

lint: ## Run golangci-lint on the entire project
	@echo "🔍 Running $(LINT_BIN)..."
	@if ! command -v $(LINT_BIN) >/dev/null 2>&1; then \
		echo "❌ $(LINT_BIN) not found. Please run 'make install-lint' first."; \
		exit 1; \
	fi
	@$(LINT_BIN) run ./...

install-lint: ## Install $(LINT_BIN) using go install
	@echo "🚀 Installing $(LINT_BIN)..."
	@go install github.com/golangci-lint/golangci-lint/cmd/$(LINT_BIN)@latest
	@echo "✅ $(LINT_BIN) installed successfully."

tidy:
	@echo "Tidying dependencies..."
	go mod tidy

clean:
	@echo "Cleaning up project artifacts..."
	rm -rf gen/
	@echo "Cleanup complete."

proto-clean:
	@echo "Cleaning generated proto files..."
	rm -rf gen/agent
	@echo "Proto cleanup complete."

check: lint test tidy
	@echo "All checks passed! ✅"

sort_imports:
	@echo "Sorting imports..."
	go run golang.org/x/tools/cmd/goimports@latest -w .
