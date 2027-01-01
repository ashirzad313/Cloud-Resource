#!/usr/bin/env bash
# Launch only the dedicated, automatically terminated exercise. The worker
# reuses the Mac's profile; no AWS keys or API passwords are passed as flags.
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-}" in
    check) exec go run ./cmd/ec2-lab "$@" ;;
    up) exec bash scripts/ec2-worker.sh up ;;
    run|cleanup|status|recover) ;;
    *) echo 'Usage: bash scripts/ec2-lab.sh check | up | run | status | recover | cleanup VM_UUID'; exit 2 ;;
esac
if [[ $1 == recover ]]; then
    echo 'Recover the interrupted lab for this login and AWS account. This permanently terminates its disposable VM and deletes its root disk.'
    read -r -p 'Type RECOVER to authorize cleanup: ' confirm
    [[ $confirm == RECOVER ]] || exit 1
elif [[ $1 == run ]]; then
    echo 'This uses AWS credits to create one disposable Stockholm VM, stop, start and permanently terminate it and delete its disk.'
    read -r -p 'Type RUN to authorize that lifecycle: ' confirm
    [[ $confirm == RUN ]] || exit 1
fi
read -r -p 'Local API email: ' email
read -r -s -p 'Local API password: ' password
echo
printf '%s\n%s\n' "$email" "$password" | bash scripts/ec2-worker.sh lab "$@"
