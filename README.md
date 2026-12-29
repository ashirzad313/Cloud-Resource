# Cloud Resource Management Platform

A portfolio-focused Go backend project that simulates cloud VM resource management. This is a learning-by-running project: one manageable step at a time, with a single cumulative README, direct commits to `main`, and manual verification at each milestone. The Go API currently simulates VMs. The [Phase 2 lab](#phase-2-aws-integration) observes a real AWS instance launched manually.

## Portfolio overview

A small **cloud control-plane simulation** written in Go: users manage their own virtual-machine records through an authenticated REST API. It models the lifecycle and persistence of infrastructure resources; it does not provision real cloud compute.

- Layered REST handlers, domain services and PostgreSQL repositories with versioned migrations.
- Owner-scoped CRUD, input validation, filtered/paginated lists, and transactional VM state transitions with event history.
- Asynchronous lifecycle worker that can resume persisted pending work after a restart.
- Salted password hashing, signed expiring JWTs and ownership checks on resource queries.
- Non-root Docker runtime, local Compose stack, liveness/readiness probes, structured request and worker logs, graceful shutdown.
- [GitHub Actions CI and delivery](https://github.com/ashirzad313/Cloud-Resource/actions/workflows/ci.yml): static analysis, tests, Docker smoke/shutdown check and publication of the verified commit-tagged image to GHCR.

```text
Client -> HTTP middleware / REST handlers -> auth & VM services -> PostgreSQL repositories
                                                    |                    |
                                             domain rules             persistent state
                                                                       + event history
Background lifecycle worker  --------------------------------------------^
```

**Reviewer starting point:** [Local demo](#quick-start-and-demo), [API reference](#api-reference), [verification status](#project-status-and-roadmap), and [engineering decisions and limitations](#milestone-10-step-4-final-project-presentation).

### Quick start and demo

Requires Docker with Compose. For a fresh clone only, copy .env.example to .env and set JWT_SECRET to the output of openssl rand -hex 32. Set a local database password using letters/numbers as described in the example. For an existing checkout, preserve your .env and existing volume.

```bash
docker compose up --build -d
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
```

When readiness returns 200, [register/login, create a VM, and exercise the lifecycle](#api-reference). The local stack binds the API to localhost; it is not deployed publicly.

## Project status and roadmap

**Milestone 1 complete:** Go HTTP server, routing and JSON health endpoint.

**Milestone 2 complete:** Dockerized Go API, PostgreSQL with Docker Compose, database connectivity and `/ready` manually verified.

**Milestone 3 complete:** VM schema, repository reads/writes, service validation, GET/POST endpoints and automatic migration tracking manually verified.

**Milestone 4 complete:** VM create, list, get and delete endpoints manually verified by the project owner; UUID validation and stopped-only deletion implemented.

**Milestone 5 complete:** VM lifecycle, background completion and persistent event history implemented; the project owner confirmed the lifecycle engine works as intended on 2026-12-11. Manual fault-injection and concurrency exercises are documented below; individual test outputs were not independently inspected.

**Milestone 6 complete:** registration, password verification, JWT issuance, authentication middleware and owner-scoped VM access implemented; the project owner confirmed authentication and authorization work as intended on 2026-12-11. Verification is based on the owner's local report, not an independently executed test suite.

**Milestone 7 complete:** bounded owner-scoped pagination, status/region filters, stable API error codes and shared JSON validation implemented. The project owner confirmed the API improvements work as intended on 2026-12-13; individual test outputs were not independently inspected.

**Milestone 8 in progress:** a single consolidated manual end-to-end, concurrency and failure-recovery verification exercise is documented below. Local execution pending. A comprehensive automated test suite is deferred at the owner's request to keep the portfolio scope focused.

**Milestone 9 complete:** Go CI, Docker build/smoke test and GHCR publishing verified by hosted run 49785320791. API reference documented. On 2026-12-16 the owner supplied local delivery-check probe output showing HTTP 200 ok and HTTP 503 not_ready on port 18080, matching the standalone published-image exercise. Local image identity was not independently inspected. Milestone 8 local verification remains outstanding.

**Milestone 10 implementation complete:** Step 1 adds JSON logs and request IDs (hosted run [50262623422](https://github.com/ashirzad313/Cloud-Resource/actions/runs/50262623422) passed); Steps 2–4 add graceful shutdown, focused HTTP/container hardening, tests and a reviewer-ready overview. See the [CI workflow](https://github.com/ashirzad313/Cloud-Resource/actions/workflows/ci.yml) for the latest hosted checks. Local Compose verification of the final revision is pending.

- [x] **1. Go API foundation (2–3 h):** entry point, HTTP routing, JSON health endpoint.
- [x] **2. Docker and PostgreSQL (4–6 h):** multi-stage Dockerfile, Compose networking, PostgreSQL connection and persistent volume; manually verified.
- [x] **3. Database design (6–8 h):** schema, constraints, migrations and repository layer.
- [x] **4. VM REST API (8–10 h):** create, list, get and delete VM records; manual verification complete.
- [x] **5. VM lifecycle (8–12 h):** state transitions, worker and event history; local functionality confirmed by the project owner.
- [x] **6. Authentication (8–12 h):** account signup, password hashing, tokens, ownership; local functionality confirmed by the project owner.
- [x] **7. API improvements (4–6 h):** validation, pagination, filtering and errors; local functionality confirmed by the project owner.
- [ ] **8. Quality and verification (1–2 h, reduced scope):** one consolidated manual regression, concurrency and failure-recovery exercise; comprehensive automated tests deferred. *(Exercise documented; local verification pending.)*
- [x] **9. Delivery and CI/CD (6–9 h):** GitHub Actions CI, automated Docker build, container registry delivery and API documentation; hosted checks passed and owner supplied expected local delivery-check probe results.
- [ ] **10. Polish (4–6 h):** logging, graceful shutdown, security and CV/interview-ready explanation. *(All steps implemented; local final verification pending.)*

**Phase 1 estimate: 51–74 learning hours.** For this solo learning project, work directly on `main` with descriptive commits and manual verification at each step. Feature branches are optional for risky experiments; do not mark a milestone complete before verification.

> **Current setup requirement:** Before running any Compose exercise from this README on the current main branch, configure the local JWT_SECRET as described in Milestone 6, Step 2. Preserve your existing database password and volume.

> **Authentication requirement:** Starting in Milestone 6, Step 3, all VM requests require a valid bearer token. Earlier unauthenticated curl examples are historical; add `-H "Authorization: Bearer $TOKEN"` to every VM curl request after obtaining a token as shown in Step 3. Health/readiness and register/login remain public. Keep this project local until ownership and other deployment safeguards are implemented.

> **Ownership requirement:** Step 4 scopes VM operations to the authenticated owner. Pre-ownership records remain in PostgreSQL with NULL owner_id and are inaccessible to customer API requests. Use newly created owned VMs for all earlier lifecycle exercises. Do not delete the volume or automatically assign legacy records to an account.

> **Pagination requirement:** Starting in Milestone 7, Step 1, GET /vms returns a page object (`items`, `limit`, `offset`, `has_more`) rather than a bare JSON array. Older examples of list responses are historical; inspect `items` and request additional pages as needed. Other VM responses are unchanged.

> **Error contract:** Step 3 adds a stable `code` to the existing `error` string. JSON-body endpoints require `Content-Type: application/json` (parameters such as charset are accepted). Older error examples omit the new code. Successful responses and `/ready` probe status responses are unchanged.

## Quick navigation

- [Phase 2 AWS roadmap and first EC2 lab](#phase-2-aws-integration)
- [Current API reference](#api-reference)
- [Local regression and recovery exercise](#milestone-8-consolidated-quality-and-verification-single-step)
- [CI/CD and published image verification](#milestone-9-step-4-delivery-verification-and-api-reference)
- [Structured logging and request IDs](#milestone-10-step-1-structured-logging-and-observability)
- [Graceful shutdown](#milestone-10-step-2-graceful-shutdown)
- [Security and reliability](#milestone-10-step-3-security-and-reliability)
- [Engineering decisions and project presentation](#milestone-10-step-4-final-project-presentation)
- [Repository structure](#current-repository-structure)

## Technology stack

- Go 1.27+ with standard-library HTTP routing
- `github.com/jackc/pgx/v5/pgxpool` for PostgreSQL connectivity and connection pooling
- Docker multi-stage Go build; Docker Compose for two services
- PostgreSQL 17 (development database)
- `github.com/golang-jwt/jwt/v5` v5.3.1 for signed JWTs
- Planned: schemas, VM lifecycle, authentication, GitHub Actions CI/CD

## Architecture today

```text
Mac / terminal
  |
  | curl localhost:8080
  v
Docker Desktop (Linux containers)
  |
  +-- api service (Go, port 8080)
  |     POST /auth/register -> registers a user
  |     POST /auth/login    -> verifies credentials and issues access token
  |     GET /auth/me       -> returns verified token subject
  |     VM routes         -> require valid bearer token and resource ownership
  |     GET /health -> reports whether Go HTTP server is responding
  |     GET /ready  -> pings PostgreSQL; 503 when unavailable
  |     GET /vms    -> lists owned VM records with pagination and filters
  |     POST /vms   -> validates and creates a VM
  |     GET /vms/{id} -> retrieves an individual VM
  |     DELETE /vms/{id} -> deletes a stopped VM
  |     POST /vms/{id}/start -> requests start
  |     POST /vms/{id}/stop  -> requests stop
  |     GET /vms/{id}/events -> lists recorded lifecycle transitions
  |     Background worker  -> completes eligible pending states
  |         |
  |         | DATABASE_URL uses host "db", port 5432
  |         v
  +-- db service (PostgreSQL 17, internal port 5432)
          |
          +-- postgres_data (named Docker volume)
```

Docker Compose creates a private project network. The API can resolve `db` by service name; `localhost` inside the API would refer to the API container, not PostgreSQL. **PostgreSQL port 5432 is intentionally not published on the Mac**, so use `docker compose exec db` for local database inspection.

At API startup, embedded SQL migrations create or upgrade the database schema before the HTTP server starts. The `/ready` endpoint checks database connectivity, not continuous schema correctness.

## Milestone 1: run without Docker

With Go 1.27 or newer installed:

```bash
go run ./cmd/api
```

Without a `DATABASE_URL`, the server can still run and `/health` returns HTTP 200, but `/ready` returns HTTP 503 because there is no configured database.

To use another port: `PORT=9090 go run ./cmd/api`.

## Milestone 2, Step 1: run just the API in Docker

```bash
docker build -t cloud-resource:dev .
docker run --rm --name cloud-api -p 127.0.0.1:8080:8080 cloud-resource:dev
```

In another terminal, `curl -i http://localhost:8080/health` should return HTTP 200 with `{"status":"ok"}`.

Stop the container using `Ctrl+C`. The `--rm` flag removes the stopped container. This mode does **not** connect PostgreSQL.

## Milestone 2, Step 2: API and PostgreSQL with Docker Compose

Prerequisites: Docker Desktop running, Docker Compose v2 (`docker compose`) available. No local PostgreSQL installation is required.

### 1. Configure local development credentials

```bash
cp .env.example .env
```

`.env.example` contains an **example local development password**. `.env` is excluded from Git and never committed. For now, keep the password alphanumeric because Compose inserts it into a connection URL. This is for local development, not a production secret-management design.

### 2. Start both services

First stop any manually running Go server or `docker run` container using host port 8080. Then:

```bash
docker compose up --build -d
docker compose ps
```

Compose starts `db`, waits for its PostgreSQL health check to pass, then starts `api`. The API connects using `DATABASE_URL=postgres://cloud_resource:...@db:5432/cloud_resource?sslmode=disable` (development only).

### 3. Verify API and database connectivity

```bash
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
docker compose logs api
```

Expected:

| Request | Status | Body |
| --- | --- | --- |
| `GET /health` | HTTP 200 | `{"status":"ok"}` |
| `GET /ready` | HTTP 200 | `{"status":"ready"}` |
| `GET /missing` | HTTP 404 | Default Go not-found response |

The API logs should include `connected to PostgreSQL`.

Ask PostgreSQL which database/user it is connected to:

```bash
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT current_database(), current_user;"
```

Expected: `cloud_resource` for both columns.

### 4. Optional: watch readiness react to a database outage

```bash
docker compose stop db
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
docker compose start db
```

While PostgreSQL is stopped, the Go server can still answer `/health` with 200, but `/ready` should return HTTP 503 with `{"status":"not_ready"}`. After PostgreSQL has started and accepted connections again, `/ready` should return 200. This distinction is useful to orchestrators and monitoring systems.

### 5. Stop without deleting database data

```bash
docker compose down
```

This removes the Compose containers and network but keeps the named `postgres_data` volume, where PostgreSQL stores its files. **Do not use `docker compose down -v` unless you intentionally want to delete that database volume and its data.** We'll explore SQL persistence and migrations in the next milestone.

### Troubleshooting

- **Missing password variable:** run `cp .env.example .env` in the repository root.
- **Port 8080 already allocated:** stop your previous `go run` or `docker run` instance; or change the host-side port in `compose.yaml` to `127.0.0.1:8081:8080` and curl port 8081.
- **API exits at startup:** inspect `docker compose logs api` and `docker compose ps`; it fails fast when it cannot authenticate or reach PostgreSQL.
- **Database not healthy:** inspect `docker compose logs db`. On an old retained volume, changing `POSTGRES_PASSWORD` in `.env` does **not** reset an existing PostgreSQL user's password.
- **Docker daemon unavailable:** start Docker Desktop and retry `docker version`.

## Milestone 3, Step 1: create our first database table (historical exercise)

**Do not execute the manual CREATE TABLE exercise on a new installation now.** Step 4 below applies migrations automatically. These commands document how we learned the initial schema.

A **migration** is a versioned SQL change to the database structure. The new files are:

- `migrations/000001_create_virtual_machines.up.sql` — creates the table and data constraints.
- `migrations/000001_create_virtual_machines.down.sql` — a destructive rollback that drops the table and **all VM data**. Do not run this casually.

The table has columns:

| Column | Type | Purpose |
| --- | --- | --- |
| `id` | `UUID` | Unique identifier, generated by PostgreSQL |
| `name` | `VARCHAR(100)` | Human-readable VM name; cannot be blank |
| `cpu_cores` | `INTEGER` | 1 to 64 cores |
| `memory_mb` | `INTEGER` | 512 to 262144 MB, in steps of 512 |
| `region` | `VARCHAR(50)` | Cloud region, cannot be blank |
| `status` | `VARCHAR(20)` | `stopped` by default, or starting/running/stopping/error |
| `created_at` | `TIMESTAMPTZ` | Creation time (UTC-capable timestamp) |
| `updated_at` | `TIMESTAMPTZ` | Update time (our Go code will maintain this later) |

The `CHECK` constraints enforce basic validity even if a different application writes to the database. We intentionally postpone user ownership and lifecycle-event tables until those features are introduced; later migrations will extend this schema.

### 1. Update the repository and start PostgreSQL

Run from the repository root:

```bash
git switch main
git pull --ff-only origin main
docker compose up -d
```

Your existing `.env` file from Milestone 2 stays local and is reused. If it is missing, copy `.env.example` to `.env` before starting Compose.

### 2. Apply the migration exactly once

```bash
docker compose exec -T db psql -X -v ON_ERROR_STOP=1 --single-transaction -U cloud_resource -d cloud_resource -f - < migrations/000001_create_virtual_machines.up.sql
```

Expected psql output includes `CREATE TABLE`. The `-T` flag disables a pseudo-terminal so shell redirection of the SQL file works. `ON_ERROR_STOP=1` makes psql return a failure on SQL errors.

**Historical note:** This exercise predates migration tracking. Running the same `CREATE TABLE` again reports that the relation already exists. Do not execute the down migration to make it rerunnable.

### 3. Inspect the schema

```bash
docker compose exec db psql -U cloud_resource -d cloud_resource -c '\d virtual_machines'
```

Look for the eight columns, a UUID primary key, and the named `CHECK` constraints.

### 4. Insert valid data

```bash
docker compose exec db psql -U cloud_resource -d cloud_resource -c "INSERT INTO virtual_machines (name, cpu_cores, memory_mb, region) VALUES ('web-server-01', 2, 4096, 'eu-central-1') RETURNING id, name, status;"
```

Expected: one row containing a generated UUID, `web-server-01`, and default status `stopped`.

Confirm it was saved:

```bash
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT name, cpu_cores, memory_mb, region, status FROM virtual_machines;"
```

### 5. Try an invalid record

```bash
docker compose exec db psql -U cloud_resource -d cloud_resource -c "INSERT INTO virtual_machines (name, cpu_cores, memory_mb, region) VALUES ('invalid-vm', 0, 4096, 'eu-central-1');"
```

**Expected failure:** `violates check constraint "vm_cpu_cores_valid"`. PostgreSQL refuses to store an impossible CPU allocation.

### 6. Confirm the Docker volume retains the data

```bash
docker compose down
docker compose up -d
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT name, status FROM virtual_machines;"
```

The inserted VM should still exist. The data is held in the named `postgres_data` volume and is not removed by `docker compose down`.

**Do not use `docker compose down -v`** for this experiment, because that removes the database volume.

## Milestone 3, Step 2: Go repository reads (verified)

The VM domain model and PostgreSQL repository map SQL rows to Go structs. We manually verified `List(ctx)` using a temporary `vmcheck` executable. The temporary CLI and its Docker build instructions have now been removed; the real API replaces them.

## Milestone 3, Step 3: create and list VMs through REST

The API now wires a repository and a service together at startup:

```text
HTTP handler -> VM service -> repository interface -> PostgreSQL repository -> PostgreSQL
```

- The HTTP handler decodes JSON, rejects malformed or oversized requests, and selects HTTP status codes.
- The service validates names, CPU, memory and region using the same limits as our schema.
- The repository executes parameterized SQL (`$1`, `$2`, etc.) and returns PostgreSQL-generated IDs, status and timestamps.
- The model has JSON field tags for a consistent API response; the request type only accepts user-editable fields.

Authentication is not implemented yet. These endpoints are for local development only, bound to the Mac's loopback address by Compose. Do not expose this API publicly. Listing currently returns all records; ownership and pagination are planned.

### 1. Get the latest code and rebuild

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
```

Keep the existing `.env` and PostgreSQL volume. Do not reapply the first migration if your table already exists. For fresh databases, Step 4 automatically creates the table.

### 2. List existing VMs

```bash
curl -i http://localhost:8080/vms
```

Expected: HTTP 200 with a JSON array containing the record created during Step 1 (or an empty array if no records exist).

### 3. Create a new VM

```bash
curl -i -X POST http://localhost:8080/vms \
  -H 'Content-Type: application/json' \
  -d '{"name":"database-server-01","cpu_cores":4,"memory_mb":8192,"region":"eu-central-1"}'
```

Expected: HTTP 201 Created, with the saved VM including a UUID, status `stopped`, and creation/update timestamps. The API simulates resources; no actual VM is provisioned. Each successful POST inserts a new record.

### 4. Verify service validation

```bash
curl -i -X POST http://localhost:8080/vms \
  -H 'Content-Type: application/json' \
  -d '{"name":"invalid-vm","cpu_cores":0,"memory_mb":8192,"region":"eu-central-1"}'
```

Expected: HTTP 400 Bad Request with a message that CPU cores must be between 1 and 64. The invalid row must not be inserted.

### 5. Compare API results with PostgreSQL

```bash
curl -i http://localhost:8080/vms
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT name, cpu_cores, memory_mb, region, status FROM virtual_machines;"
```

Both should show the newly created VM and any previous valid records.

If the API returns 500, inspect `docker compose logs api`. A missing-table error indicates a schema problem; check the startup migration logs. If the API was started without a configured database, VM routes return 503.

## Milestone 3, Step 4: automatic migration tracking

`migrations/migrate.go` embeds the forward SQL files using Go's `//go:embed` directive. The runner sorts the zero-padded filenames, obtains a PostgreSQL transaction-level advisory lock, creates a `schema_migrations` history table if needed, then executes and records pending migrations in one transaction. If any step fails, the transaction rolls back and the API does not start.

Only `*.up.sql` files are run. The runner owns the transaction, so forward migrations must not contain their own BEGIN/COMMIT or nontransactional SQL. Treat applied migration files as immutable and add new numbered files for future schema changes. This is a small forward-only runner for this project; it does not implement checksums or automatic rollback/down migrations.

### Existing development database: baseline once

If you manually applied migration 000001 in Step 1, you need to explicitly tell the runner that it is already applied. This is called **baselining**. Do not use these commands on a fresh database; the API will create its schema automatically.

```bash
git switch main
git pull --ff-only origin main
docker compose up -d --wait db
docker compose exec db psql -U cloud_resource -d cloud_resource -c '\d virtual_machines'
```

Confirm the existing table matches the eight columns and constraints in Step 1 before recording the baseline. The following command does not create or modify VM records. It refuses to baseline if the table is absent; it does not automatically compare the full schema.

```bash
docker compose exec -T db psql -X -v ON_ERROR_STOP=1 -U cloud_resource -d cloud_resource <<'SQL'
BEGIN;
SELECT pg_advisory_xact_lock(74632001);
DO $baseline$
BEGIN
    IF to_regclass('public.virtual_machines') IS NULL THEN
        RAISE EXCEPTION 'VM table is missing; do not baseline a fresh database';
    END IF;
END;
$baseline$;
CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO schema_migrations (version)
VALUES ('000001_create_virtual_machines.up.sql')
ON CONFLICT (version) DO NOTHING;
COMMIT;
SQL
```

Then rebuild the API:

```bash
docker compose up --build -d
docker compose logs api
curl -i http://localhost:8080/vms
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT * FROM schema_migrations;"
```

Expected: API logs include `database migrations up to date`, existing VMs remain, and the history contains migration 000001 and any later migrations included in the running build. Restart the API (`docker compose restart api`) and confirm the history is unchanged. Do not delete the volume.

### Fresh installation

With a new database, there is no baseline step. Copy `.env.example` to `.env` if needed, then run `docker compose up --build -d`. Expected startup logs include `applied migration: 000001_create_virtual_machines.up.sql` and later migration filenames; `GET /vms` initially returns an empty array.

Optional separate fresh-database verification: stop the original API to free port 8080, then use a distinct Compose project name that has not been used before:

```bash
docker compose stop api
docker compose -p cloud-resource-migration-check up --build -d
docker compose -p cloud-resource-migration-check logs api
curl -i http://localhost:8080/vms
docker compose -p cloud-resource-migration-check down
docker compose up -d
```

This uses a separate named volume, leaving your original VM data intact. The check project's volume is retained after down. If startup fails, inspect API logs before making any changes to the database.

Milestone 3 verified by the project owner. Milestone 4 finishes the remaining VM REST operations.

## Milestone 4: individual VM REST resources

The existing collection routes are joined by individual resource routes. The service validates UUID format, the repository maps missing rows to a domain error, and HTTP handlers translate errors into status codes. No new dependency or database migration is required.

| Method and path | Success | Expected errors |
| --- | --- | --- |
| GET /vms | 200, JSON array | 503 if database not configured; 500 for unexpected storage errors |
| POST /vms | 201, JSON object and Location header | 400 invalid input, 413 oversized body |
| GET /vms/{id} | 200, JSON object | 400 malformed UUID, 404 missing VM |
| DELETE /vms/{id} | 204, empty body | 400 malformed UUID, 404 missing VM, 409 VM not stopped |

All routes remain local-development-only until authentication and ownership checks are implemented. Deletion permanently removes the simulated VM record. The repository obtains a row lock with SELECT ... FOR UPDATE and checks the status inside the same transaction as the DELETE. This prevents concurrent updates of that row from invalidating the status check. Only stopped VMs may be deleted.

### Manual verification

Update `main` and rebuild:

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
```

Keep the existing database volume.

Create a **disposable** VM and copy the UUID from its response (or its Location header):

```bash
curl -i -X POST http://localhost:8080/vms \
  -H 'Content-Type: application/json' \
  -d '{"name":"delete-check","cpu_cores":2,"memory_mb":4096,"region":"eu-central-1"}'
```

Replace the example value below with that UUID.

```bash
VM_ID='PASTE-UUID-HERE'
curl -i "http://localhost:8080/vms/$VM_ID"
curl -i http://localhost:8080/vms/not-a-uuid
```

Expected: 200 for the disposable VM and 400 for the malformed ID.

To verify the deletion guard before the lifecycle API exists, temporarily set **only the disposable VM** to running using psql. This is a local manual test, not a real VM start operation:

```bash
docker compose exec -T db psql -X -v ON_ERROR_STOP=1 -U cloud_resource -d cloud_resource -v vm_id="$VM_ID" <<'SQL'
UPDATE virtual_machines SET status = 'running', updated_at = NOW()
WHERE id = :'vm_id'::uuid AND name = 'delete-check';
SQL
curl -i -X DELETE "http://localhost:8080/vms/$VM_ID"
curl -i "http://localhost:8080/vms/$VM_ID"
```

Expected: UPDATE 1, DELETE returns 409, GET returns 200 and status running. Return the disposable VM to stopped, then delete it:

```bash
docker compose exec -T db psql -X -v ON_ERROR_STOP=1 -U cloud_resource -d cloud_resource -v vm_id="$VM_ID" <<'SQL'
UPDATE virtual_machines SET status = 'stopped', updated_at = NOW()
WHERE id = :'vm_id'::uuid AND name = 'delete-check';
SQL
curl -i -X DELETE "http://localhost:8080/vms/$VM_ID"
curl -i "http://localhost:8080/vms/$VM_ID"
curl -i -X DELETE "http://localhost:8080/vms/$VM_ID"
curl -i http://localhost:8080/vms
```

Expected: UPDATE 1, DELETE 204 with no body, subsequent GET and DELETE 404, and list 200 with the original records intact. If UPDATE does not report 1, verify you copied the UUID of the disposable VM before continuing. Repeat GET /health and GET /ready to check previous behavior.

Milestone 5 will introduce lifecycle actions and asynchronous state changes.

## Milestone 5, Step 1: safe lifecycle requests

The service defines two user-triggered transitions: stopped -> starting and running -> stopping. Other current states produce HTTP 409 Conflict. The repository reads and locks the VM row with SELECT ... FOR UPDATE, checks the expected state, updates status and updated_at, and commits before responding. This shares the deletion lock protocol, so concurrent lifecycle and delete requests cannot overwrite a stale decision.

| Method and path | Accepted | Conflict |
| --- | --- | --- |
| POST /vms/{id}/start | 202, status starting | VM not stopped |
| POST /vms/{id}/stop | 202, status stopping | VM not running |

Both return 400 for malformed UUID and 404 for missing VM. The response includes a Location header pointing to the VM, which clients can GET to observe its state. No new migrations are needed because migration 000001 already permits these states.

**Historical exercise (Step 1, verified):** the commands below were used before the worker existed. On the current version, skip the manual state-update exercise and use Step 2 instead. The worker automatically completes pending states, so the exact intermediate-state timing of the old exercise no longer applies.

### Verify

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
curl -i -X POST http://localhost:8080/vms \
  -H 'Content-Type: application/json' \
  -d '{"name":"lifecycle-check","cpu_cores":2,"memory_mb":4096,"region":"eu-central-1"}'
```

Copy the disposable VM's UUID into the variable:

```bash
VM_ID='PASTE-UUID-HERE'
curl -i -X POST "http://localhost:8080/vms/$VM_ID/start"
curl -i "http://localhost:8080/vms/$VM_ID"
curl -i -X POST "http://localhost:8080/vms/$VM_ID/start"
curl -i -X POST "http://localhost:8080/vms/$VM_ID/stop"
curl -i -X DELETE "http://localhost:8080/vms/$VM_ID"
```

Expected: 202 starting, GET 200 starting, then three 409 conflicts. Simulate completion of the start for this disposable VM only:

```bash
docker compose exec -T db psql -X -v ON_ERROR_STOP=1 -U cloud_resource -d cloud_resource -v vm_id="$VM_ID" <<'SQL'
UPDATE virtual_machines SET status = 'running', updated_at = NOW()
WHERE id = :'vm_id'::uuid AND name = 'lifecycle-check' AND status = 'starting';
SQL
curl -i -X POST "http://localhost:8080/vms/$VM_ID/stop"
curl -i "http://localhost:8080/vms/$VM_ID"
```

Expected: UPDATE 1, POST 202 stopping and GET 200 stopping. Leave this VM in stopping for the next step; the worker will complete pending transitions. No real VM is started or stopped.

For a concurrency experiment, create another stopped disposable VM and issue two start requests simultaneously: exactly one should be accepted, while the other returns 409 if both complete normally. Step 2 introduces asynchronous completion using a Go background worker. Event history and crash recovery verification follow.

## Milestone 5, Step 2: background worker and goroutines

The worker runs in a separate goroutine inside the existing API process. It polls every second, completing up to 50 pending VM transitions per poll after a minimum simulated delay of eight seconds. A VM's status and updated_at are the durable work record. No new tables, dependencies, containers or real infrastructure are needed.

The worker has its own process-scoped context rather than an HTTP request context. Every poll has a five-second database timeout. Query failures are logged and retried on later ticks. Graceful process shutdown is planned for a later milestone.

The repository uses a transaction and a common table expression (CTE) to select eligible rows with FOR UPDATE SKIP LOCKED and update them together. Multiple cooperating workers can skip each other's locked rows rather than processing the same pending transition. Completion is logged only after commit. This is safe for our database-only simulation, not an exactly-once guarantee for external provisioning side effects. At Step 2, completions were only logged; Step 3 adds the events table and records completions atomically.

### Verify automatic start and stop

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
docker compose logs api
curl -i http://localhost:8080/vms
```

Look for "VM lifecycle worker started". Any pending VM from Step 1 becomes eligible and is completed automatically.

Create a new disposable VM:

```bash
curl -i -X POST http://localhost:8080/vms \
  -H 'Content-Type: application/json' \
  -d '{"name":"worker-check","cpu_cores":2,"memory_mb":4096,"region":"eu-central-1"}'
```

Copy its ID and run:

```bash
VM_ID='PASTE-UUID-HERE'
curl -i -X POST "http://localhost:8080/vms/$VM_ID/start"
curl -i "http://localhost:8080/vms/$VM_ID"
sleep 10
curl -i "http://localhost:8080/vms/$VM_ID"
curl -i -X POST "http://localhost:8080/vms/$VM_ID/stop"
sleep 10
curl -i "http://localhost:8080/vms/$VM_ID"
docker compose logs --tail=30 api
```

Expected: POST 202 starting, immediate GET starting (unless the delay has elapsed), later GET running, POST 202 stopping, later GET stopped. Logs show both committed completions. Timing is approximate; if the database is busy or unavailable, the worker retries later. No manual SQL updates are required.

The next step adds durable event history; a subsequent step will explicitly verify recovery after interruptions and concurrent operations.

## Milestone 5, Step 3: persistent lifecycle event history

Migration 000002 creates vm_events, a one-to-many child table referencing virtual_machines.id. Each successful state transition through the API or worker writes one event with the previous state, next state and the VM's updated_at timestamp, in the same database transaction. A failure to insert the event rolls back the state change. Rejected requests and earlier state changes are not recorded; this is not event sourcing or a complete audit log. Direct SQL changes are not captured. Creation and deletion are outside this transition-only history.

The foreign key uses ON DELETE CASCADE: deleting a stopped VM also deletes its event history. This is intentionally resource-scoped history, not a permanent audit trail. The composite index on (vm_id, id) supports ordered event retrieval. IDs are generated by PostgreSQL and can have gaps.

GET /vms/{id}/events returns 200 with a JSON array, ordered by event ID. A VM without recorded transitions returns []; malformed IDs return 400, missing VMs 404. The repository reads existence and events using a read-only REPEATABLE READ transaction, so both queries see a consistent snapshot even if a concurrent deletion occurs. Authentication and pagination are future work.

### Verify migration and events

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
docker compose logs --tail=30 api
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT version FROM schema_migrations ORDER BY version;"
```

Expected: migration 000002 is applied once, and both migration versions are present. Keep the existing volume; do not baseline or reapply SQL manually. Verify with a new disposable VM:

```bash
curl -i -X POST http://localhost:8080/vms \
  -H 'Content-Type: application/json' \
  -d '{"name":"event-check","cpu_cores":2,"memory_mb":4096,"region":"eu-central-1"}'
```

Copy its ID:

```bash
VM_ID='PASTE-UUID-HERE'
curl -i "http://localhost:8080/vms/$VM_ID/events"
curl -i -X POST "http://localhost:8080/vms/$VM_ID/start"
sleep 10
curl -i "http://localhost:8080/vms/$VM_ID"
curl -i -X POST "http://localhost:8080/vms/$VM_ID/stop"
sleep 10
curl -i "http://localhost:8080/vms/$VM_ID"
curl -i "http://localhost:8080/vms/$VM_ID/events"
```

Expected: initially [], then exactly four events for this new VM: stopped -> starting -> running -> stopping -> stopped. If completion is delayed, poll GET until the expected state is reached before submitting the next action. An extra stop request while stopped returns 409 and must not add an event. Restart the API and check the same event list remains.

```bash
curl -i -X POST "http://localhost:8080/vms/$VM_ID/stop"
docker compose restart api
curl -i "http://localhost:8080/vms/$VM_ID/events"
```

Optional: compare directly with PostgreSQL using `docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT * FROM vm_events ORDER BY id;"`. Deleting the disposable stopped VM cascades to its events; the events endpoint then returns 404.

Step 4 below verifies interrupted operations and concurrency.

## Milestone 5, Step 4: crash recovery and concurrency verification

No new application code is required. The persisted intermediate states, row locks, transactional event inserts and periodic worker already implement the database-only recovery mechanism. The following manual fault-injection exercises verify it; they do not prove all possible failure scenarios or exactly-once external provisioning.

Run only against the local development Compose project, using a new disposable VM. Keep PostgreSQL's named volume. Do not use down -v. These checks intentionally interrupt the API and, in the optional final check, PostgreSQL.

### Prepare a disposable resource

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
curl -i http://localhost:8080/ready
curl -i -X POST http://localhost:8080/vms \
  -H 'Content-Type: application/json' \
  -d '{"name":"recovery-check","cpu_cores":2,"memory_mb":4096,"region":"eu-central-1"}'
```

Continue when readiness is 200. Copy the new VM's UUID:

```bash
VM_ID='PASTE-UUID-HERE'
curl -i "http://localhost:8080/vms/$VM_ID/events"
```

Expect 200 and [].

### 1. Kill the API after accepting startup

Run these together, not as separate manually timed commands:

```bash
curl --fail-with-body -i -X POST "http://localhost:8080/vms/$VM_ID/start" &&
docker compose kill -s SIGKILL api
```

Expect HTTP 202 with starting, then the API container stops abruptly. Check the persisted state and history while the API is down:

```bash
docker compose exec -T db psql -X -v ON_ERROR_STOP=1 -U cloud_resource -d cloud_resource -v vm_id="$VM_ID" <<'SQL'
SELECT id, status FROM virtual_machines WHERE id = :'vm_id'::uuid;
SELECT from_status, to_status FROM vm_events WHERE vm_id = :'vm_id'::uuid ORDER BY id;
SQL
```

Expect starting and exactly one stopped -> starting event. If the VM already reached running, the worker completed before the kill; repeat with a fresh disposable VM to demonstrate an interrupted pending operation. Do not modify its status manually.

```bash
sleep 10
docker compose start api
sleep 3
curl -i "http://localhost:8080/vms/$VM_ID"
curl -i "http://localhost:8080/vms/$VM_ID/events"
```

Expect running and two events (stopped -> starting, starting -> running). Poll GET again if startup or database access is delayed. Restart once more and check that the event count stays two:

```bash
docker compose restart api
sleep 3
curl -i "http://localhost:8080/vms/$VM_ID/events"
```

### 2. Concurrent start requests

Return the same disposable VM to stopped and confirm the worker completed the stop:

```bash
curl -i -X POST "http://localhost:8080/vms/$VM_ID/stop"
sleep 10
curl -i "http://localhost:8080/vms/$VM_ID"
```

Only continue once stopped. Submit two start requests concurrently:

```bash
curl -sS -o /dev/null -w 'Request A: %{http_code}\n' -X POST "http://localhost:8080/vms/$VM_ID/start" &
curl -sS -o /dev/null -w 'Request B: %{http_code}\n' -X POST "http://localhost:8080/vms/$VM_ID/start" &
wait
sleep 10
curl -i "http://localhost:8080/vms/$VM_ID/events"
```

Expect one 202 and one 409 (either order), then six events in total for this VM if all preceding checks passed: two for the first start, two for the stop, and two for the second start. Rejected requests do not create events.

### 3. Optional database outage

```bash
docker compose stop db
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
docker compose logs --tail=20 api
docker compose start db
docker compose up -d --wait db
curl -i http://localhost:8080/ready
```

Expect health 200, readiness 503 during the outage, worker errors in the logs after a poll, and readiness 200 after PostgreSQL recovers. Confirm the existing VM is still running and has the same six events. If readiness is not yet 200, retry after the database accepts connections. A successful new stop/start after recovery confirms that the worker continues processing; no manual state changes are needed.

### Verification status

Milestone 5 is complete based on the project owner's confirmation that the lifecycle engine works as intended. Retain the documented fault-injection and concurrency exercises for future regression verification. Authentication and resource ownership are implemented in Milestone 6. Real infrastructure calls would additionally need idempotency/reconciliation; this simulation only commits PostgreSQL state and events.

## Milestone 6, Step 1: registration and password hashing

Migration 000003 creates users with UUID primary key, unique normalized email, password_hash and created_at. VM ownership is intentionally unchanged. POST /auth/register accepts email and password, validates the input, generates a fresh 16-byte cryptographic salt and derives a 32-byte key with standard-library crypto/pbkdf2 (HMAC-SHA256, 600,000 iterations). The stored string encodes algorithm, cost, salt and derived key. The public User struct contains no password or hash. Passwords are not trimmed or logged. A process-local four-slot channel bounds concurrent hash work; this is not rate limiting.

For this local exercise, ASCII emails are case-insensitive account identifiers; no email verification is performed. Passwords require at least 15 characters and at most 256 bytes. Duplicate email returns 409, including concurrent registrations; the unique constraint is authoritative. The explicit duplicate response permits account enumeration and is a learning-stage tradeoff. Real deployment requires TLS, rate limits, breached-password screening, email verification, and an account-enumeration policy. OWASP prefers Argon2id for new systems; PBKDF2 is chosen here to use Go's standard library. See https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html.

### Manual verification (local only; use disposable credentials)

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
docker compose logs --tail=30 api
curl -i http://localhost:8080/ready
```

Expect migration 000003_create_users.up.sql on first startup and readiness 200. No manual migrations or volume deletion.

```bash
curl -i -X POST http://localhost:8080/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.test","password":"demo-only-passphrase-2026"}'
```

Expect 201 with id, email and created_at only. Repeat using ALICE@example.test to see 409 (use a new example email if already registered). Try an invalid email or short password for 400. Register bob@example.test using the same disposable password to demonstrate that salts make the stored hashes different.

Inspect the database without printing the full stored hashes:

```bash
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT email, split_part(password_hash, '\$', 1) AS algorithm, split_part(password_hash, '\$', 2) AS iterations, length(password_hash) AS stored_length FROM users ORDER BY email;"
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT COUNT(DISTINCT password_hash) AS distinct_hashes FROM users WHERE email IN ('alice@example.test', 'bob@example.test');"
```

The second query should return 2 after both registrations. Login and verification of supplied passwords follow in Step 2. At Step 1 the VM API was unauthenticated. See Step 3 for the current authentication requirements. Do not expose this version publicly.

## Milestone 6, Step 2: login and JWT issuance

POST /auth/login reads the existing user's encoded PBKDF2 hash and reuses the stored salt and cost to derive a candidate key. Constant-time comparison checks the keys. Unknown emails and incorrect passwords return the same 401 error. A dummy derivation for unknown accounts reduces the obvious timing difference, but is not a guarantee of identical request timing. Registration and login share the four-slot hashing limit.

On valid credentials, the auth service uses TokenManager and the pinned golang-jwt/jwt/v5 library to sign a 15-minute HS256 access token. Claims: sub (user UUID), iss (cloud-resource), aud (cloud-resource-api), iat and exp. A signed token is not encrypted. Do not put credentials in the payload or log tokens. The client treats the token as a bearer credential. Token validation is implemented in Step 3; ownership follows in Step 4. No refresh tokens or revocation mechanism yet.

### Required configuration (also required for earlier exercises on current main)

Keep your existing .env and PostgreSQL password. Add a new random signing key to .env once. If JWT_SECRET already exists, edit that line instead of appending a duplicate. Never commit the secret or paste it into a chat. For an existing .env without JWT_SECRET, run:

```bash
printf '\nJWT_SECRET=%s\n' "$(openssl rand -hex 32)" >> .env
```

For a fresh clone copy .env.example to .env first, then replace the blank JWT_SECRET line with a randomly generated 64-character hexadecimal value. Docker Compose passes JWT_SECRET to the API container and refuses to start without it. The API also validates the key length/encoding at startup. Keep the same key across normal restarts. A new random key invalidates earlier tokens once verification is implemented.

### Manual verification

```bash
git switch main
git pull --ff-only origin main
# Configure JWT_SECRET as above before starting.
docker compose up --build -d
curl -i http://localhost:8080/ready
```

Use a previously registered disposable account, or register alice@example.test using the Step 1 example if it does not exist:

```bash
curl -i -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.test","password":"demo-only-passphrase-2026"}'
```

Expect 200 with access_token, token_type Bearer and expires_in 900. Do not share the token. Repeat with a wrong password and an unknown email; both must return 401 with the same generic error. Invalid JSON returns 400. No new migration is needed. At Step 2 the VM API was still unauthenticated; Step 3 protects it, and Step 4 adds ownership. Keep it bound to localhost. Production requires TLS, rate limits, secure client storage, and a token lifecycle/revocation policy.

## Milestone 6, Step 3: authentication middleware

The middleware checks for one Authorization header with the Bearer scheme, limits token size, verifies the HS256 signature using the existing secret, and validates issuer, audience, required expiration, issued-at, UUID subject and token lifetime. It rejects missing, malformed, tampered or expired tokens with 401 and a WWW-Authenticate challenge. The token subject becomes a typed request-context value only after verification. The existing VM handlers are mounted under one protected router. GET /auth/me demonstrates the verified subject; it does not fetch a user record.

Health, readiness, registration and login remain public. Every VM route now requires authentication. At Step 3, authentication alone permitted all authenticated users to operate on all VMs. Step 4 now enforces ownership. No per-request account existence lookup, token revocation or refresh tokens yet. Keep the application local. The worker does not need a bearer token; it operates internally.

### Verify locally

```bash
git switch main
git pull --ff-only origin main
# Preserve the existing JWT_SECRET in .env.
docker compose up --build -d
curl -i http://localhost:8080/health
curl -i http://localhost:8080/vms
```

Expect 200 and 401 respectively. Use the existing disposable Alice account from Step 1 (register it if missing). Capture the access token without printing it, using Python 3 to extract the JSON field:

```bash
TOKEN=$(curl -fsS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.test","password":"demo-only-passphrase-2026"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:8080/auth/me
curl -i -H "Authorization: Bearer $TOKEN" http://localhost:8080/vms
curl -i -H "Authorization: Bearer not-a-token" http://localhost:8080/vms
curl -i -H "Authorization: Bearer ${TOKEN}x" http://localhost:8080/vms
```

Expect 200 with user_id, 200 VM list, 401 and 401. The subject should match the registered user's UUID. After the 15-minute token lifetime, repeat a protected request with the old token: expect 401. Login again for a new token. Never share real bearer tokens.

No schema migration, key rotation or new dependency is required. The next step adds an owner_id foreign key and authorization to every user-facing VM repository operation.

## Milestone 6, Step 4: authorization and resource ownership

Migration 000004 adds owner_id, a UUID foreign key referencing users(id) with ON DELETE RESTRICT, and an index on (owner_id, created_at, id). Existing rows remain NULL-owned, preserved but hidden from all customer API operations. New API inserts always receive the verified subject from the request context. The column remains nullable specifically for legacy data; privileged direct SQL can still create NULL-owned records. A future deliberate backfill can make it NOT NULL. The internal worker continues processing pending states, including legacy rows, independently of customer identity.

The HTTP handler extracts the verified subject from context and passes it explicitly to the VM service and repository. Clients cannot supply owner_id in the create body. The service validates the owner UUID. All list, get, create, delete, start, stop and event queries are scoped to that owner; mutation locks include the owner predicate. Event reads also join the parent VM and retain the consistent snapshot. Unowned and other-owner VMs return the same 404 as nonexistent VMs. Invalid or missing tokens still produce 401. This is application-enforced authorization, not PostgreSQL row-level security or physical tenant isolation. No user deletion or resource transfer endpoint exists.

### Manual verification

Preserve .env and JWT_SECRET, and pull/rebuild:

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
docker compose logs --tail=30 api
curl -i http://localhost:8080/ready
```

Expect migration 000004 on first startup and readiness 200. Register the disposable Alice and Bob accounts from Step 1 if necessary, then log in:

```bash
ALICE_TOKEN=$(curl -fsS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.test","password":"demo-only-passphrase-2026"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
BOB_TOKEN=$(curl -fsS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"bob@example.test","password":"demo-only-passphrase-2026"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
curl -i -H "Authorization: Bearer $ALICE_TOKEN" http://localhost:8080/auth/me
curl -i -H "Authorization: Bearer $BOB_TOKEN" http://localhost:8080/auth/me
```

Both should return distinct user IDs. Create a fresh Alice VM:

```bash
curl -i -X POST http://localhost:8080/vms \
  -H "Authorization: Bearer $ALICE_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"alice-owner-check","cpu_cores":2,"memory_mb":4096,"region":"eu-central-1"}'
```

Expect 201 and Alice's owner_id. Copy the VM UUID:

```bash
VM_ID='PASTE-UUID-HERE'
curl -i -H "Authorization: Bearer $ALICE_TOKEN" http://localhost:8080/vms
curl -i -H "Authorization: Bearer $BOB_TOKEN" http://localhost:8080/vms
curl -i -H "Authorization: Bearer $BOB_TOKEN" "http://localhost:8080/vms/$VM_ID"
curl -i -X POST -H "Authorization: Bearer $BOB_TOKEN" "http://localhost:8080/vms/$VM_ID/start"
curl -i -X POST -H "Authorization: Bearer $BOB_TOKEN" "http://localhost:8080/vms/$VM_ID/stop"
curl -i -X DELETE -H "Authorization: Bearer $BOB_TOKEN" "http://localhost:8080/vms/$VM_ID"
curl -i -H "Authorization: Bearer $BOB_TOKEN" "http://localhost:8080/vms/$VM_ID/events"
```

Alice sees her VM; Bob's list excludes it and all five individual requests return 404. Alice's VM stays stopped and events remain empty. Verify the owner can still complete lifecycle actions:

```bash
curl -i -X POST -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$VM_ID/start"
sleep 10
curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$VM_ID"
curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$VM_ID/events"
```

Expect 202, then running and two events. If the worker is delayed, poll again. Repeat stop after running and verify stopped and four events. Verify no token returns 401. Try adding owner_id to the create JSON: expect 400. A new Bob VM should appear only in Bob's list. Renew tokens if expired.

Inspect legacy rows without changing them:

```bash
docker compose exec db psql -U cloud_resource -d cloud_resource -c "SELECT id, name, owner_id, status FROM virtual_machines ORDER BY created_at;"
```

Milestones 5 and 6 are marked complete based on the project owner's local confirmation on 2026-12-11; individual test outputs were not independently inspected. Earlier lifecycle tests now require an owner token and newly created owned VMs. Keep localhost-only; production safeguards and automated regression tests are future work.

## Milestone 7, Step 1: VM list pagination

GET /vms accepts limit (default 20, range 1–100) and offset (default 0, range 0–2147483647). Pagination parameters must be single unsigned decimal integers; malformed, duplicate, empty, unsupported or out-of-range values return 400. Step 2 also supports status and region filters. Authentication and owner-scoping are unchanged. This is a breaking change to the list response shape only: instead of a bare JSON array, clients receive a page object:

```json
{
  "items": [],
  "limit": 20,
  "offset": 0,
  "has_more": false
}
```

The example is an empty collection. PostgreSQL applies WHERE owner_id, ORDER BY created_at, id, LIMIT and OFFSET. The unique ID breaks ties in creation timestamps; migration 000004 already provides the matching owner/creation/ID index. The service requests limit+1 rows, trims the extra row if present, and reports has_more. If true, request offset+limit for the next page (within the supported offset range). No total count query is performed. Empty pages return 200 and items: []. Offset pagination is not a consistent snapshot across HTTP requests; inserts/deletes can shift pages, and deep offsets can be expensive. Cursor pagination is a future alternative. Event history pagination is not changed in this step.

### Manual verification

Preserve .env, JWT_SECRET and the database volume.

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
curl -i http://localhost:8080/ready
```

Log in using the disposable Alice account from Milestone 6:

```bash
TOKEN=$(curl -fsS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.test","password":"demo-only-passphrase-2026"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
```

Create at least five disposable owned VMs (existing VMs may also be listed):

```bash
for n in 1 2 3 4 5; do
  curl -fsS -X POST http://localhost:8080/vms \
    -H "Authorization: Bearer $TOKEN" \
    -H 'Content-Type: application/json' \
    -d "{\"name\":\"page-check-$n\",\"cpu_cores\":2,\"memory_mb\":4096,\"region\":\"eu-central-1\"}"
done
```

Request pages and compare IDs while keeping the collection unchanged:

```bash
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=2&offset=0'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=2&offset=2'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=2&offset=4'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms'
```

Expect 200, at most two items in each explicit page, no repeated IDs for an unchanged collection, and correct has_more. If there are exactly five VMs, pages contain 2, 2, 1 with has_more true, true, false. If there are older owned VMs, continue paging until has_more is false. Default limit is 20.

```bash
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=0'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=101'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?offset=-1'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=abc'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=2&limit=3'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=2&offset=100000'
curl -i 'http://localhost:8080/vms?limit=2'
```

Expect five 400 responses, then an empty page with 200 if fewer than 100001 owned VMs exist, then 401. Log in as Bob and verify that his pages do not contain Alice's VM IDs, even if he knows the offset or sends a different owner_id query (unsupported, 400). No new migration or dependency is required. Milestone 7 is complete based on the owner's local confirmation on 2026-12-13.

## Milestone 7, Step 2: VM list filtering

GET /vms accepts optional status and region query parameters in addition to limit and offset. Status must exactly match stopped, starting, running, stopping or error. Region is an exact, case-sensitive match to the stored region string, with 1–50 Unicode characters, valid UTF-8, no NUL and no surrounding whitespace. Region creation remains unchanged: the project does not have a fixed catalog of cloud regions. Omit a filter to disable it; explicitly empty or repeated filters are invalid and return 400. Unknown parameters including owner_id still return 400.

Both filters are combined with AND and the mandatory authenticated owner predicate. PostgreSQL applies them before ORDER BY, LIMIT and OFFSET. The service copies ListOptions and increases the repository's fetch limit by one, so has_more reflects only matching records. The public page response is unchanged. Filtered pages can change between requests as resources or their statuses change. When switching filters, restart at offset 0.

The query uses one fixed SQL statement with optional predicates such as AND ($2::text = '' OR status = $2::text). Every value is a bound parameter, never interpolated into SQL. No schema or dependency changes are needed. The existing owner/created_at/id index remains useful; selective filters may require extra scanning, particularly with generic query plans. Measure with EXPLAIN (ANALYZE, BUFFERS) on representative data before adding more indexes.

### Manual verification

Preserve .env, JWT_SECRET and the database volume.

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
curl -i http://localhost:8080/ready
```

Log in as Alice using the Step 1 example to set TOKEN. Create three disposable VMs across two regions and capture the ID of the first one:

```bash
RUN_ID=$(date +%s)
REGION_A="filter-a-$RUN_ID"
REGION_B="filter-b-$RUN_ID"

VM_ID=$(curl -fsS -X POST http://localhost:8080/vms \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"filter-running\",\"cpu_cores\":2,\"memory_mb\":4096,\"region\":\"$REGION_A\"}" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')

for region in "$REGION_A" "$REGION_B"; do
  curl -fsS -X POST http://localhost:8080/vms \
    -H "Authorization: Bearer $TOKEN" \
    -H 'Content-Type: application/json' \
    -d "{\"name\":\"filter-stopped\",\"cpu_cores\":2,\"memory_mb\":4096,\"region\":\"$region\"}"
done

curl -i -X POST -H "Authorization: Bearer $TOKEN" "http://localhost:8080/vms/$VM_ID/start"
sleep 10
curl -i -H "Authorization: Bearer $TOKEN" "http://localhost:8080/vms/$VM_ID"
```

Wait until the first VM is running. The generated region labels are synthetic for test isolation, not real provider regions.

```bash
curl -i -H "Authorization: Bearer $TOKEN" "http://localhost:8080/vms?region=$REGION_A&limit=1"
curl -i -H "Authorization: Bearer $TOKEN" "http://localhost:8080/vms?region=$REGION_A&limit=1&offset=1"
curl -i -H "Authorization: Bearer $TOKEN" "http://localhost:8080/vms?region=$REGION_A&status=running&limit=1"
curl -i -H "Authorization: Bearer $TOKEN" "http://localhost:8080/vms?region=$REGION_A&status=stopped"
curl -i -H "Authorization: Bearer $TOKEN" "http://localhost:8080/vms?region=$REGION_B&status=running"
```

Expect 200 in each case: first and second pages each contain one VM, with has_more true and false respectively; the next two requests each contain one matching VM; the final request returns items: [] and has_more: false. This checks that the extra-row technique is applied after filtering.

```bash
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?status=invalid'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?status='
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?region=%20'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?status=running&status=stopped'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?owner_id=someone-else'
```

Expect 400 for each. Repeat the region A filter with Bob's valid token from Milestone 6: expect an empty page, even though Alice has resources there. No token returns 401. Renew expired tokens as needed. Repeat Step 1 pagination checks without filters. Milestone 7 is complete based on the owner's local confirmation on 2026-12-13.

## Milestone 7, Step 3: standardized errors and JSON validation

Application errors now return {"code":"INVALID_INPUT","error":"human-readable message"} with application/json and Cache-Control: no-store. Codes are stable identifiers; do not branch on the wording. Existing error strings remain a field, but wording may change. The HTTP adapter translates domain errors rather than making services depend on HTTP. Unexpected failures are logged generically and return INTERNAL_ERROR without database details or credentials. Context deadline/cancellation errors map to SERVICE_UNAVAILABLE when a response can still be sent.

| HTTP | Code | Example |
|---|---|---|
| 400 | INVALID_JSON | Malformed, non-object, duplicate/unknown fields, null values, trailing JSON or wrong field types |
| 400 | INVALID_INPUT | Invalid VM fields, UUID, pagination, filters or registration policy |
| 401 | AUTH_REQUIRED | Missing, invalid or expired bearer token |
| 401 | INVALID_CREDENTIALS | Wrong email/password |
| 404 | VM_NOT_FOUND | Missing, other-owner or unowned VM |
| 404 | ROUTE_NOT_FOUND | Unknown route |
| 405 | METHOD_NOT_ALLOWED | Wrong method on known route; Allow header |
| 409 | EMAIL_TAKEN | Duplicate registration |
| 409 | VM_STATE_CONFLICT | Invalid lifecycle transition/deletion |
| 413 | BODY_TOO_LARGE | Body exceeds endpoint limit |
| 415 | UNSUPPORTED_MEDIA_TYPE | Missing/incorrect JSON content type |
| 500 | INTERNAL_ERROR | Unexpected application failure |
| 503 | SERVICE_UNAVAILABLE | Dependency not configured or recognized context cancellation/deadline |

Shared readJSON validates content type, bounds the body (4 KiB auth / 64 KiB VM create), rejects invalid raw UTF-8, requires one object and rejects duplicate, unknown or null fields and trailing content. Field names are case-sensitive; omitted fields are still checked by domain validation. JSON strings use Go's standard decoder semantics (escaped unpaired surrogates may be replaced by U+FFFD). Body-less endpoints do not require a JSON content type. VM and auth service validation remains separate from transport parsing. Login still returns the same generic 401 for incorrect credentials. Protected VM routes and /auth/me retain authentication before routing/ownership checks. The /health and /ready probe responses (including not_ready 503) intentionally keep their existing status-only shape. HTTP server-level protocol errors and ServeMux canonical-path redirects are outside the application JSON contract. No changes to SQL, tokens, success models or migrations.

### Manual verification

Preserve .env, JWT_SECRET and the database volume. Pull main and rebuild with docker compose up --build -d. Login as Alice using Step 1 to set TOKEN. Repeat pagination, filtering, ownership and lifecycle checks.

```bash
curl -i 'http://localhost:8080/vms'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=0'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms/not-a-uuid'
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms/00000000-0000-0000-0000-000000000000'
curl -i -X PUT -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms'
curl -i 'http://localhost:8080/no-such-route'
```

Expect 401 AUTH_REQUIRED (with WWW-Authenticate), 400 INVALID_INPUT twice, 404 VM_NOT_FOUND (assuming the zero UUID is absent), 405 METHOD_NOT_ALLOWED (Allow: GET, HEAD, POST), and 404 ROUTE_NOT_FOUND.

```bash
curl -i -X POST http://localhost:8080/auth/login -d '{}'
curl -i -X POST http://localhost:8080/auth/login -H 'Content-Type: application/json' -d 'null'
curl -i -X POST http://localhost:8080/auth/login -H 'Content-Type: application/json' -d '{"email":"a@example.test","email":"b@example.test","password":"demo-only-passphrase-2026"}'
curl -i -X POST http://localhost:8080/auth/login -H 'Content-Type: application/json' -d '{"email":"alice@example.test","password":"wrong-password"}'
curl -i -X POST http://localhost:8080/vms -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"name":"invalid","cpu_cores":0,"memory_mb":4096,"region":"eu-central-1"}'
python3 -c 'print(" " * 5000)' | curl -i -X POST http://localhost:8080/auth/login -H 'Content-Type: application/json' --data-binary @-
```

Expect 415 UNSUPPORTED_MEDIA_TYPE, 400 INVALID_JSON twice, 401 INVALID_CREDENTIALS, 400 INVALID_INPUT, and 413 BODY_TOO_LARGE. Also verify valid login, create and delete (204 with no body) are unchanged; /ready still reports status ready or not_ready. Milestone 7 is complete based on the owner's local confirmation on 2026-12-13. No new dependencies or automated test files.

## Milestone 8: consolidated quality and verification (single step)

Scope agreed with the owner: reuse the existing manual checks instead of creating a comprehensive automated suite. Unit tests isolate business logic; integration tests exercise real dependencies; end-to-end tests exercise the complete HTTP-to-database workflow. Regression checks repeat previously working behavior after changes. The following manual exercise is not automated coverage, a load test or a production security audit. It does not prove all possible interleavings. A future CI build alone will not replace regression tests.

### 1. Prepare the local environment

Run only against this disposable localhost development stack, not a shared or production database. Preserve .env, JWT_SECRET and the existing volume. Use a single terminal session (macOS zsh or bash). Do not use docker compose down -v. Register Alice and Bob using Milestone 6 if they do not already exist. Use the existing disposable demo credentials.

```bash
git switch main
git pull --ff-only origin main
docker compose up --build -d
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready

ALICE_TOKEN=$(curl -fsS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.test","password":"demo-only-passphrase-2026"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
BOB_TOKEN=$(curl -fsS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"bob@example.test","password":"demo-only-passphrase-2026"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
```

Both probes should return 200. If login fails or either token is empty, stop and resolve login first. Do not print or share tokens. Renew them after 15 minutes.

### 2. End-to-end regression and tenant isolation

Create two stopped VMs in a unique synthetic region to isolate this run from earlier exercises.

```bash
REGION="quality-$(python3 -c 'import uuid; print(uuid.uuid4().hex)')"
VM_ID=$(curl -fsS -X POST http://localhost:8080/vms \
  -H "Authorization: Bearer $ALICE_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"quality-lifecycle\",\"cpu_cores\":2,\"memory_mb\":4096,\"region\":\"$REGION\"}" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
SECOND_ID=$(curl -fsS -X POST http://localhost:8080/vms \
  -H "Authorization: Bearer $ALICE_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"quality-pagination\",\"cpu_cores\":2,\"memory_mb\":4096,\"region\":\"$REGION\"}" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
```

Stop if either VM ID is empty. Run:

```bash
curl -i http://localhost:8080/vms
curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms?region=$REGION&status=stopped&limit=1"
curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms?region=$REGION&status=stopped&limit=1&offset=1"
curl -i -H "Authorization: Bearer $BOB_TOKEN" "http://localhost:8080/vms?region=$REGION"
curl -i -X DELETE -H "Authorization: Bearer $BOB_TOKEN" "http://localhost:8080/vms/$VM_ID"
curl -i -H "Authorization: Bearer $ALICE_TOKEN" 'http://localhost:8080/vms?limit=0'
curl -i -X POST -H "Authorization: Bearer $ALICE_TOKEN" -H 'Content-Type: application/json' -d '{"name":' http://localhost:8080/vms
```

Expected respectively: 401 AUTH_REQUIRED; 200 with one item and has_more true; 200 with the other item and has_more false; 200 with empty items; 404 VM_NOT_FOUND; 400 INVALID_INPUT; 400 INVALID_JSON.

### 3. Concurrency and worker crash recovery

Send two simultaneous start requests for the first stopped VM:

```bash
curl -sS -o /dev/null -w 'Start A: %{http_code}\n' -X POST -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$VM_ID/start" &
curl -sS -o /dev/null -w 'Start B: %{http_code}\n' -X POST -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$VM_ID/start" &
wait
sleep 10
curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$VM_ID"
curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$VM_ID/events"
```

Expect one 202, one 409 (order arbitrary), then running and exactly two events. Poll again if the worker has not completed yet.

For the second, still-stopped VM, simulate a crash immediately after accepting its start:

```bash
curl --fail-with-body -i -X POST -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$SECOND_ID/start" && docker compose kill -s SIGKILL api
docker compose exec -T db psql -X -v ON_ERROR_STOP=1 -U cloud_resource -d cloud_resource -v vm_id="$SECOND_ID" <<'SQL'
SELECT status FROM virtual_machines WHERE id = :'vm_id'::uuid;
SELECT from_status, to_status FROM vm_events WHERE vm_id = :'vm_id'::uuid ORDER BY id;
SQL
sleep 10
docker compose start api
```

While the API is down, expect starting and exactly one event. If already running, the crash missed the pending window; repeat on a fresh stopped VM to verify actual interrupted-work recovery. Always restart the API even if a check fails. After readiness returns 200, verify the second VM is running and has exactly two events:

```bash
curl -i http://localhost:8080/ready
curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$SECOND_ID"
curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$SECOND_ID/events"
```

Poll if necessary. The worker recovers pending state from PostgreSQL, not from its previous process memory.

### 4. Dependency failure and recovery

```bash
docker compose stop db
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
docker compose start db
docker compose up -d --wait db
curl -i http://localhost:8080/ready
```

While PostgreSQL is stopped, /health stays 200 and /ready returns 503 with status not_ready. After recovery /ready returns 200. Restore db even if a check fails. Poll readiness if necessary.

Finish the workflow and remove only the two VMs created above (and any deliberately created retry VM separately). Do not delete unrelated records.

```bash
for id in "$VM_ID" "$SECOND_ID"; do
  curl -i -X POST -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$id/stop"
done
sleep 10
for id in "$VM_ID" "$SECOND_ID"; do
  curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$id"
  curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$id/events"
done
```

Expect 202 for both stops, then stopped and four events each. Only after confirming the stopped state:

```bash
for id in "$VM_ID" "$SECOND_ID"; do
  curl -i -X DELETE -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$id"
  curl -i -H "Authorization: Bearer $ALICE_TOKEN" "http://localhost:8080/vms/$id"
done
unset ALICE_TOKEN BOB_TOKEN
```

Expect 204 then 404 for each.

### Completion criteria

- [ ] Authentication, ownership, filtering, pagination and invalid request regression checks passed.
- [ ] Concurrent start produces one accepted transition and one conflict, with no duplicate events.
- [ ] Interrupted pending operation recovers after API restart.
- [ ] Database outage correctly separates liveness from readiness; operations recover.
- [ ] Stop/delete workflow and cleanup passed.

Report failures rather than marking them passed. Existing detailed milestone exercises remain available for investigating problems. Milestone 8 is not complete until the owner confirms the consolidated local run. No application changes, new dependencies or automated test files are introduced.

## Milestone 9, Step 1: continuous integration with GitHub Actions

The workflow at .github/workflows/ci.yml runs on pushes to main and manual workflow_dispatch. We keep the owner's main-only workflow; this is a post-push check, not a required pre-merge gate. The hosted Ubuntu runner checks out the commit, installs the Go version declared in go.mod, restores dependency/build caches when available, downloads and verifies modules, runs go vet ./..., runs go test ./..., and builds the API binary in RUNNER_TEMP. GOTOOLCHAIN=local prevents an implicit toolchain download after setup; GOFLAGS=-mod=readonly prevents implicit go.mod changes during build/test. The actions are pinned to full commit SHAs (v6) for repeatability and token permissions are read-only; checkout does not persist credentials. The job has a ten-minute timeout.

CI checks compilation and selected static-analysis issues. go test currently compiles packages but there are no automated test files, so [no test files] is expected and is not evidence that business behavior passed regression tests. No PostgreSQL service, real credentials or .env file is required for this step. The Step 1 verify job does not build Docker images, publish to a registry or deploy. The temporary binary is not published as a downloadable artifact. Step 2 adds a separate Docker job.

### Verify on GitHub

Open the repository Actions tab, select CI, and inspect the run for this commit. If no run appears, check whether Actions is enabled or use Run workflow on main. Each step should succeed; expand the Go version and build logs. A failed job is not a successful build, and a successful build does not verify database behavior. If setup-go cannot find the declared version or dependency resolution fails, inspect the logs before changing the project's Go version or dependency pins. No change to the existing Go toolchain or Dockerfile was made in this step. Do not mark the milestone verified until the hosted run succeeds and the remaining delivery steps are completed. Milestone 8 manual verification remains separate.

Verification: the Step 1 hosted CI run [49093243740](https://github.com/ashirzad313/Cloud-Resource/actions/runs/49093243740) completed successfully for commit a309691bb37cf9a6b590ed4f3e54d48f97e0b8d8. This does not constitute automated business-logic regression coverage.

## Milestone 9, Step 2: automated Docker build and smoke test

The CI workflow now has a second job, docker-build, with needs: verify. GitHub only starts it if the Go verification job succeeds. Jobs have separate hosted runner workspaces, so this job checks out the same commit again. It uses the existing multi-stage Dockerfile without modification and the Docker CLI already available on the hosted Ubuntu runner.

The command docker build --tag "$IMAGE_NAME:$GITHUB_SHA" . builds the image from the repository root and tags it with the full source commit SHA. This records source provenance, not a cryptographic guarantee of identical image contents across rebuilds (base images can change). Docker compiles the Go binary again in the build stage; it does not reuse the temporary executable from the verify job.

The smoke test starts that exact image with host loopback port 18080 mapped to container port 8080. No DATABASE_URL, JWT_SECRET or PostgreSQL service is supplied. This deliberately exercises the application's existing database-free startup path. The test expects /health to return HTTP 200 and {"status":"ok"}, and /ready to return HTTP 503 and {"status":"not_ready"}. A bounded curl retry allows startup time. A shell EXIT trap prints container logs and removes the test container on success or failure. Neither secrets nor a local database volume are involved. A failing command fails the job. This is a startup/probe smoke test, not a database integration or authorization regression test.

### Verify on GitHub

Open Actions > CI and inspect the new run. Expect two successful jobs: verify, then docker-build. Expand the Docker build and smoke test steps and look for the image build, health response, readiness HTTP status 503, and "Container smoke test passed". A deliberate 503 is the correct readiness result without a configured database. At Step 2 the image existed only on the ephemeral runner. Step 3 adds persistent registry publishing after the smoke test. No production service is deployed, and no new test files or application dependencies are added.

Verification: the Step 2 hosted workflow [49767972586](https://github.com/ashirzad313/Cloud-Resource/actions/runs/49767972586) completed successfully for commit 3944491e23df5cb63020febabb6db8c29affcf80.

## Milestone 9, Step 3: continuous delivery to GitHub Container Registry

The docker-build job now publishes the exact locally built and smoke-tested image to GHCR after all preceding steps succeed. There is no separate publish runner and no second image build. Only main is eligible for publishing (including a manual run on main). The verify job retains contents: read; docker-build receives contents: read and packages: write. GitHub supplies a short-lived GITHUB_TOKEN for the job. No personal token or repository secret needs to be created for this workflow. The token is passed to docker login through stdin, not printed, and the step logs out on exit. Package permissions and repository policies still apply. Existing package visibility is not changed by this workflow; a newly published GHCR package is private by default. Keep access restricted unless deliberately choosing public distribution.

The image is named ghcr.io/ashirzad313/cloud-resource:<full commit SHA>. The shell lowercases GITHUB_REPOSITORY for registry naming. OCI source and revision labels identify the GitHub repository and source commit. The workflow adds a registry-qualified tag to the tested image and pushes its layers and manifest. It prints the image reference and repository digest in the log. No latest tag is published: each commit has its own tag, avoiding a shared moving tag across concurrent runs. A commit tag can still be overwritten on a rebuild; pull by manifest digest when exact image identity matters. This is continuous delivery, not continuous deployment.

### Verify publishing and pulling

1. Open Actions > CI for the Step 3 commit, and inspect docker-build > Publish verified image to GHCR. Verify the step succeeded, and copy the full published image reference (or digest) from the log.
2. Check the repository/account Packages section for cloud-resource and its version. If publishing is denied, check that the package is linked to this repository and grants its Actions workflow write access. Do not solve this by committing credentials or changing visibility.
3. For a private package, authenticate locally with a GitHub personal access token (classic) with read:packages and permission to access the package. Create it in GitHub settings and paste it at the password prompt, not into source code, shell command arguments or chat. For an already-public package, anonymous pull is possible.

```bash
docker login ghcr.io --username ashirzad313
```

Enter the token at the password prompt. Copy the full image tag shown by the successful workflow:

```bash
IMAGE='ghcr.io/ashirzad313/cloud-resource:PASTE_FULL_COMMIT_SHA'
docker pull --platform linux/amd64 "$IMAGE"
docker run --rm -d --name cloud-resource-delivery-check \
  --platform linux/amd64 -p 127.0.0.1:18080:8080 "$IMAGE"
curl -i http://127.0.0.1:18080/health
curl -i http://127.0.0.1:18080/ready
docker rm -f cloud-resource-delivery-check
```

Expect 200 ok and 503 not_ready (no database configured). The standard hosted Ubuntu runner builds a Linux amd64 image; Apple Silicon Docker Desktop needs amd64 emulation for this check. On a different machine use its supported platform or build a native image separately. Run only on localhost, and use an unused port/container name. This standalone run does not touch the Compose database volume or existing API container. For a private package, optionally docker logout ghcr.io after pulling. The image is now stored locally and remotely; the runner can be discarded. Step 4 below documents the API and records the hosted publishing result. Local delivery-check probe results are recorded in Step 4. No automated business-logic tests, production deployment, or multi-platform publishing are introduced.

## Milestone 9, Step 4: delivery verification and API reference

Hosted evidence (recorded 2026-12-16):

| Check | Source commit | Result |
|---|---|---|
| Go CI | a309691 | [Run 49093243740: success](https://github.com/ashirzad313/Cloud-Resource/actions/runs/49093243740) |
| Go CI + Docker build + smoke test | 3944491 | [Run 49767972586: success](https://github.com/ashirzad313/Cloud-Resource/actions/runs/49767972586) |
| Go CI + Docker build + smoke test + GHCR publish | d7a5937 | [Run 49785320791: success](https://github.com/ashirzad313/Cloud-Resource/actions/runs/49785320791) |

Both jobs and the individual Publish verified image to GHCR step in the last run were checked and report success. The published tag for that run is:

```text
ghcr.io/ashirzad313/cloud-resource:d7a5937043c9166d4d19325c581eaaed3e5f29c1
```

This tag is derived from the verified commit and publishing workflow. The package manifest digest and visibility were not independently inspected. A README-only commit can also trigger a new image build because the workflow listens to all main pushes. The recorded tag is a known successful source revision, not a moving latest tag. Follow the Step 3 local pull/run procedure using this tag; use the digest from the workflow log for exact image identity. A private package needs an authorized read:packages credential locally. Do not change visibility just to test pulling.

Expected standalone response: GET /health returns 200 with {"status":"ok"} and GET /ready returns 503 with {"status":"not_ready"} because PostgreSQL is not configured. For database-backed testing, use the existing local Compose environment and Milestone 8 exercise. No deployment target is configured.

Completion evidence:
- [x] Hosted Go verification passed.
- [x] Hosted Docker build and standalone smoke test passed.
- [x] Hosted registry publish step passed.
- [x] Current API reference documented.
- [x] Owner supplied expected local standalone delivery-check probe output (2026-12-16): /health 200 ok and /ready 503 not_ready on port 18080. Image identity and pull command output were not independently inspected.

Milestone 9 is complete based on hosted results and the owner's local probe output. Milestone 8's manual regression exercise remains unverified. Hosted compilation, static analysis and smoke testing are not comprehensive regression coverage. No new application code or pipeline job is required for Step 4.

## Milestone 10, Step 1: structured logging and observability

The API now writes newline-delimited JSON logs to stdout using Go's standard-library log/slog package. Docker captures the output; no new dependencies, logging server or monitoring infrastructure are needed. Startup, HTTP requests and the VM worker are identified by their component field.

A middleware surrounds the entire HTTP router, including authentication, so normally completed requests have a single access record whether accepted or rejected. It generates a fresh random X-Request-ID for each request and returns it in the response header. An incoming X-Request-ID is ignored; the ID is for correlation, not authentication. A request-scoped logger is carried in context so unexpected account and VM operation errors share the access record's request ID. The middleware wraps http.ResponseWriter to record the first final HTTP status (default 200). It does not change response bodies, public error codes or VM business rules.

Example access record (illustrative values):

```json
{"time":"2026-12-18T10:00:00Z","level":"INFO","msg":"HTTP request completed","component":"http","request_id":"EXAMPLE_REQUEST_ID","method":"GET","route":"/health","status":200,"duration_ms":0}
```

- INFO: normally completed 2xx/3xx responses; WARN: 4xx responses; ERROR: 5xx responses.
- Duration is server-side handler elapsed time in whole milliseconds; it does not measure asynchronous VM completion or the full client network round trip.
- The route is an allow-listed template such as /vms/{id}/start, never a raw URL or arbitrary path. Authentication failures may show the outer /vms/ boundary; redirects use redirect, and unknown routes and unrecognized patterns use unmatched. Nonstandard methods use OTHER. New route templates should be added to the middleware's allow-list.
- Application access logs omit request/response bodies, authorization headers, raw URLs, queries, email addresses, passwords, database connection strings and tokens. Startup and worker errors deliberately omit potentially sensitive raw storage error text. Worker transition logs include the VM UUID and old/new states, not credentials.
- Worker activity is independent of request contexts. The persistent VM event history remains the record of lifecycle transitions; these operational logs are not an audit log or distributed tracing system. No metrics, log aggregation or streaming/upgraded HTTP endpoints are added. Steps 2 and 3 add graceful shutdown and panic handling. Requests that never enter or return through the HTTP boundary (for example malformed requests rejected by the server, or process termination) may not produce a normal completion record. The HTTP server may separately log protocol diagnostics.

### Local verification

From your existing checkout, preserve .env and the PostgreSQL volume:

```bash
git pull --ff-only
docker compose up --build -d
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
curl -i http://localhost:8080/vms
docker compose logs --tail=30 api
```

Expect 200 for /health, 200 for /ready with a healthy configured database, and 401 for /vms without a bearer token in the configured stack. Each response has a different X-Request-ID. Find each ID in the JSON logs and compare its method, route and HTTP status. Readiness without a configured database still returns 503, as in the delivery smoke test. Try the normal authenticated start/stop exercise to see HTTP 202 and later independent VM worker transition records. Docker Compose may prefix the JSON with the service name.

A focused regression test in internal/httpapi/logging_test.go covers logging and correlation for health, readiness, authorization rejection, nested VM routes, redirects, unknown routes, status recording and sensitive-data exclusion. The existing CI job runs it via go test ./...; no extra CI job is needed. This is not a comprehensive VM/business-logic test suite and does not complete Milestone 8. Local inspection of the Compose logs remains pending.

## Milestone 10, Step 2: graceful shutdown

The API listens for SIGINT and SIGTERM using signal.NotifyContext. On shutdown it stops accepting new connections and drains active HTTP requests for up to 15 seconds using a fresh context. If the drain fails or times out, it force-closes connections and returns a nonzero process exit. Requests do not inherit the canceled signal context; they retain their individual timeouts.

The independent VM worker remains alive during the HTTP drain. Afterward, the application cancels its context and waits for its goroutine to return **before** closing the PostgreSQL pool. Startup database connection and migration contexts also respect shutdown signals. Normal shutdown returns exit code 0; startup and server errors return nonzero after cleanup. The lifecycle worker resumes eligible persisted transitions when the application restarts. A force-close or process kill cannot guarantee request completion, and database/worker cleanup also requires cooperative context cancellation. Compose grants the container 25 seconds before forced termination; this is a grace period, not an absolute guarantee that all work will finish.

### Local shutdown/restart verification

Run against the existing development stack (not a production service):

```bash
git pull --ff-only
docker compose up --build -d
curl -i http://localhost:8080/ready
docker compose stop api
docker compose logs --tail=40 api
docker compose ps -a api
docker compose up -d api
curl -i http://localhost:8080/ready
```

On an idle healthy database-backed stack, expect the following messages in order: HTTP shutdown requested, HTTP requests drained, VM lifecycle worker stopped, PostgreSQL pool closed, API shutdown complete. The process should exit 0. After restart readiness should return 200 when PostgreSQL is reachable. Try the Milestone 8 pending-transition recovery exercise to verify durable VM state. No database or volume is removed by these commands.

The Go tests cover draining an active request, forced connection closure on deadline, and worker cancellation during a repository operation. CI's standalone smoke test additionally sends Docker's stop signal, requires exit code zero and verifies shutdown logs before publishing.

## Milestone 10, Step 3: security and reliability

Existing safeguards include per-owner resource queries, parameterized SQL, transaction/row locks for state changes, bounded JSON requests and list pagination, validated JWTs, salted password hashes and bounded concurrent password derivation. The final pass adds these limited runtime safeguards:

| Control | Setting |
|---|---|
| HTTP header read timeout | 5 seconds |
| HTTP whole-request read timeout | 10 seconds |
| HTTP response write timeout | 20 seconds |
| Idle keep-alive timeout | 60 seconds |
| Configured HTTP header limit | 16 KiB |
| MIME interpretation | X-Content-Type-Options: nosniff on application responses |
| Panic boundary | Sanitized 500 INTERNAL_ERROR before a final response; abort the connection after a final response has started |
| API runtime | Non-root scratch image; Compose read-only root filesystem, all Linux capabilities dropped, no-new-privileges |
| Container termination | 25-second stop grace period |

The panic boundary logs an error correlated with the request ID, omits the panic value, and does not attempt to overwrite a committed response. A caught panic does not roll back arbitrary external effects; transaction ownership and domain rules still matter. It does not catch panics from unrelated goroutines or server-level faults. The timeouts bound network I/O; they are not a global CPU or concurrency limit. Server-level protocol rejection can occur before middleware and may not have a JSON response envelope.

CI validates the Compose configuration with non-secret placeholder values; the isolated image smoke test uses the same restricted runtime flags, checks the nosniff header, confirms the two probes, and exercises shutdown. No added dependency or deployment target is needed. The PostgreSQL service and named data volume are unchanged.

**Not a production security certification.** The project is local-development only: TLS/ingress, authentication rate limiting and abuse controls, managed secrets/rotation, backup/restore drills, infrastructure provisioning, bounded event history and load/integration testing remain out of scope. .env is gitignored, but local Compose environment values are visible to authorized Docker operators. Do not expose this service publicly or use it for real tenant workloads without additional safeguards.

## Milestone 10, Step 4: final project presentation

### Engineering decisions to explain in an interview

| Decision | Trade-off and rationale |
|---|---|
| Domain errors separate from HTTP codes | Application rules stay transport-independent; the REST adapter translates errors. |
| Repository interface and dependency wiring | Domain code does not own PostgreSQL connection details, so the layers are easier to test and change. |
| Persisted transitional states and event history | Return 202 after committing acceptance; the worker completes asynchronously and can recover after a restart. Transactional row updates avoid invalid concurrent transitions. |
| Owner-scoped queries | Authorization is enforced at the database query boundary, not just by checking whether a JWT is valid. |
| Build once, deliver the verified image | One smoke-tested image is pushed by commit SHA; use its manifest digest when exact rollback identity matters. |
| Probes, request IDs, shutdown | Distinguish process health from dependency readiness, correlate failures, and release dependencies in order. |

### Short portfolio description

Built a Go REST backend simulating cloud VM resource management with PostgreSQL persistence, asynchronous lifecycle transitions and transactional event history. Implemented JWT authentication and owner-scoped access, Docker Compose, structured logging and graceful shutdown. Automated Go verification, container smoke tests and commit-tagged image delivery to GHCR with GitHub Actions.

### Suggested demonstration (5–7 minutes)

1. Show the architecture and Docker Compose services; run health and readiness probes.
2. Register/login with a disposable account, create a VM, start it and retrieve its transition history.
3. Demonstrate a rejected lifecycle action or another owner's inaccessible VM; explain the domain vs HTTP error boundary.
4. Correlate a response request ID with the JSON logs, then stop/restart the API and inspect shutdown logs and persisted state.
5. Show the hosted GitHub Actions run and commit-tagged GHCR image. Explain that this is continuous delivery, not a publicly deployed cloud platform.

### Verification status and scope

The implementation and documentation for all ten milestones are now present. Hosted CI evidence is linked from the roadmap and workflow; Step 1's hosted checks passed. Check the latest workflow for the final commit's result. The focused tests cover the HTTP boundary, request logging, lifecycle worker cancellation and HTTP shutdown; they are not comprehensive business-logic or PostgreSQL integration tests. Milestone 8's local regression exercise and final Compose log/restart verification remain for the owner. Do not mark those local exercises passed without performing them. No real cloud resources or production deployment are claimed.

## API reference

This reference describes the current REST contract; older examples in earlier milestones are historical. The service is a simulated VM management backend, not a real cloud provisioner. The development base URL is http://localhost:8080. Docker Compose binds the API to localhost; it is not a public TLS endpoint.

### Endpoints

| Method and path | Auth | Success | Purpose |
|---|---|---|---|
| GET /health | Public | 200 | Process liveness |
| GET /ready | Public | 200 | Database readiness; 503 when unavailable |
| POST /auth/register | Public | 201 | Register account; returns user object |
| POST /auth/login | Public | 200 | Verify credentials; returns access token |
| GET /auth/me | Bearer | 200 | Return verified user_id |
| GET /vms | Bearer | 200 | List owned VMs with filters/pagination |
| POST /vms | Bearer | 201 | Create a stopped VM; Location header |
| GET /vms/{id} | Bearer | 200 | Retrieve one owned VM |
| DELETE /vms/{id} | Bearer | 204 | Delete stopped VM; no response body |
| POST /vms/{id}/start | Bearer | 202 | Accept stopped-to-starting transition; Location header |
| POST /vms/{id}/stop | Bearer | 202 | Accept running-to-stopping transition; Location header |
| GET /vms/{id}/events | Bearer | 200 | List committed lifecycle transitions in event-ID order |

GET routes also support HEAD via Go ServeMux. All protected VM queries derive owner identity from the verified JWT, never a supplied owner_id. Other-owner, missing and legacy unowned VMs return the same 404 VM_NOT_FOUND. Unknown routes return 404; unsupported methods on known routes return 405 with Allow, subject to authentication for protected routes.

### Authentication and input

For register/login send Content-Type: application/json and a body such as:

```json
{"email":"alice@example.test","password":"demo-only-passphrase-2026"}
```

Register normalizes ASCII email identifiers (trimmed, lowercased, maximum 254 bytes, valid address). Passwords are not trimmed; registration requires at least 15 characters and at most 256 bytes. Duplicate email returns 409. Registration response fields are id (UUID), email and created_at (timestamp); no password/hash is returned. Login returns access_token, token_type ("Bearer") and expires_in (900 seconds). Tokens are signed HS256 JWTs with validated issuer, audience, subject and lifetime. /auth/me returns {"user_id":"<UUID>"}. No refresh or token revocation endpoint exists.

For protected routes send Authorization: Bearer <access_token>. JSON-body endpoints accept exactly one JSON object with unique, recognized, non-null, case-sensitive fields and correct types. Request size is bounded at 4 KiB for auth and 64 KiB for VM creation. Content-Type application/json is required on these endpoints; bodyless endpoints do not require it. Keep tokens out of logs, source and shared screenshots.

### VM creation and response

```json
{"name":"web-server","cpu_cores":2,"memory_mb":4096,"region":"eu-central-1"}
```

| Field | Rule |
|---|---|
| name | Trimmed, 1–100 Unicode characters, valid UTF-8, no NUL |
| cpu_cores | Integer, 1–64 |
| memory_mb | Integer, 512–262144, multiple of 512 |
| region | Trimmed, 1–50 Unicode characters, valid UTF-8, no NUL; simulated region label, not a provider catalog |

The full VM response contains id, owner_id, name, cpu_cores, memory_mb, region, status, created_at and updated_at. IDs are UUID strings; timestamps are JSON date-time strings. Status is server-controlled and initially stopped. Do not send id, owner_id, status or timestamps in the creation body.

### List, filtering and pagination

Example: GET /vms?status=running&region=eu-central-1&limit=10&offset=0

| Parameter | Default | Accepted values |
|---|---|---|
| limit | 20 | Unsigned decimal integer 1–100 |
| offset | 0 | Unsigned decimal integer 0–2147483647 |
| status | Omitted | stopped, starting, running, stopping, error |
| region | Omitted | Exact case-sensitive region label, 1–50 valid Unicode characters, no NUL or surrounding whitespace |

Each parameter may occur once; empty, malformed, unknown or duplicate parameters return 400. Filters apply together with owner scoping before ordering/pagination. The response is a page object with items (array of full VM objects, empty array when none), limit, offset and has_more. If has_more is true, continue with offset+limit, within supported bounds, keeping filters the same. No total count is returned. Ordering uses created_at, id. Offset pages can shift when resources change between requests.

### Lifecycle and event history

Stopped -> starting -> running -> stopping -> stopped. Start and stop return 202 after persisting the accepted state and event in one transaction. The worker completes eligible pending transitions asynchronously (minimum simulated delay eight seconds, polling approximately once per second; actual completion may take longer). Poll the resource GET or events endpoint; 202 does not guarantee completion. Invalid transitions and deletion of a non-stopped VM return 409. Events contain id (integer), vm_id (UUID), from_status, to_status and created_at. The event array is not paginated; creation, rejected operations and deletion are not recorded as events. Deleting a VM cascades to its events. The error status is recognized but no simulated failure transition is exposed by this API.

### Error contract

Application errors include stable code and human-readable error fields:

```json
{"code":"VM_NOT_FOUND","error":"virtual machine not found"}
```

| HTTP status | Codes |
|---|---|
| 400 | INVALID_JSON, INVALID_INPUT |
| 401 | AUTH_REQUIRED, INVALID_CREDENTIALS |
| 404 | VM_NOT_FOUND, ROUTE_NOT_FOUND |
| 405 | METHOD_NOT_ALLOWED |
| 409 | EMAIL_TAKEN, VM_STATE_CONFLICT |
| 413 | BODY_TOO_LARGE |
| 415 | UNSUPPORTED_MEDIA_TYPE |
| 500 | INTERNAL_ERROR |
| 503 | SERVICE_UNAVAILABLE |

Clients should branch on code, not English message text. AUTH_REQUIRED also returns WWW-Authenticate. The readiness probe intentionally uses {"status":"not_ready"} instead of the error envelope; server-level protocol errors and canonical path redirects are outside this contract.

### Quick local API example

Use the existing Compose setup from earlier milestones (preserve .env and database volume). Register the disposable example account first if it does not exist. Start the stack and obtain a fresh token:

```bash
docker compose up --build -d
curl -i http://localhost:8080/ready
TOKEN=$(curl -fsS -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.test","password":"demo-only-passphrase-2026"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
curl -i -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/vms?limit=5'
unset TOKEN
```

For a complete create/start/stop/delete and failure recovery walkthrough, see Milestone 8. This Markdown reference is intentionally maintained in the single cumulative README; OpenAPI generation, Swagger UI and a deployed public API are outside the current scope.

## Current repository structure

```text
cmd/api/main.go              # Server startup, signal handling and dependency wiring
cmd/api/server.go            # Bounded HTTP shutdown and connection draining
cmd/api/server_test.go       # Active request draining and forced shutdown tests
internal/auth/user.go        # Public user model
internal/auth/service.go     # Registration and login rules
internal/auth/password.go    # Salted PBKDF2 hashing and verification
internal/auth/token.go       # JWT issuance, validation and signing key configuration
internal/httpapi/auth_middleware.go # Bearer authentication and request identity
internal/storage/postgres/user_repository.go # Account persistence
internal/httpapi/auth_handler.go # Registration and login handlers
internal/vm/vm.go            # VM domain model
internal/vm/pagination.go    # List options, filter validation, bounds and page model
internal/vm/service.go       # Business rules and repository interface
internal/vm/lifecycle.go     # Lifecycle state constants
internal/vm/worker.go        # Periodic background worker and storage contract
internal/vm/worker_test.go   # Worker cancellation regression test
internal/vm/event.go         # Lifecycle event domain model
internal/storage/postgres/vm_repository.go # SQL query and row mapping
internal/httpapi/router.go   # HTTP route registration and health/readiness
internal/httpapi/logging.go  # Request IDs, JSON access logs and HTTP panic boundary
internal/httpapi/logging_test.go # Focused request logging regression tests
internal/httpapi/reliability_test.go # Panic handling and response header tests
internal/httpapi/vm_handler.go # JSON request and response handling
internal/httpapi/list_query.go # List query parameter parsing
internal/httpapi/response.go  # JSON responses and stable error codes
internal/httpapi/request.go   # Shared bounded JSON object decoder
go.mod / go.sum              # Go dependencies and verified module checksums
Dockerfile                   # Multi-stage build and non-root runtime
.github/workflows/ci.yml     # Hosted Go verification, Docker smoke/shutdown test and GHCR delivery
.dockerignore                # Excludes unnecessary build context
compose.yaml                 # API, PostgreSQL, health check and named volume
.env.example                 # Example local development credentials
.gitignore                   # Excludes .env and local files from Git
README.md                    # All documentation and progress tracking
scripts/watch-ec2.sh         # Read-only AWS CLI lifecycle watcher
migrations/000001_*.sql      # Versioned VM table up/down migrations
migrations/000002_*.sql      # VM lifecycle event history
migrations/000003_*.sql      # User accounts
migrations/000004_*.sql      # VM ownership
migrations/migrate.go        # Embedded migration runner and version tracking
```

## Phase 1 architecture

The VM API now follows this architecture:

```text
REST handlers -> application services -> repository layer -> PostgreSQL
```

A background worker inside the same Go application performs simulated VM lifecycle transitions.

## Phase 2: AWS integration

The goal is to use the existing authenticated Go API to manage a real EC2 instance. The local simulator stays available for development. Today the AWS exercise is separate from the API.

- [ ] **11. Observe EC2 (20–30 min).** Launch one private lab instance, observe a stop and start, then verify cleanup. Live verification pending.
- [ ] **12. Read EC2 from Go (3–5 h).** Use temporary credentials, limited IAM permissions and the AWS SDK for Go to inspect one tagged instance.
- [ ] **13. Connect the worker (6–9 h).** Link an owned VM record to an EC2 ID and region. Request a stop or start and record the state AWS reports.
- [ ] **14. Provision and remove (6–10 h).** Limit the lab to one instance, an approved image and size, and a single region. Make retries safe and verify disk cleanup.
- [ ] **15. Deploy and recover (8–12 h).** Recreate the demo environment with Terraform, run the Go service and PostgreSQL privately, and test worker recovery after interruption.
- [ ] **16. Demonstrate and tear down (3–5 h).** Document the architecture, logs, failure cases, cost checks and reproducible cleanup. Verify the end-to-end demo before claiming it on a CV.

### Milestone 11: observe one real EC2 instance

The [Go worker](internal/vm/worker.go) asks PostgreSQL to finish simulated transitions after at least eight seconds. How long does a real restart from the stopped state take? Use two browser tabs. The EC2 console sends the requests and [the watcher](scripts/watch-ec2.sh) asks AWS what happened. It never logs into the VM or changes resources.

#### 1. Prepare before launching

Check **Billing and Cost Management → Home** for an active **Free plan**, remaining credits and expiration. Both account plans can receive credits. Keep the Free plan for this exercise. If the plan is paid, expired or unclear, pause before launching. The [Free plan](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/free-tier-plans.html) ends after six months or when credits run out, whichever comes first. The instance and disk consume credits. Reserve time for cleanup in the same session.

Use a non-root session with the necessary EC2 and CloudShell permissions. In **Europe (Frankfurt)**, open [AWS CloudShell](https://eu-central-1.console.aws.amazon.com/cloudshell/home?region=eu-central-1). Its AWS CLI uses the signed-in session. No access keys go into the repository. Run this in the standard CloudShell environment before starting the VM.

```bash
git clone --depth 1 https://github.com/ashirzad313/Cloud-Resource.git
cd Cloud-Resource
cat scripts/watch-ec2.sh
```

If you already cloned the repo in CloudShell, use `cd ~/Cloud-Resource && git pull --ff-only` instead. Review the script. Its only AWS call is `ec2 describe-instances` for one ID.

#### 2. Launch one disposable machine

In another tab open [EC2 instances in Frankfurt](https://eu-central-1.console.aws.amazon.com/ec2/home?region=eu-central-1#Instances:), then choose **Launch instances**. Check [the launch settings](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/ec2-instance-launch-parameters.html) before submitting.

| Setting | Value and purpose |
|---|---|
| Name and count | `cloud-resource-lab-01`, exactly **1** |
| Amazon Machine Image (AMI) | Amazon Linux 2023, 64-bit x86. This is the operating system image. |
| Instance type | `t3.micro` sets the CPU and memory. Check that the type and image both say **Free tier eligible**. |
| Key pair | Proceed without a key pair for this disposable exercise. No SSH login is needed. |
| Network settings → Edit | Default VPC and a default subnet. Disable auto-assigned public IPv4 and leave IPv6 off. |
| Security group | Create `cloud-resource-lab-01-sg`. Remove all inbound rules, including the suggested SSH rule. |
| Storage | One 8 GiB gp3 root disk. Under Advanced, verify **Delete on termination** is **Yes**. |

If a required setting is unavailable, pause before launching. Otherwise launch once and copy the new instance ID. Under **Storage**, note its volume ID for cleanup. Note the new security group ID under **Security**. Keep these IDs private when sharing results.

#### 3. Observe the lifecycle

In CloudShell replace the example ID with the one you just created.

```bash
bash scripts/watch-ec2.sh eu-central-1 i-0123456789abcdef0
```

In EC2 select only the new instance. Once it is running, choose **Instance state → Stop instance**. Wait for `stopped`, then choose **Start instance**. Wait for `running`. Compare the instance ID and root volume ID before and after the stop. Complete step 4 immediately, even if the script fails.

The watcher prints UTC times only when the observed state changes. A typical sequence is `running → stopping → stopped → pending → running`. The initial launch can also show `pending`. Five-second polling can miss short states. EC2's `pending` after a start corresponds to the simulator's `starting`. The first launch goes straight toward running, while the simulator creates a stopped record. The time between observations estimates transition time. A running VM can still be starting its applications.

If the watcher fails, check the selected region, ID and permissions in the console. Newly created IDs can [take time to appear](https://docs.aws.amazon.com/ec2/latest/devguide/eventual-consistency.html). A failed lookup does not prove deletion. Avoid launching a second instance.

#### 4. Clean up and verify

- [ ] Match the name **and** instance ID. Choose **Instance state → Terminate (delete) instance** only for this disposable VM. This permanently deletes its root disk with the settings above. Stopping alone retains storage. Closing CloudShell or pressing Ctrl+C only ends observation.
- [ ] Confirm `terminated` in EC2. Expect `shutting-down → terminated` if both states were observed. The watcher exits on `terminated`. The console may still list the terminated instance for a while.
- [ ] In **Elastic Block Store → Volumes**, filter by the recorded volume ID and confirm it disappears. If the volume persists, inspect its attachments and identity before taking any action.
- [ ] In **Security Groups**, delete only the new lab group after confirming its ID and that it is unused. If AWS is detaching its network interface, wait and retry. Leave the default group and VPC alone.

See [EC2 instance states and billing](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/ec2-instance-lifecycle.html). Record the state timeline and cleanup result without account details. The lab remains unverified until the live run and cleanup are confirmed.
