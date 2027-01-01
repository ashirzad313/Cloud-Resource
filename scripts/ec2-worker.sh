#!/usr/bin/env bash
# AWS credentials remain on the host. A one-use permit and an independently
# running live worker are both required. Neither is started by Compose.
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-}" in
    up) exec bash scripts/stack.sh --host-worker ;;
    check) exec go run ./cmd/worker -check ;;
    serve) role=worker ;;
    authorize) [[ $# == 2 && $2 =~ ^[0-9a-f-]{36}$ ]] || exit 2; role=operator ;;
    -vm|-instance|-control|-unlink) role=worker ;;
    *) echo 'Usage: bash scripts/ec2-worker.sh up | check | serve | authorize OWNER_UUID | -vm UUID -instance ID [-control|-unlink]'; exit 2 ;;
esac
compose=(docker compose -f compose.yaml -f compose.ec2.yaml)
address=$("${compose[@]}" port db 5432 </dev/null)
[[ $address == 127.0.0.1:15432 ]] || { echo 'Start the host-worker stack first.' >&2; exit 1; }
case "$role" in
    worker) password=$(sed -n 's/^WORKER_PASSWORD=//p' .env) ;;
    operator) password=$(sed -n 's/^OPERATOR_PASSWORD=//p' .env) ;;
esac
[[ $password =~ ^[a-f0-9]{64}$ ]] || { echo 'Missing local role secret.' >&2; exit 1; }
export DATABASE_URL="postgres://cr_${role}:${password}@${address}/cloud_resource?sslmode=disable"
case "$1" in
    serve) exec go run ./cmd/worker -aws ;;
    authorize) exec go run ./cmd/worker -authorize "$2" ;;
    *) exec go run ./cmd/ec2-worker "$@" ;;
esac
