WARP_WRAPPER_REPO = https://github.com/naobyprawira/warp-rotating-proxy.git
WARP_WRAPPER_TAG = v0.2.5
WARP_WRAPPER_SHA = fe4bc26e32d0aa297b270015d0ffffd94669cf07
WARP_WRAPPER_SRC = .cache/warp-rotating-proxy-$(WARP_WRAPPER_TAG)
WARP_WRAPPER_IMAGE = opencode-proxwitch/warp-rotating-proxy:$(WARP_WRAPPER_TAG)

.PHONY: check-docs
check-docs:
	./scripts/check-docs.sh

.PHONY: install dev-backend dev-frontend test lint lint-spec build generate check-warp warp-build warp-status warp-rotate recycle-check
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

warp-build:
	@if [ ! -d "$(WARP_WRAPPER_SRC)" ]; then \
		mkdir -p "$(dir $(WARP_WRAPPER_SRC))"; \
		git clone --depth 1 --branch "$(WARP_WRAPPER_TAG)" "$(WARP_WRAPPER_REPO)" "$(WARP_WRAPPER_SRC)"; \
	fi
	@actual=$$(git -C "$(WARP_WRAPPER_SRC)" rev-parse HEAD); \
	if [ "$$actual" != "$(WARP_WRAPPER_SHA)" ]; then \
		echo "warp-build: expected $(WARP_WRAPPER_SHA), got $$actual" >&2; \
		exit 1; \
	fi
	docker build -t "$(WARP_WRAPPER_IMAGE)" "$(WARP_WRAPPER_SRC)"

warp-status:
	@curl -fsS "http://127.0.0.1:$${WARP_PROXY_PORT:-40001}/_status"
	@echo

warp-rotate:
	@if [ -n "$${WARP_ROTATE_TOKEN:-}" ]; then \
		curl -fsS -X POST -H "Authorization: Bearer $${WARP_ROTATE_TOKEN}" "http://127.0.0.1:$${WARP_PROXY_PORT:-40001}/_rotate"; \
	else \
		curl -fsS -X POST "http://127.0.0.1:$${WARP_PROXY_PORT:-40001}/_rotate"; \
	fi
	@echo
recycle-check:
	@set -eu; \
	if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then \
		compose_env=""; \
		if [ -f .env ]; then compose_env="--env-file .env"; fi; \
		if [ -n "$$(docker compose $$compose_env -f docker/docker-compose.yml ps -a -q backend 2>/dev/null)" ]; then \
			if [ -n "$$(docker compose $$compose_env -f docker/docker-compose.yml ps --status running -q backend 2>/dev/null)" ]; then \
				if docker compose $$compose_env -f docker/docker-compose.yml exec -T backend sh -c 'test -f /app/data/.recycle_requested'; then \
					docker compose $$compose_env -f docker/docker-compose.yml exec -T backend sh -c 'rm -f /app/data/.recycle_requested'; \
					docker compose $$compose_env -f docker/docker-compose.yml restart backend; \
					echo "recycle-check: removed /app/data/.recycle_requested and restarted backend"; \
				else \
					echo "recycle-check: no recycle flag in running backend container"; \
				fi; \
			else \
				if docker compose $$compose_env -f docker/docker-compose.yml run --rm --no-deps --entrypoint sh backend -c 'test -f /app/data/.recycle_requested'; then \
					docker compose $$compose_env -f docker/docker-compose.yml run --rm --no-deps --entrypoint sh backend -c 'rm -f /app/data/.recycle_requested'; \
					docker compose $$compose_env -f docker/docker-compose.yml up -d backend; \
					echo "recycle-check: removed /app/data/.recycle_requested and started backend"; \
				else \
					echo "recycle-check: no recycle flag in exited backend container"; \
				fi; \
			fi; \
			exit 0; \
		fi; \
	fi; \
	if [ -f .env ]; then \
		while IFS='=' read -r key value || [ -n "$$key" ]; do \
			case "$$key" in ''|'#'*) continue ;; esac; \
			case "$$key" in *[!A-Za-z0-9_]*) continue ;; esac; \
			if ! printenv "$$key" >/dev/null 2>&1; then export "$$key=$$value"; fi; \
		done < .env; \
	fi; \
	cd backend; \
	db_path="$${ROTATOR_DB_PATH:-./data/rotator.db}"; \
	flag_path="$$(dirname "$$db_path")/.recycle_requested"; \
	if [ -f "$$flag_path" ]; then \
		rm -f "$$flag_path"; \
		echo "recycle-check: removed $$flag_path; restart the local backend if it exited"; \
	else \
		echo "recycle-check: no recycle flag at $$flag_path"; \
	fi
