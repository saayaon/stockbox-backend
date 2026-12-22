# stockbox-backend

REST API for Stockbox, a stock tracking app. Users sign in with a mobile number and a
password, record stock coming in and going out of storage boxes day by day, and see daily
and current stock summaries. Admins manage users, items, item types and the storage layout.

Go 1.24 · chi · pgx · PostgreSQL (Supabase) · Ed25519 JWT · argon2id

## Quick start

```bash
go mod tidy                      # resolves go.sum
cp .env.example .env             # fill in DB_USERNAME, DB_PASSWORD (never commit .env)
make keygen                      # paste the output into JWT_SIGNING_KEY in .env
make migrate                     # apply the migrations
make admin PHONE=98xxxxxxxx NAME="Owner"
make run                         # serve on :8080
```

`admin create` prints a temporary password. The admin signs in with it and must set a new
password before doing anything else. Every user created by an admin works the same way.

## Configuration

Settings live in `configs/config.yaml`; **credentials live only in the environment**.

Any value in the file can be overridden with an environment variable through
`${VAR:default}` placeholders (for example `DB_HOST`, `DB_PORT`, `PORT`, `LOG_LEVEL`).
`CONFIG_PATH` or `-config` selects another file.

### Credentials (environment only)

| Variable | Meaning |
|---|---|
| `DATABASE_URL` | complete `postgres://` URL. Optional; when set it replaces `database.host`, `port` and `name` |
| `DB_USERNAME` | database user. Required, and it overrides any user in `DATABASE_URL` |
| `DB_PASSWORD` | database password. Required, and it overrides any password in `DATABASE_URL` |
| `JWT_SIGNING_KEY` | base64 Ed25519 seed from `make keygen`. Required to serve requests |

Startup fails with a plain message when one is missing, so a half-configured deployment
never starts. A `.env` file in the repository root is read at startup for development;
variables already set in the environment always win, so production can use the environment
alone. `.env` is git-ignored; `.env.example` documents every variable.

### Supabase

Take the host, port and user from **Project Settings → Database → Connection string**.

| Connection | Port | `DB_QUERY_EXEC_MODE` |
|---|---|---|
| Direct, or session pooler | 5432 | `cache_statement` (default) |
| Transaction pooler | 6543 | `simple` (the pooler cannot keep prepared statements) |

`sslMode` defaults to `require`. Pooler user names look like `postgres.<project-ref>`.

### CORS

`cors.allowedOrigins` is empty by default, which turns CORS off. List the exact origins of
your web client to switch it on.

## Commands

```
api serve      run the API (applies migrations first when database.runMigrations is true)
api migrate    apply migrations and exit
api admin create -phone N -name NAME
api keygen     print a new Ed25519 signing key (base64)
```

`make build | run | migrate | admin | keygen | test | test-integration | fmt | vet | docker`,
or `./scripts/migrate.sh` to migrate without building first.

## API

All routes are under `/api/v1` and take and return JSON. Send
`Authorization: Bearer <access_token>`. Errors look like
`{"error":{"code":"INSUFFICIENT_STOCK","message":"…","details":{…}}}`.

| Area | Endpoints |
|---|---|
| Auth | `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`, `POST /auth/password`, `GET /me` |
| Catalogue | `GET /items` · admin: `POST /admin/items`, `PATCH /admin/items/{id}`, `POST /admin/items/{id}/types`, `PATCH /admin/item-types/{id}` |
| Storage | `GET /storage` · admin: `POST /admin/storage/columns`, `PATCH /admin/storage/columns/{id}`, `POST /admin/storage/columns/{id}/rows`, `PATCH /admin/storage/boxes/{id}` |
| Entries | `GET /entries`, `GET /entries/{id}`, `POST /entries`, `POST /entries/batch`, `PATCH /entries/{id}`, `DELETE /entries/{id}` |
| Summaries | `GET /summary/daily`, `GET /summary/day/{date}?group_by=item\|type\|box`, `GET /summary/current?group_by=item\|type\|box\|column`, `GET /summary/storage` |
| Admin | `GET/POST /admin/users`, `GET/PATCH /admin/users/{id}`, `POST /admin/users/{id}/reset-password`, `GET /admin/audit` |
| Health | `GET /healthz`, `GET /readyz` |

### Sign-in

1. `POST /auth/login {"phone","password","device_id"}`. If the password must be changed,
   the reply has `password_change_required: true` and a 10-minute `password_change_token`
   that only `POST /auth/password` accepts. Otherwise it has an access token (15 min) and
   a refresh token (30 days).
2. `POST /auth/refresh {"refresh_token"}` returns a new pair; the old refresh token stops
   working. Presenting a used refresh token again ends all of that user's sessions.
3. Five wrong passwords lock the account for 15 minutes (`423 ACCOUNT_LOCKED`). Sign-in
   and refresh are limited to 20 requests per minute per IP.

### Entry rules

- Each entry needs a `client_request_id` (a UUID the app generates). Sending the same
  request again returns the first entry (200) instead of adding a second one.
- Stock may not go below zero on any day: an OUT, or an edit or delete that would cause
  that, is rejected with `409 INSUFFICIENT_STOCK`.
- Users may date entries today or yesterday, and may edit or delete only their own
  entries on the day they made them. Admins may do anything.
- `POST /entries/batch` takes up to 100 entries; either all are saved or none.

## Layout

```
cmd/api/                       entry point and CLI
configs/config.yaml            settings (no credentials)
deployments/Dockerfile         container image
scripts/migrate.sh             migration helper
migrations/                    SQL migrations, embedded in the binary
internal/
  config/                      configuration and environment loading
  domain/                      entities, the principal, and the typed API errors
  modules/<module>/            auth, user, catalogue, storage, entry, summary, audit
      handler.go               HTTP: decode, call the service, encode
      routes.go                the module's route table
      service.go               the rules and the transaction boundary
      repository.go            the storage port the service depends on
      model.go                 request and response bodies
  repository/postgres/          the PostgreSQL implementation of every port
  middleware/                  request id, access log, recovery, CORS, body limit,
                               security headers, rate limit, authentication
  platform/                    database (pool, transactions, migrations), httpx,
                               logger, cache, security
  server/                      router.go (routes) and server.go (wiring and lifecycle)
pkg/                           reusable, project-independent: civil (dates), paging, phone
tests/integration/             end-to-end tests against a disposable database
```

Dependencies point one way: `domain` imports nothing of the project, modules import
`domain`, and `server` is the only place that knows every module. A module declares the
repository interface it needs and `internal/repository/postgres` implements it, so
services can be tested without a database. Handlers decode and encode only; services hold
the rules and the transaction boundary; repositories hold the SQL.

## Tests

```bash
make test
STOCKBOX_TEST_DATABASE_URL=postgres://user:pass@localhost:5432/stockbox_test?sslmode=disable make test-integration
```

The integration test drops every table in the database it is given, so point it at a
throwaway database, never at Supabase production. It runs the whole API end to end in
both query modes, including 20 concurrent withdrawals against limited stock.

## Notes

- The login rate limit and the 60-second account-status cache are in memory, per
  instance. With several instances, each enforces its own limit.
- Disabling a user, changing their role or resetting their password ends their sessions
  at once on the instance that made the change, and within 60 seconds on others.
