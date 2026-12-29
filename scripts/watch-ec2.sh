#!/usr/bin/env bash
# Observe one instance through the EC2 API. This script never changes resources.
set -eu

if [[ $# != 2 || -z ${1:-} || ! ${2:-} =~ ^i-([0-9a-f]{8}|[0-9a-f]{17})$ ]]; then
    echo "Usage: bash scripts/watch-ec2.sh REGION INSTANCE_ID" >&2
    exit 2
fi

region=$1
instance_id=$2
previous=""
retries=0
echo "Watching $instance_id in $region every 5 seconds (UTC)."
echo "Ctrl+C stops only this watcher. Terminate the lab instance in EC2 when done."

while true; do
    if ! state=$(aws ec2 describe-instances --region "$region" --instance-ids "$instance_id" \
        --query 'Reservations[0].Instances[0].State.Name' --output text --no-cli-pager 2>&1); then
        # A newly launched instance may take a few seconds to appear in EC2.
        if [[ -z $previous && $state == *InvalidInstanceID.NotFound* && $retries -lt 3 ]]; then
            retries=$((retries + 1))
            sleep 5
            continue
        fi
        printf '%s\nCheck the region, ID and permissions in EC2.\n' "$state" >&2
        exit 1
    fi
    if [[ ! $state =~ ^(pending|running|stopping|stopped|shutting-down|terminated)$ ]]; then
        echo "Unexpected response. Verify the instance in the EC2 console." >&2
        exit 1
    fi
    if [[ $state != "$previous" ]]; then
        printf '%s  %s\n' "$(date -u +%T)" "$state"
        previous=$state
    fi
    if [[ $state == terminated ]]; then
        break
    fi
    sleep 5
done
