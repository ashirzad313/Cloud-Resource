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

resource "docker_container" "api" {
  name          = "${local.label}-api"
  image         = var.api_image
  depends_on    = [docker_container.db]
  read_only     = true
  restart       = "unless-stopped"
  stop_timeout  = 25
  security_opts = ["no-new-privileges:true"]

  env = [
    "DATABASE_URL_FILE=/run/db-url",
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

  dynamic "volumes" {
    for_each = toset(["db-url", "jwt"])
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
