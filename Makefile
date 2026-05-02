.PHONY: build run test lint

build:
	go build ./...

run:
	go run ./cmd/main.go

test:
	go test ./...

lint:
	golangci-lint run ./...
