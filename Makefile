.PHONY: dev generate build test migrate

include $(wildcard .env)
export

generate:
	go tool templ generate
	go tool sqlc generate

migrate:
	go tool goose -dir migrations postgres "$(DATABASE_URL)" up

dev: generate
	go run ./cmd/web

build: generate
	CGO_ENABLED=0 go build -o bin/web ./cmd/web

test: generate
	go test ./...
