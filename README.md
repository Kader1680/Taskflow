# TaskFlow

A realistic background job processing platform, built to run locally on Docker
Compose first and then serve as the base for a Kubernetes-focused,
incident-driven learning track.

## Architecture

```
                      ┌─────────────┐
                      │  Frontend   │  React + TS + Vite + Tailwind
                      │ (nginx :80) │  served as static files, reverse-proxies
                      └──────┬──────┘  /api/* to the API service
                             │
                      ┌──────▼──────┐
                      │  API (Go)   │  REST API, JWT auth, job CRUD,
                      │   :8080     │  stats, health/readiness probes
                      └───┬─────┬───┘
                          │     │
                 ┌────────▼┐   ┌▼─────────┐
                 │ Postgres │   │  Redis   │  job queue (simple list,
                 │  :5432   │   │  :6379   │  BLPOP/RPUSH)
                 └────▲─────┘   └─────▲────┘
                      │               │
                      │        ┌──────┴──────┐
                      └────────┤ Worker (Go) │  N concurrent loops,
                               │  (no port)   │  dequeue -> process -> write
                               └─────────────┘
```

Two Go services share nothing except the database and the queue:

- **API service** (`api/`) — a stateless REST API. Handles registration/login
  (JWT, locally-hashed passwords), job submission, job history, retry, stats,
  and worker-fleet visibility. Exposes `/healthz` (liveness) and `/readyz`
  (readiness, checks Postgres + Redis).
- **Worker service** (`worker/`) — a pool of goroutines that block on a Redis
  queue, claim a job in Postgres, run the matching processor
  (`image_resize` or `report_generate`), and write back the result with
  retry/backoff or dead-lettering on failure. Sends periodic heartbeats to a
  `workers` table.

### Why (almost) no external Go dependencies

This project was authored in a sandboxed environment with **no access to the
Go module proxy**, only to `pypi.org`/`npmjs.org`-style registries. So:

- JWT (`api/internal/auth/jwt.go`) and password hashing
  (`api/internal/auth/password.go`) are implemented directly on
  `crypto/hmac`, `crypto/sha256`, and `crypto/subtle` from the standard
  library, instead of `golang-jwt/jwt` or `golang.org/x/crypto/bcrypt`.
  **If you have normal internet access when you build this for real**,
  swapping in bcrypt/argon2 and a maintained JWT library is a reasonable
  and arguably preferable choice — this project's version is a deliberate,
  documented trade-off, not an oversight. It's also a nice side benefit for
  learning: you can actually read and audit every line of your own auth
  stack.
- Image resizing (`worker/internal/processor/image.go`) uses a hand-rolled
  nearest-neighbor resample over `image`/`image/png`/`image/jpeg`, instead
  of a library like `disintegration/imaging`.
- The only external Go modules used are `github.com/go-chi/chi/v5` (router),
  `github.com/jackc/pgx/v5` (Postgres driver), `github.com/redis/go-redis/v9`
  (Redis client), and `github.com/google/uuid`. You will need normal internet
  access to `go mod download` these — the Docker build stage does this for
  you automatically.

### A deliberate gap: no crash-recovery on the queue

`worker/internal/queue/queue.go` dequeues with a plain `BLPOP`. Once a job ID
is popped off Redis, Redis's part is done. If the worker process dies between
popping the ID and finishing its database update, the job is left in
whatever state it was last written to, with nothing watching it.

This is a real, common failure mode in queue-based systems — not a bug to be
embarrassed about. It's left as-is on purpose, because reasoning about it
(what state can a job get stuck in? how would you detect it? how would
Kubernetes restarting a crashed worker pod interact with this?) is the whole
point of one of the later incidents. Don't "fix" it before that incident
is assigned.

## Repository layout

```
taskflow/
├── api/                  Go API service
│   ├── cmd/api/          main.go (entrypoint, graceful shutdown)
│   └── internal/         config, db, auth, models, handlers, middleware, queue
├── worker/                Go worker service
│   ├── cmd/worker/        main.go
│   └── internal/          config, db, models, queue, processor, runner
├── frontend/              React + TypeScript + Vite + Tailwind dashboard
├── migrations/            SQL schema (001_init.sql)
├── tests/integration/      Shell-based smoke test and load test
├── docker-compose.yml
└── .env.example
```

## Local setup

**Prerequisites:** Docker and Docker Compose. (Go and Node are only needed
if you want to run services outside containers — see below.)

```bash
cp .env.example .env
docker compose up -d --build
```

This starts Postgres (with the schema in `migrations/` applied on first
boot), Redis, the API, one worker replica, and the frontend.

- Frontend: http://localhost:3000
- API directly: http://localhost:8080 (try `curl http://localhost:8080/healthz`)

Register an account in the UI, submit a `report_generate` or `image_resize`
job, and watch it move from `pending` → `processing` → `completed` in the
dashboard (it polls every few seconds).

To scale workers horizontally:

```bash
docker compose up -d --scale worker=3
```

### Running services outside Docker (optional)

Each service reads its config from environment variables — see
`api/.env.example` and `worker/.env.example`. With Postgres and Redis
reachable (e.g. `docker compose up -d postgres redis`):

```bash
# API
cd api && go mod tidy && go run ./cmd/api

# Worker (separate terminal)
cd worker && go mod tidy && go run ./cmd/worker

# Frontend (separate terminal)
cd frontend && npm install && npm run dev
```

## Running tests

```bash
# Go unit tests
cd api && go test ./...
cd worker && go test ./...

# End-to-end smoke test (requires the stack to be up)
docker compose up -d --build
./tests/integration/smoke_test.sh

# Basic load test
./tests/integration/load_test.sh 200 20   # 200 requests, concurrency 20
```

## API reference (summary)

| Method | Path                      | Auth | Description                          |
|--------|---------------------------|------|--------------------------------------|
| POST   | `/api/v1/auth/register`   | no   | Create an account, returns a JWT     |
| POST   | `/api/v1/auth/login`      | no   | Returns a JWT                        |
| POST   | `/api/v1/jobs`            | yes  | Submit a job                         |
| GET    | `/api/v1/jobs`            | yes  | List your jobs (`?status=`, `?limit=`, `?offset=`) |
| GET    | `/api/v1/jobs/{id}`       | yes  | Job detail + event history           |
| POST   | `/api/v1/jobs/{id}/retry` | yes  | Manually re-queue a failed job       |
| GET    | `/api/v1/stats`           | yes  | Dashboard aggregate stats            |
| GET    | `/api/v1/workers`         | yes  | Worker fleet / heartbeats            |
| GET    | `/healthz`                | no   | Liveness                             |
| GET    | `/readyz`                 | no   | Readiness (checks DB + Redis)        |

Job types and example payloads:

```jsonc
// report_generate
{ "type": "report_generate", "payload": { "title": "Weekly Sales", "rows": [{"label": "Mon", "value": 120}] } }

// image_resize
{ "type": "image_resize", "payload": { "image_base64": "<base64 PNG/JPEG>", "width": 200, "height": 200 } }
```

## What's next

Once you've confirmed the stack works end-to-end locally (register a user,
submit both job types, watch them complete, kill and restart the worker
container and see what happens to an in-flight job), you're ready for the
first production incident. That part of this learning track happens
conversationally, one incident at a time — this README only covers getting
the application itself running.
