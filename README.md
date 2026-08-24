# Youth Football Pathway

Youth Football Pathway is a production-style Go backend for coordinating youth football development across training centers. It keeps education reviews, training, competition participation, discipline decisions, and operational audit evidence in one transactional system.

## Business workflows

The athlete pathway starts with registration and a term education review. A director approves education compliance before activating the athlete. Coaches publish age-specific training plans, allocate eligible athletes under a capacity constraint, and complete sessions with attendance and notification records.

The competition pathway lets a director create and open an event, register a center with an idempotency key, and lock or complete the event through an explicit state machine. Discipline officers can open a case that suspends an athlete and freezes the related registration in one transaction. A cleared case restores the affected eligibility and registration consistently.

## Architecture

- `cmd/server`: HTTP lifecycle, graceful shutdown, dependency wiring
- `internal/domain`: entities, state machines, validation, and stable errors
- `internal/service`: role-aware application workflows
- `internal/repository`: persistence contract
- `internal/storage/sqlite`: embedded versioned migrations and real SQL transactions
- `internal/httpapi`: typed JSON endpoints and stable error responses
- `internal/middleware`: request IDs, authentication, recovery, and access logs
- `internal/worker`: durable outbox leasing, retries, cancellation, and recovery
- `internal/auth`: password hashing and revocable opaque sessions

SQLite runs with foreign keys, WAL, and a busy timeout. Migrations are embedded into the server binary and recorded in `schema_migrations`. All timestamps are stored as UTC RFC3339 values; centers retain their named business timezone. Closing and reopening the database preserves domain state, sessions, audit records, and pending worker jobs.

## Run locally

Go 1.25 or newer is required.

```bash
cp .env.example .env
mkdir -p data
APP_DATABASE_PATH=./data/pathway.db go run ./cmd/server
```

The first start creates a Beijing center and a director account using `APP_BOOTSTRAP_EMAIL` and `APP_BOOTSTRAP_PASSWORD`. Change the bootstrap password in every non-development environment. The operation is idempotent and never overwrites an existing password.

```bash
curl -s http://127.0.0.1:8080/healthz
curl -s http://127.0.0.1:8080/readyz
curl -s -X POST http://127.0.0.1:8080/v1/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"director@example.test","password":"change-me-now"}'
```

Use the returned bearer token for protected routes. Directors create coaches and discipline officers through `POST /v1/users`. Logout revokes the current server-side session immediately, and expired sessions are rejected even before cleanup removes them from the active set.

## HTTP endpoints

- `GET /healthz`, `GET /readyz`
- `POST /v1/login`, `POST /v1/logout`, `POST /v1/users`
- `GET|POST /v1/athletes`, `GET /v1/athletes/{id}`
- `POST /v1/athletes/{id}/education-reviews`
- `POST /v1/athletes/{id}/transitions`
- `POST /v1/training-plans`, `GET /v1/training-plans/{id}`
- `POST /v1/training-plans/{id}/transitions|assignments`
- `POST /v1/competitions`, `GET /v1/competitions/{id}`
- `POST /v1/competitions/{id}/transitions|registrations`
- `POST /v1/discipline-cases`, `GET /v1/discipline-cases/{id}`
- `POST /v1/discipline-cases/{id}/transitions`
- `GET /v1/audit-events`

Every error response has a stable code, readable message, and request ID. Clients may supply `X-Request-ID`; otherwise the server generates one. Mutating competition registrations require an idempotency key in the JSON body.

## Verification

```bash
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build ./...
docker build --platform linux/amd64 -t youth-football-pathway:amd64 .
docker build --platform linux/arm64 -t youth-football-pathway:arm64 .
```

The test suite uses temporary real SQLite databases. It covers migrations, transactions, rollback, state transitions, authorization, session revocation and expiry, pagination, capacity conflicts, optimistic concurrency, outbox retry/cancellation, restart recovery, and HTTP contracts without online services.
