#!/bin/sh
set -eu

WARP_CHECK_RETRIES="${WARP_CHECK_RETRIES:-30}"

mkdir -p /app/logs/backend /app/data
chown -R rotator:rotator /app/logs/backend /app/data

health_url=""
if [ -n "${WARP_ROTATE_URL:-}" ]; then
	case "$WARP_ROTATE_URL" in
	*/_rotate)
		health_url="${WARP_ROTATE_URL%/_rotate}/health"
		;;
	esac
fi
if [ -z "$health_url" ] && [ -n "${WARP_PROXY_ADDR:-}" ]; then
	case "$WARP_PROXY_ADDR" in
	http://*)
		health_url="${WARP_PROXY_ADDR%/}/health"
		;;
	esac
fi

manual_proxies_available() {
	[ -n "${MANUAL_PROXY_FILE:-}" ] || return 1
	[ -f "$MANUAL_PROXY_FILE" ] || return 1
	grep -Eq '^[[:space:]]*[^#[:space:]]' "$MANUAL_PROXY_FILE" 2>/dev/null
}

warp_healthy=0
if [ -n "$health_url" ]; then
	attempt=0
	while [ "$attempt" -lt "$WARP_CHECK_RETRIES" ]; do
		if body=$(wget -q -T 2 -O - "$health_url" </dev/null 2>/dev/null) &&
			printf '%s' "$body" | grep -Eq '"status"[[:space:]]*:[[:space:]]*"ok"' &&
			printf '%s' "$body" | grep -Eq '"warp_connected"[[:space:]]*:[[:space:]]*true'; then
			warp_healthy=1
			break
		fi
		attempt=$((attempt + 1))
		if [ "$attempt" -lt "$WARP_CHECK_RETRIES" ]; then
			sleep 1
		fi
	done
fi

if [ "$warp_healthy" -eq 1 ]; then
	export EGRESS_SOURCE=warp
elif manual_proxies_available; then
	export EGRESS_SOURCE=manual
	echo "entrypoint: WARNING WARP health check failed for ${health_url:-<no health URL>} (WARP_PROXY_ADDR=${WARP_PROXY_ADDR:-<unset>}); using manual proxies from ${MANUAL_PROXY_FILE}" >&2
else
	echo "entrypoint: ERROR no egress source available: WARP health check failed for ${health_url:-<no health URL>} (WARP_PROXY_ADDR=${WARP_PROXY_ADDR:-<unset>}, WARP_ROTATE_URL=${WARP_ROTATE_URL:-<unset>}) and MANUAL_PROXY_FILE=${MANUAL_PROXY_FILE:-<unset>} is missing or has no proxies. Run 'make warp-build' and start the wrapper with 'docker compose --profile warp up' or add proxies to the mounted data file." >&2
	exit 1
fi

exec su-exec rotator /app/rotator
