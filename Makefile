.PHONY: install dev dev-backend dev-frontend generate fmt check test build docker-build

install:
	cd backend && go mod download
	cd frontend && npm install

dev:
	@echo "Run 'make dev-backend' and 'make dev-frontend' in separate terminals."

dev-backend:
	cd backend && VOIDRSS_AUTH_MODE=disabled VOIDRSS_DATA_DIR=../dev-data go run ./cmd/voidrss serve

dev-frontend:
	cd frontend && npm run dev

generate:
	cd backend && go generate ./...

fmt:
	cd backend && gofmt -w $$(find . -name '*.go' -not -path './internal/server/static/*')
	cd frontend && npm run format

check:
	cd backend && gofmt -l $$(find . -name '*.go' -not -path './internal/server/static/*') | tee /tmp/voidrss-gofmt.txt && test ! -s /tmp/voidrss-gofmt.txt
	cd backend && go vet ./...
	cd backend && go test ./...
	cd frontend && npm run check
	cd frontend && npm run test
	cd frontend && npm run build

test:
	cd backend && go test ./...
	cd frontend && npm run test

build:
	cd frontend && VOIDRSS_EMBED_DIR=../backend/internal/server/static npm run build
	cd backend && CGO_ENABLED=0 go build -trimpath -o bin/voidrss ./cmd/voidrss

docker-build:
	docker compose build
