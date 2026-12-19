# Reel Makefile
#
# `make check` must pass before any commit that touches backend/ or frontend/ (see AGENTS.md).

.PHONY: check check-frontend check-backend backend-build backend-dev dev image

check: check-frontend check-backend

check-frontend:
	cd frontend && npx tsc -b --noEmit
	cd frontend && npm run lint
	cd frontend && npm run knip
	cd frontend && npx vitest run --passWithNoTests
	cd frontend && npx vite build

check-backend:
	@out=$$(cd backend && gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	cd backend && go vet ./...
	cd backend && go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 -checks U1000 ./...
	cd backend && go test ./...

backend-build:
	cd backend && CGO_ENABLED=0 go build -ldflags "-s -w -X main.Version=$(shell cat VERSION 2>/dev/null || echo dev)" -o reel ./cmd/reel

# The Go server on :3014 in development mode (data in backend/data; a development account admin@reel.local / changeme).
backend-dev:
	cd backend && REEL_DEV=true DATA_DIR=./data go run ./cmd/reel serve

# Vite on :3004 with a proxy to the Go server; run backend-dev beside it.
dev:
	cd frontend && npm run dev

image:
	docker build -t reel --build-arg VERSION=$(shell cat VERSION) .
