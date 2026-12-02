.PHONY: dev generate build test

include $(wildcard .env)
export

generate:
	go tool templ generate

dev: generate
	go run ./cmd/web

build: generate
	CGO_ENABLED=0 go build -o bin/web ./cmd/web

test: generate
	go test ./...
