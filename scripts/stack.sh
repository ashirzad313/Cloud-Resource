#!/usr/bin/env bash
# Keep existing credentials and volumes. Add only missing role secrets.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
if [[ ! -e .env ]]; then
    printf 'POSTGRES_PASSWORD=%s\nJWT_SECRET=%s\n' "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" > .env
fi
for name in API_PASSWORD WORKER_PASSWORD OPERATOR_PASSWORD; do
    if ! grep -q "^$name=" .env; then
        printf '\n%s=%s\n' "$name" "$(openssl rand -hex 32)" >> .env
    fi
done
compose=(docker compose -f compose.yaml)
case "${1:-}" in
    '') ;;
    --host-worker) compose+=(-f compose.ec2.yaml) ;;
    *) echo 'Usage: bash scripts/stack.sh [--host-worker]' >&2; exit 2 ;;
esac
# Stop legacy writers before a forward schema upgrade. No volumes are removed.
"${compose[@]}" stop api worker
"${compose[@]}" up -d --build --wait
