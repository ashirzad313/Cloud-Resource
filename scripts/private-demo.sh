#!/usr/bin/env bash
# Private Terraform deployment, independent of the EC2 lab and Compose project.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
root=$PWD/infra/private
local_dir=$root/.local
case "${1:-}" in
    plan|up|drill|destroy) ;;
    *) echo 'Usage: bash scripts/private-demo.sh plan | up | drill | destroy'; exit 2 ;;
esac
mkdir -p "$local_dir"
chmod 700 "$local_dir"

# Use the same local engine as the Docker CLI, including Docker Desktop on Mac.
endpoint=${DOCKER_HOST:-}
if [[ -z "$endpoint" || -n "${DOCKER_CONTEXT:-}" ]]; then
    endpoint=$(docker context inspect --format '{{.Endpoints.docker.Host}}')
fi
[[ "$endpoint" == unix:///* ]] || { echo 'Select a local Docker context.' >&2; exit 1; }
unset DOCKER_CONTEXT TF_DATA_DIR TF_WORKSPACE
export DOCKER_HOST="$endpoint" TF_VAR_docker_host="$endpoint" TF_INPUT=0
docker info >/dev/null
if [[ $1 == destroy && ! -f $root/terraform.tfstate ]]; then
    echo 'No private deployment state here.'
    exit 0
fi

# Use an existing Terraform installation or cache a verified CLI only here.
tf=$(command -v terraform || true)
if [[ -z "$tf" ]]; then
    tf=$local_dir/terraform
    if [[ ! -x "$tf" ]]; then
        case "$(uname -s)-$(uname -m)" in
            Darwin-arm64)  platform=darwin_arm64; sha=5d91a8d6877e792de00be8db2324a2561edeb312ec2ff141b877131b82622c76 ;;
            Darwin-x86_64) platform=darwin_amd64; sha=ae13b4d204b00a0742f13a3de78a78994918f31333b1537db682cd0a7085dac0 ;;
            Linux-x86_64)  platform=linux_amd64; sha=364c6ee08b0cb8fcbb28a115aacb2aa48e88abc56c149170bd65c2f75d98ea8d ;;
            Linux-aarch64) platform=linux_arm64; sha=190037f64695556ac75965c00da5d85b3663f38553d909e9a51c4490cba4b6c1 ;;
            *) echo 'Install Terraform 1.8 or later.' >&2; exit 1 ;;
        esac
        echo 'Downloading Terraform 1.14.6 for this checkout only.'
        archive=$(mktemp "$local_dir/terraform-download.XXXXXXXX")
        trap 'rm -f "$archive" "$archive.bin"' EXIT
        curl -fsSL --retry 2 -o "$archive" "https://releases.hashicorp.com/terraform/1.14.6/terraform_1.14.6_${platform}.zip"
        [[ $(shasum -a 256 "$archive" | cut -d' ' -f1) == "$sha" ]] || { echo 'Terraform checksum mismatch.' >&2; exit 1; }
        unzip -p "$archive" terraform >"$archive.bin"
        chmod 700 "$archive.bin"
        mv "$archive.bin" "$tf"
    fi
fi
tf_demo() { "$tf" -chdir="$root" "$@"; }

if [[ $1 == drill ]]; then
    DEMO_API_ID=$(tf_demo output -raw api_id)
    DEMO_DB_ID=$(tf_demo output -raw db_id)
    DEMO_WORKER_ID=$(tf_demo output -raw worker_id)
    export DEMO_API_ID DEMO_DB_ID DEMO_WORKER_ID
    exec go test -tags=recovery -count=1 -v -run '^TestPrivateRestart$' ./integration
fi

tf_demo init -lockfile=readonly
tf_demo validate
if [[ $1 == destroy ]]; then
    export TF_VAR_api_image=$(cat "$local_dir/image-id")
    echo 'Removing the private demo containers, networks and their PostgreSQL volume.'
    tf_demo destroy -auto-approve
    rm -f "$local_dir"/{api,worker,operator}-password "$local_dir"/{api,worker}-url "$local_dir/db-url" "$local_dir/db-password" "$local_dir/jwt" "$local_dir/image-id"
    exit 0
fi

# The host directory is owner-only. Each container mounts only individual
# read-only files, readable by its own non-root UID.
if [[ ! -f $local_dir/db-password && ! -f $local_dir/jwt && ! -f $local_dir/db-url ]]; then
    if docker volume inspect cloud-resource-private-data >/dev/null 2>&1; then
        echo 'Missing local credentials for an existing demo volume. Restore them before continuing.' >&2
        exit 1
    fi
    openssl rand -hex 32 >"$local_dir/db-password"
    openssl rand -hex 32 >"$local_dir/jwt"
    printf 'postgres://cloud_resource:%s@db:5432/cloud_resource?sslmode=disable\n' "$(cat "$local_dir/db-password")" >"$local_dir/db-url"
fi
for role in api worker operator; do
    if [[ ! -s $local_dir/$role-password ]]; then
        openssl rand -hex 32 >"$local_dir/$role-password"
    fi
    if [[ $role != operator && ! -s $local_dir/$role-url ]]; then
        printf 'postgres://cr_%s:%s@db:5432/cloud_resource?sslmode=disable\n' "$role" "$(cat "$local_dir/$role-password")" >"$local_dir/$role-url"
    fi
done
for name in db-url db-password jwt api-password worker-password operator-password api-url worker-url; do
    [[ -s "$local_dir/$name" ]] || { echo 'Incomplete local secret files.' >&2; exit 1; }
    chmod 444 "$local_dir/$name"
done
docker build --iidfile "$local_dir/image-id" --tag cloud-resource-private:local .
export TF_VAR_api_image=$(cat "$local_dir/image-id")
if [[ $1 == plan ]]; then
    tf_demo plan
else
    tf_demo apply -auto-approve
    # Docker can reset connections while the Go process is migrating the DB.
    # Require the API's actual readiness response before running the drill.
    for ((attempt=0; attempt<40; attempt++)); do
        if ready=$(curl -fs --noproxy '*' --max-time 2 http://127.0.0.1:18085/ready) &&
            [[ $ready == '{"status":"ready"}' ]]; then
            echo "Private API ready on http://127.0.0.1:18085"
            exit 0
        fi
        sleep 1
    done
    echo 'Private API did not become ready. Last startup messages:' >&2
    docker logs --tail 8 "$(tf_demo output -raw api_id)" >&2
    exit 1
fi
