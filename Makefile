.PHONY: build run cli test lint

build:
	go build ./...

run:
	go run ./cmd/server

cli:
	go run ./cmd/cli

test:
	go test ./...

lint:
	golangci-lint run ./...
