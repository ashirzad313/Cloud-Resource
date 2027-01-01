#!/usr/bin/env bash
# HTTP-only smoke client. No database or AWS credentials are needed.
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-}" in
    simulate|status) ;;
    run) echo 'Exercise one separately authorized AWS VM, then terminate it and verify disk removal.' ;;
    recover|cleanup) echo 'Request permanent termination of a disposable VM and disk.' ;;
    *) echo 'Usage: bash scripts/ec2-lab.sh simulate | run | status | recover | cleanup VM_UUID'; exit 2 ;;
esac
if [[ $1 != simulate && $1 != status ]]; then
    read -r -p 'Type RUN to confirm: ' confirm
    [[ $confirm == RUN ]] || exit 1
fi
read -r -p 'Local API email: ' email
read -r -s -p 'Local API password: ' password
echo
printf '%s\n%s\n' "$email" "$password" | go run ./cmd/ec2-lab "$@"
