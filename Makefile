.PHONY: build run cli test lint proto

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

lint:
	golangci-lint run ./...

