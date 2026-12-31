#!/bin/sh
set -eu

WARP_CHECK_RETRIES="${WARP_CHECK_RETRIES:-15}"

mkdir -p /app/logs/backend /app/data
chown -R rotator:rotator /app/logs/backend /app/data

parse_warp_proxy() {
	addr="${WARP_PROXY_ADDR:-}"
	case "$addr" in
	http://*|socks5://*) ;;
	*) return 1 ;;
	esac
	rest="${addr#*://}"
	case "$rest" in
	*@*) rest="${rest##*@}" ;;
	esac
	rest="${rest%%/*}"
	case "$rest" in
	*:*) ;;
	*) return 1 ;;
	esac
	warp_host="${rest%:*}"
	warp_port="${rest##*:}"
	[ -n "$warp_host" ] && [ -n "$warp_port" ] || return 1
	case "$warp_port" in
	*[!0-9]*) return 1 ;;
	esac
	return 0
}

tcp_reachable() {
	host="$1"
	port="$2"
	command -v nc >/dev/null 2>&1 || return 1
	if nc -z -w 1 "$host" "$port" </dev/null >/dev/null 2>&1; then
		return 0
	fi
	nc -w 1 "$host" "$port" </dev/null >/dev/null 2>&1
}

manual_proxies_available() {
	[ -n "${MANUAL_PROXY_FILE:-}" ] || return 1
	[ -f "$MANUAL_PROXY_FILE" ] || return 1
	grep -Eq '^[[:space:]]*[^#[:space:]]' "$MANUAL_PROXY_FILE" 2>/dev/null
}

warp_reachable=0
if [ -n "${WARP_PROXY_ADDR:-}" ]; then
	if parse_warp_proxy; then
		attempt=0
		while [ "$attempt" -lt "$WARP_CHECK_RETRIES" ]; do
			if tcp_reachable "$warp_host" "$warp_port"; then
				warp_reachable=1
				break
			fi
			attempt=$((attempt + 1))
			if [ "$attempt" -lt "$WARP_CHECK_RETRIES" ]; then
				sleep 1
			fi
		done
	else
		echo "entrypoint: WARP_PROXY_ADDR is not a valid http:// or socks5:// host:port URL: ${WARP_PROXY_ADDR:-}" >&2
	fi
fi

if [ "$warp_reachable" -eq 1 ]; then
	export EGRESS_SOURCE=warp
elif manual_proxies_available; then
	export EGRESS_SOURCE=manual
	echo "entrypoint: WARNING WARP proxy ${WARP_PROXY_ADDR:-<unset>} is not reachable; using manual proxies from ${MANUAL_PROXY_FILE}" >&2
else
	echo "entrypoint: ERROR no egress source available: WARP_PROXY_ADDR ${WARP_PROXY_ADDR:-<unset>} is not reachable and MANUAL_PROXY_FILE ${MANUAL_PROXY_FILE:-<unset>} is missing or has no proxies. Start the WARP sidecar with 'docker compose --profile warp up' or add proxies to the mounted data file." >&2
	exit 1
fi

exec su-exec rotator /app/rotator
