.PHONY: run build test test-integration tidy docker-up docker-down docker-logs lint

run:
	air

build:
	go build -o bin/hashvault ./cmd/api

# Unit tests only, no Docker.
test:
	go test ./... -count=1

# Real Postgres and Redis through testcontainers, so Docker must be running.
# -race needs cgo and a C compiler (on Windows, run without it).
test-integration:
	go test -race -tags integration ./... -count=1

tidy:
	go mod tidy

lint:
	golangci-lint run ./...

docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f

docker-reset:
	docker compose down -v

.DEFAULT_GOAL := run
