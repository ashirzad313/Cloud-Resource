terraform {
  required_version = ">= 1.8.0, < 2.0.0"

  required_providers {
    docker = {
      source  = "kreuzwerker/docker"
      version = "4.7.0"
    }
  }
}

variable "docker_host" {
  type = string
  validation {
    condition     = startswith(var.docker_host, "unix:///")
    error_message = "Use a local Docker Engine socket."
  }
}

variable "api_image" {
  type = string
  validation {
    condition     = can(regex("^sha256:[0-9a-f]{64}$", var.api_image))
    error_message = "Build the API locally and supply its immutable image ID."
  }
}

provider "docker" {
  host = var.docker_host
}

locals {
  files = abspath("${path.module}/.local")
  label = "cloud-resource-private"
}

resource "docker_network" "backend" {
  name     = "${local.label}-backend"
  internal = true
}

resource "docker_network" "frontend" {
  name = "${local.label}-frontend"
}

resource "docker_volume" "data" {
  name = "${local.label}-data"
}

resource "docker_image" "postgres" {
  name         = "postgres:17-alpine"
  keep_locally = true
}

resource "docker_container" "db" {
  name         = "${local.label}-db"
  image        = docker_image.postgres.image_id
  restart      = "unless-stopped"
  wait         = true
  wait_timeout = 90

  env = [
    "POSTGRES_USER=cloud_resource",
    "POSTGRES_DB=cloud_resource",
    "POSTGRES_PASSWORD_FILE=/run/db-password",
  ]

  networks_advanced {
    name    = docker_network.backend.name
    aliases = ["db"]
  }

  volumes {
    volume_name    = docker_volume.data.name
    container_path = "/var/lib/postgresql/data"
  }

  volumes {
    host_path      = "${local.files}/db-password"
    container_path = "/run/db-password"
    read_only      = true
  }

  healthcheck {
    test     = ["CMD", "pg_isready", "-h", "127.0.0.1", "-U", "cloud_resource", "-d", "cloud_resource"]
    interval = "2s"
    timeout  = "3s"
    retries  = 30
  }
}

# Run the schema owner to completion before either runtime. Only file paths,
# network and image IDs enter Terraform state. A nonzero exit blocks deployment.
resource "terraform_data" "migrate" {
  triggers_replace = [docker_container.db.id, var.api_image]

  provisioner "local-exec" {
    environment = {
      NETWORK     = docker_network.backend.name
      FILES       = local.files
      IMAGE       = var.api_image
      DOCKER_HOST = var.docker_host
    }
    command = <<-EOT
      docker run --rm --network "$NETWORK" --read-only --cap-drop ALL --security-opt no-new-privileges:true \
        -v "$FILES/db-url:/run/db-url:ro" -e DATABASE_URL_FILE=/run/db-url \
        -v "$FILES/api-password:/run/api-password:ro" -e API_PASSWORD_FILE=/run/api-password \
        -v "$FILES/worker-password:/run/worker-password:ro" -e WORKER_PASSWORD_FILE=/run/worker-password \
        -v "$FILES/operator-password:/run/operator-password:ro" -e OPERATOR_PASSWORD_FILE=/run/operator-password \
        --entrypoint /migrate "$IMAGE"
    EOT
  }
}

resource "docker_container" "worker" {
  name          = "${local.label}-worker"
  image         = var.api_image
  depends_on    = [terraform_data.migrate]
  read_only     = true
  restart       = "unless-stopped"
  stop_timeout  = 25
  security_opts = ["no-new-privileges:true"]
  entrypoint    = ["/worker"]
  env           = ["DATABASE_URL_FILE=/run/worker-url"]

  labels {
    label = "cloud-resource.exercise"
    value = "recovery"
  }

  capabilities {
    drop = ["ALL"]
  }

  networks_advanced {
    name = docker_network.backend.name
  }

  volumes {
    host_path      = "${local.files}/worker-url"
    container_path = "/run/worker-url"
    read_only      = true
  }
}

output "worker_id" {
  value = docker_container.worker.id
}

resource "docker_container" "api" {
  name          = "${local.label}-api"
  image         = var.api_image
  depends_on    = [terraform_data.migrate]
  read_only     = true
  restart       = "unless-stopped"
  stop_timeout  = 25
  security_opts = ["no-new-privileges:true"]

  env = [
    "DATABASE_URL_FILE=/run/api-url",
    "JWT_SECRET_FILE=/run/jwt",
  ]

  labels {
    label = "cloud-resource.exercise"
    value = "recovery"
  }

  capabilities {
    drop = ["ALL"]
  }

  networks_advanced {
    name = docker_network.backend.name
  }
  networks_advanced {
    name = docker_network.frontend.name
  }

  ports {
    ip       = "127.0.0.1"
    internal = 8080
    external = 18085
  }

  volumes {
    host_path      = abspath("${path.module}/../../config/provisioning.json")
    container_path = "/config/provisioning.json"
    read_only      = true
  }

  dynamic "volumes" {
    for_each = toset(["api-url", "jwt"])
    content {
      host_path      = "${local.files}/${volumes.value}"
      container_path = "/run/${volumes.value}"
      read_only      = true
    }
  }
}

output "api_id" {
  value = docker_container.api.id
}

output "db_id" {
  value = docker_container.db.id
}
