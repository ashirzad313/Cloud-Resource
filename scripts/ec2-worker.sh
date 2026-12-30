#!/usr/bin/env bash
# Run on the host. The Compose services never receive the AWS login cache.
set -euo pipefail
cd "$(dirname "$0")/.."
compose=(docker compose -f compose.yaml -f compose.ec2.yaml)
if [[ ${1:-} == up && $# == 1 ]]; then
    exec "${compose[@]}" up -d --build --wait
fi
if [[ $# == 0 || ${1:-} == -h || ${1:-} == --help ]]; then
    cat <<'HELP'
1. bash scripts/ec2-worker.sh up
2. Use POST /vms to create a stopped VM (eu-north-1, 2 CPU, 1024 MB).
3. Tag the existing Stockholm t3.micro with CloudResourceVM=<VM UUID>.
4. bash scripts/ec2-worker.sh -vm <VM UUID> -instance <EC2 ID>
   The default is observation only. Add -control to allow API start/stop requests.
   Ctrl+C stops the worker. Use -unlink with both IDs to detach locally.
   Neither stopping the worker nor unlinking changes AWS resources.
HELP
    exit 0
fi
if [[ ${AWS_REGION:-} != eu-north-1 ]]; then
    echo 'This worker requires the Stockholm region.' >&2
    exit 2
fi
address=$("${compose[@]}" port db 5432 </dev/null)
if [[ "$address" != 127.0.0.1:15432 ]]; then
    echo 'Start the local stack with bash scripts/ec2-worker.sh up first.' >&2
    exit 1
fi
password=$("${compose[@]}" exec -T db printenv POSTGRES_PASSWORD </dev/null)
if [[ ! $password =~ ^[a-zA-Z0-9]+$ ]]; then
    echo 'Expected the alphanumeric Compose database password.' >&2
    exit 1
fi
export DATABASE_URL="postgres://cloud_resource:${password}@${address}/cloud_resource?sslmode=disable"
if [[ $1 == lab ]]; then
    shift
    exec go run ./cmd/ec2-lab "$@"
fi
exec go run ./cmd/ec2-worker "$@"
