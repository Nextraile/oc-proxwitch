#!/bin/sh
set -eu

mkdir -p /app/logs/backend /app/data
chown -R rotator:rotator /app/logs/backend /app/data
exec su-exec rotator /app/rotator
