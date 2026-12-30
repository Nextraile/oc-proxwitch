.PHONY: check-docs
check-docs:
	./scripts/check-docs.sh

.PHONY: install dev-backend dev-frontend test lint-spec build
install:
	cd backend && go mod download
	cd frontend && npm install

dev-backend:
	cd backend && go run ./cmd/rotator

dev-frontend:
	cd frontend && npm run dev

test:
	cd backend && go test ./...

lint-spec:
	go run github.com/getkin/kin-openapi/cmd/validate@v0.154.0 api/openapi.yaml

build:
	cd backend && go build -o bin/rotator ./cmd/rotator
	cd frontend && npm run build
