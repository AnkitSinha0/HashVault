.PHONY: run build test test-integration tidy docker-up docker-down docker-logs docker-reset \
	lint fmt-check vet staticcheck gosec vuln

# Pinned so CI and this machine run the same checks, and a new tool release
# can't turn main red without a code change. Bump them on purpose.
STATICCHECK := honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOSEC       := github.com/securego/gosec/v2/cmd/gosec@v2.31.0
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0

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

# Everything CI's lint job runs. The integration tag makes the tools read the
# Docker tests too.
lint: fmt-check vet staticcheck gosec

# gofmt -l only lists files and exits 0, so the list itself is the failure.
fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	go vet -tags integration ./...

staticcheck:
	go run $(STATICCHECK) -tags integration ./...

# A #nosec needs a comment saying why.
gosec:
	go run $(GOSEC) -quiet -exclude-dir=tmp -tags integration ./...

# Only vulnerabilities the code actually calls. Fixed by upgrading, never by waiting.
vuln:
	go run $(GOVULNCHECK) ./...

docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f

docker-reset:
	docker compose down -v

.DEFAULT_GOAL := run
