.PHONY: check-docs
check-docs:
	./scripts/check-docs.sh

.PHONY: install dev-backend dev-frontend test lint lint-spec build generate check-warp
install:
	cd backend && go mod download
	cd frontend && npm install

generate:
	cd backend && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.0 -config oapi-codegen.yaml ../api/openapi.yaml
	cd frontend && npm run generate-api

dev-backend:
	@set -eu; \
	export LOG_DIR="$${LOG_DIR:-../logs}"; \
	if [ -f .env ]; then \
		while IFS='=' read -r key value || [ -n "$$key" ]; do \
			case "$$key" in ''|'#'*) continue ;; esac; \
			case "$$key" in *[!A-Za-z0-9_]*) continue ;; esac; \
			if ! printenv "$$key" >/dev/null 2>&1; then export "$$key=$$value"; fi; \
		done < .env; \
	fi; \
	cd backend && go run ./cmd/rotator

dev-frontend:
	cd frontend && npm run dev

test:
	cd backend && go test ./...
	cd frontend && npm test

lint:
	cd backend && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run --config=../.golangci.yml
	cd frontend && npm run lint

lint-spec:
	go run github.com/getkin/kin-openapi/cmd/validate@v0.154.0 api/openapi.yaml

build:
	cd backend && go build -o bin/rotator ./cmd/rotator
	cd frontend && npm run build

ifeq ($(OS),Windows_NT)
check-warp:
	@if where warp-cli >/dev/null 2>&1; then echo "warp-cli: found"; else echo "warp-cli: not found (optional; needed only for host WARP CLI mode)"; fi
else
check-warp:
	@if command -v warp-cli >/dev/null 2>&1; then echo "warp-cli: found"; else echo "warp-cli: not found (optional; needed only for host WARP CLI mode)"; fi
endif
