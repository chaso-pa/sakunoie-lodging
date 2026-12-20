# Saku no Ie API (backend)

Go API (Gin + Huma v2) for the Saku no Ie guest-registration system. Prisma 7 owns the MariaDB
schema and migrations (there is no Prisma Client). The Go code uses GORM for CRUD only, with no
AutoMigrate. The implementation contract is the repository-root `CLAUDE.md`, and its §13 records
the decisions.

## Prerequisites

- Go 1.26
- Node.js 24 and npm (Prisma CLI only)
- Docker with Compose v2 (throwaway MariaDB for tests, E2E and migration authoring)
- `mysql` client (used by the scripts)
- Firebase CLI and Java for the Auth Emulator (admin endpoints in dev and test)

```bash
npm ci
go build ./...
```

## Databases: what may run where

| Server | Databases | Allowed |
|---|---|---|
| Shared dev server `192.168.3.100:23306` (many unrelated projects; user `dev` has global privileges) | **only `lodging-master-dev`** | `npm run db:deploy:dev` (`CREATE DATABASE IF NOT EXISTS` + `prisma migrate deploy` + seed), `npx prisma migrate status`, the dev server, `cmd/admin-grant` |
| Compose MariaDB `127.0.0.1:33306` (`compose.test.yaml`, tmpfs, root password `test`) | `lodging_test`, `lodging_e2e`, `lodging_migrate` | everything, including `migrate dev`/`diff`/`reset`, drops and truncates |

These rules are enforced by guards:

- `scripts/assert-safe-db.sh`, which every DB script sources, allows destructive operations only on
  compose and additive ones only on compose or exactly `lodging-master-dev`.
- `internal/testutil` panics unless `TEST_DATABASE_URL` is compose `lodging_test`/`lodging_e2e`.
- `cmd/admin-grant` applies the same target rules.

Scripts pass DB passwords through `--defaults-extra-file` or the environment, never on a command line.

## Environment

**`cmd/server` and `cmd/admin-grant` load `./.env` at startup** (godotenv), so run them from
`backend/`. Variables that are already set always win: an inline value, an `export`, systemd
`EnvironmentFile` or Docker env overrides the file. A missing `.env` is fine (production can
inject the environment instead). `SKIP_DOTENV=1` turns loading off; the E2E stack sets it so the
shared-dev values never reach a test run. Values are never logged; the server logs one line when
the file was loaded. Prisma (`prisma.config.ts`) and `scripts/db-deploy-dev.sh` read `.env` too.

```bash
go run ./cmd/server           # picks up ./.env
```

`.env.example` lists every variable with placeholders. `.env.test.example` lists the committed
throwaway compose URLs.

| Variable | Required | Purpose |
|---|---|---|
| `APP_ENV` | yes, no default | `development`, `test` or `production`. Anything else makes the server refuse to start. `/docs`, `/openapi.*` and `/schemas/*` are served only outside production. |
| `GORM_DATABASE_URL` | yes | go-sql-driver DSN. `loc` and `time_zone` are forced to UTC in code (see below). |
| `DATABASE_URL` | Prisma | Prisma URL. In `.env` it is the shared `lodging-master-dev` (`npm run db:migrate`, deploy, status, seed). |
| `TEST_DATABASE_URL` | integration tests | compose `lodging_test` (or `lodging_e2e`). Without it, the integration tests skip. |
| `PORT` | no (8080) | listen port |
| `BIND_ADDR` | no (`127.0.0.1` in production, every interface otherwise) | listen IP (an IP literal: `127.0.0.1`, `::1`, `0.0.0.0`). Production listens on loopback, so only cloudflared on the same host can reach Go (see [Cloudflare Tunnel deployment](#cloudflare-tunnel-deployment)). |
| `TRUSTED_PROXIES` | no (`127.0.0.1,::1`) | peers whose `CLIENT_IP_HEADER` is trusted as the client IP. List only the hop that connects to Go (cloudflared). |
| `CLIENT_IP_HEADER` | production: **yes**; otherwise no (`X-Real-IP`) | the **one** header read from a `TRUSTED_PROXIES` peer. Production behind Cloudflare: `CF-Connecting-IP`. A single header-name token; `X-Forwarded-For` and `Forwarded` are refused at startup, and XFF is never read. |
| `CORS_ALLOWED_ORIGINS` | **production** | comma-separated exact origins allowed to call the API from a browser, e.g. `https://sakunoie.example`. Lower-case `scheme://host[:port]` with no path, trailing slash or default port; `*` and `null` are refused. Empty disables CORS (same origin only). See [CORS](#cors). |
| `PASSPORT_ENC_KEYS` | yes | `1:<base64 32 bytes>[,2:<…>]`, AES-256-GCM keys by ID |
| `PASSPORT_ENC_ACTIVE_KEY_ID` | yes | the key ID used for new encryptions |
| `IDEMPOTENCY_HMAC_KEY` | yes | base64 of 32 bytes (HMAC of create request bodies) |
| `FIREBASE_PROJECT_ID` | yes | ID-token audience, e.g. `demo-sakunoie` with the emulator |
| `FIREBASE_AUTH_EMULATOR_HOST` | dev/test only | e.g. `127.0.0.1:9099`. It disables signature checks, so the server refuses it with `APP_ENV=production` or a project ID that does not start with `demo-`. |
| `RATE_LIMIT_CREATE_PER_MIN`, `RATE_LIMIT_MANAGE_PER_MIN`, `RATE_LIMIT_SURVEY_PER_MIN`, `RATE_LIMIT_UPLOAD_PER_MIN` | no (10/60/10/10) | per-IP limits (upload = passport photos). The E2E stack uses 1000. |
| `SURVEY_MIN_RESPONSES` | no (5) | small-cell threshold of the survey summary |
| `IMAGE_GATEWAY_URL` | no (all four or none) | **internal** origin of [image-post-gateway](../docs/image-post-gateway.md), e.g. `http://192.168.3.101:8090`; the API relays passport photos to `<origin>/v1/uploads`. Only the API may reach it (no public hostname). All four `IMAGE_GATEWAY_*` variables unset = the feature is off (the upload endpoint answers 404); a partial set is refused at startup. |
| `IMAGE_GATEWAY_TICKET_SIGNING_KEY` | with the gateway | Ed25519 private key (base64 of the 32-byte seed, as printed by the gateway's `go run ./cmd/keygen`) that signs upload tickets. Its public key goes into the gateway's `clients.yaml` under client `sakunoie`. Secret. |
| `IMAGE_GATEWAY_TICKET_KEY_ID` | with the gateway | the `kid` of that key in `clients.yaml` (`[A-Za-z0-9._-]{1,64}`) |
| `IMAGE_GATEWAY_RECEIPT_PUBLIC_KEYS` | with the gateway | `kid:base64,…`: the gateway's receipt public key(s) by `GATEWAY_RECEIPT_KEY_ID`; several during rotation |
| `IMAGE_GATEWAY_CLIENT_ID`, `IMAGE_GATEWAY_AUDIENCE` | no (`sakunoie`, `image-post-gateway`) | ticket `iss` / receipt `aud`, and ticket `aud` (the gateway's `GATEWAY_AUDIENCE`) |

### Cloudflare Tunnel deployment

Production topology: browser → Cloudflare → Cloudflare Tunnel (`cloudflared`) → Next and Go, each on
its own hostname. The browser calls the API origin directly (cross-origin; root `CLAUDE.md` §13
"Decision B revised"). Neither server has a public port.

| Hostname | cloudflared service | Process |
|---|---|---|
| `sakunoie.example` | `http://127.0.0.1:3000` | Next standalone (`HOSTNAME=127.0.0.1 PORT=3000`) |
| `api.sakunoie.example` | `http://127.0.0.1:8080` | Go API (`BIND_ADDR=127.0.0.1 PORT=8080`) |

`cloudflared` ingress (`/etc/cloudflared/config.yml`):

```yaml
tunnel: <tunnel-id>
credentials-file: /etc/cloudflared/<tunnel-id>.json
ingress:
  - hostname: sakunoie.example
    service: http://127.0.0.1:3000
  - hostname: api.sakunoie.example
    service: http://127.0.0.1:8080
  - service: http_status:404
```

Go environment for this layout:

```bash
APP_ENV=production
BIND_ADDR=127.0.0.1                         # the production default; loopback only
PORT=8080
TRUSTED_PROXIES=127.0.0.1,::1               # cloudflared on the same host
CLIENT_IP_HEADER=CF-Connecting-IP
CORS_ALLOWED_ORIGINS=https://sakunoie.example
```

- **Bind both servers to loopback.** Go defaults to `127.0.0.1` in production (`BIND_ADDR`); run Next
  with `HOSTNAME=127.0.0.1`. If cloudflared runs in Docker, bind to the Docker bridge address (or
  `0.0.0.0` with a firewall) and set `TRUSTED_PROXIES` to the cloudflared container IP or subnet only.
- **Client IP.** Cloudflare sets `CF-Connecting-IP` to the visitor address and overwrites a
  client-supplied value. Go reads only that header, and only from a `TRUSTED_PROXIES` peer;
  `X-Forwarded-For` is never read. With `TRUSTED_PROXIES` wrong, every client either shares one
  bucket (cloudflared not trusted) or can choose its key (a client-reachable range trusted).
- **Warning: no other path to the origin.** `CF-Connecting-IP` is trustworthy only because the sole
  route to Go is the tunnel. Anything else that can reach the API port, such as a public listener,
  a port forward, another reverse proxy or a second tunnel without Cloudflare in front, lets a client
  send its own `CF-Connecting-IP` and pick its rate-limit bucket. Keep Go on loopback and do not add
  a hop to `TRUSTED_PROXIES` that is not cloudflared.
- **TLS and HSTS live at Cloudflare.** Turn on "Always Use HTTPS" and HSTS (SSL/TLS → Edge
  Certificates) for both hostnames. Go does not send HSTS. It sends
  `X-Content-Type-Options: nosniff` on every response (`middlewares.SecurityHeaders`).
- **Docs stay off.** `/docs`, `/openapi.*` and `/schemas/*` are not registered with
  `APP_ENV=production` (`TestDocsGating`), so the API hostname does not serve them.
- Build Next with `NEXT_PUBLIC_API_BASE_URL=https://api.sakunoie.example` (`../frontend/README.md`).
  Production does not use the Next rewrite.
- The limiter keeps at most 100,000 buckets in memory; past that it drops expired and then
  arbitrary buckets down to 90% and logs one WARN. It is per process (one API instance).

For local development without Cloudflare, the defaults (`CLIENT_IP_HEADER=X-Real-IP`,
`TRUSTED_PROXIES=127.0.0.1,::1`) apply. Behind the dev rewrite, every client shares one bucket unless
a proxy sets `X-Real-IP`.

### CORS

`middlewares.CORS` runs in the Gin chain before the rate limiter, admin auth and Huma.

- An `Origin` that exactly matches an entry of `CORS_ALLOWED_ORIGINS` gets
  `Access-Control-Allow-Origin: <origin>` and
  `Access-Control-Expose-Headers: ETag, X-Request-ID, Retry-After, Content-Disposition` on every
  response, including 4xx/5xx error envelopes, so the browser can read the error code.
  `Content-Disposition` is exposed for the admin CSV filename. Every response has `Vary: Origin`.
- `Access-Control-Allow-Credentials` is never sent: the app uses `Authorization: Bearer`, not cookies.
- A preflight (`OPTIONS` with `Access-Control-Request-Method`) is answered **204** right away and is
  never counted by the rate limiter. For an allowed origin it carries
  `Access-Control-Allow-Methods: GET, POST, PATCH, OPTIONS`,
  `Access-Control-Allow-Headers: Authorization, Content-Type, Idempotency-Key, If-Match, X-Request-ID`
  and `Access-Control-Max-Age: 600`.
- A disallowed origin gets the same plain **204** for a preflight, and normal responses for other
  requests, but no `Access-Control-*` header, so the browser blocks the call. A 204 was chosen over a
  403 so that the response does not reveal whether an origin is on the list.
- With `CORS_ALLOWED_ORIGINS` empty (development and tests by default), no CORS header is sent and
  preflights fall through to the 404 envelope.

### Generating keys

```bash
openssl rand -base64 32     # one key; e.g. PASSPORT_ENC_KEYS="1:<output>", IDEMPOTENCY_HMAC_KEY="<output>"
```

Keep production keys in a secret store, never in Git. Each key must decode to exactly 32 bytes.
To rotate the passport key, add `2:<new>` and set `PASSPORT_ENC_ACTIVE_KEY_ID=2`. Keep `1:` until a
re-encryption job exists (follow-up), because old rows still need it.

### Expected startup WARN

```
{"level":"WARN","msg":"db: loc overridden to UTC per contract §2"}
```

This is expected. The DSN in `.env` keeps `loc=Local` (and the compose DSNs have no `time_zone`),
but `internal/database` forces `loc=UTC` and session `time_zone='+00:00'`, so `DATETIME(6)` always
holds UTC. The WARN appears whenever the DSN lacks `loc=UTC` or `time_zone='+00:00'`. It never
contains the DSN.

## Running

```bash
go run ./cmd/server        # loads ./.env; :8080; GET /health (liveness), GET /ready (DB ping)
```

For the admin endpoints in dev, start the Auth Emulator from `../frontend`:

```bash
(cd ../frontend && firebase emulators:start --only auth --project demo-sakunoie)   # :9099
```

## Database workflow

### Shared dev DB (`lodging-master-dev`)

```bash
npm run db:deploy:dev        # reads .env; asserts the target is exactly lodging-master-dev
npx prisma migrate status    # "Database schema is up to date!"
```

### Compose test DB

```bash
docker compose -f compose.test.yaml up -d --wait          # MariaDB 11.1.2 on 127.0.0.1:33306 (tmpfs)
bash scripts/db-reset-test.sh lodging_test                # drop/create + migrate deploy + seed
# ... tests ...
docker compose -f compose.test.yaml down -v
```

`TEST_DB_PORT` changes the host port. The compose file and every guard read it.

### Authoring a migration

Edit `prisma/schema.prisma`, then in an interactive shell:

```bash
npm run db:migrate -- --name <name>   # creates the migration and applies it to .env's lodging-master-dev
```

Prisma creates a temporary shadow database on the same server and drops it afterwards (no
`SHADOW_DATABASE_URL`; the DB user needs CREATE/DROP).

CHECK constraints live in hand-written migrations created with `migrate dev --create-only`
(`*_add_check_constraints`, `*_add_invitation_check_constraints`), because Prisma cannot express
them. They are the only sanctioned hand edits. The facility seed is `prisma/seed.sql`
(`npm run db:seed`). It is insert-only and idempotent.

## Admin access (Firebase + `cmd/admin-grant`)

The admin API (`/api/v1/admin/*`) verifies Firebase ID tokens with firebase-admin-go
`VerifyIDToken` and authorizes every request against `admin_users` + `admin_facility_access`.
The MVP has only the `owner` role.

- **No credentials are needed.** The app uses `option.WithoutAuthentication()`, and verification uses
  Google's public certificates, so production needs only `FIREBASE_PROJECT_ID` (Phase 4 spike in
  `CLAUDE.md` §13).
- There is no auto-provisioning. A Firebase user can use the console only after an owner grant:

```bash
# Compose (tests / E2E): the DSN goes in the environment.
GORM_DATABASE_URL='root:test@tcp(127.0.0.1:33306)/lodging_e2e?parseTime=True' \
  go run ./cmd/admin-grant --uid <firebase uid> --facility saku-no-ie
```

### Granting yourself on `lodging-master-dev`

1. Start the Auth Emulator (above) and the frontend with
   `NEXT_PUBLIC_FIREBASE_AUTH_EMULATOR_HOST=127.0.0.1:9099`.
2. Create your user, either through the emulator REST API or by signing in once on `/admin/login`
   after creating the account:
   ```bash
   curl -s -XPOST 'http://127.0.0.1:9099/identitytoolkit.googleapis.com/v1/accounts:signUp?key=demo' \
     -H 'content-type: application/json' --data @signup.json   # {"email":"…","password":"…"} in a file, not argv
   ```
   The response's `localId` is the uid. Delete `signup.json` afterwards.
3. Grant. The DSN comes from `GORM_DATABASE_URL` in `./.env`, so it is never typed:
   ```bash
   go run ./cmd/admin-grant --uid <localId> --facility saku-no-ie
   ```
   It refuses every target except compose `lodging_test`/`lodging_e2e` and
   `192.168.3.100:23306/lodging-master-dev`, and it never prints the DSN. It is idempotent.

Emulator accounts disappear when the emulator stops unless you run it with
`--import <dir> --export-on-exit`. A new account has a new uid, so you must grant it again. With a
real Firebase project, the uid is shown in the Firebase console under Authentication → Users.

## Registration invitations (host)

Guests can register only with a per-booking invitation (root `CLAUDE.md` §13, "Invitation-gated
registration", 2026-11-15). The host issues one per booking and sends the URL in the Airbnb message:

1. In the admin console, open **招待リンク** (`/admin/invitations`), enter the booking's check-in and
   check-out dates (optionally the booking code and a note such as the guest's name; the guest never
   sees either), and press **招待リンクを作成**. This calls `POST /api/v1/admin/invitations`.
2. The dialog shows the URL `<web origin>/<locale>/stays/<facility>/registration#invite=<token>` once,
   with a language selector and a copy button. Paste it into the Airbnb message. The server stores
   only the token's SHA-256, so the URL cannot be shown again; if it is lost, revoke the invitation and
   create a new one.
3. The guest opens it, sees the dates read-only, and registers once. The invitation is then **used**;
   the guest corrects details with the edit link from the completion page. It expires at the end of the
   check-out day in the facility's time zone.
4. The list (`GET /api/v1/admin/invitations?facility_id=&status=`) shows each invitation as active, used,
   expired or revoked. **取り消す** (`POST /api/v1/admin/invitations/{public_id}/revoke`) stops an unused
   invitation; a used one cannot be revoked. Issue and revoke write audit rows without the token.

API side: `GET /api/v1/invitations/current` (Bearer = invitation) returns the facility code, dates and
expiry for the wizard; `POST /api/v1/guest-registrations` requires the invitation as
`Authorization: Bearer` and rejects other dates with 422 `invitation_dates_mismatch`. Error codes:
`invitation_required` 401, `invitation_invalid` 401 (also revoked), `invitation_expired` 410,
`invitation_used` 409.

## Testing

```bash
go vet ./...
APP_ENV=test go test ./...                 # unit tests; DB and emulator tests skip with a message
```

Full run. The compose DB and the Auth Emulator must be up. Use `-p 1`, because DB tests truncate
tables:

```bash
docker compose -f compose.test.yaml up -d --wait && bash scripts/db-reset-test.sh lodging_test
(cd ../frontend && firebase emulators:start --only auth --project demo-sakunoie) &
APP_ENV=test FIREBASE_AUTH_EMULATOR_HOST=127.0.0.1:9099 FIREBASE_PROJECT_ID=demo-sakunoie \
TEST_DATABASE_URL='root:test@tcp(127.0.0.1:33306)/lodging_test?parseTime=True' \
  go test -p 1 -count=1 -race ./...
```

The only allowed skip is the forged-signature test, and only when Google's certificate endpoint is
unreachable (offline).

## OpenAPI

`api/openapi.yaml` (OpenAPI 3.1) is generated from the Huma operations and committed:

```bash
go run ./cmd/openapi && git diff --exit-code api/openapi.yaml   # api/openapi_test.go checks drift in go test
npx --yes @redocly/cli lint api/openapi.yaml                     # one-off lint (only the info-license warning remains)
```

Errors use one envelope, `{code, message, details[{location, message}], request_id}`. It never
echoes input values.

## Project structure

```
api/                 openapi.yaml + drift test
cmd/server           API server
cmd/openapi          spec exporter
cmd/admin-grant      owner grant (guarded targets)
internal/config      env loading and startup refusals
internal/database    GORM open, UTC enforcement
internal/entities    GORM table structs
internal/models      Huma request/response DTOs, error envelope
internal/handlers    parse → service → map
internal/routes      operation registration (/api/v1)
internal/middlewares request ID, logging, rate limit, edit-token and admin auth
internal/services    business logic and transactions
internal/testutil    compose-only DB helpers for integration tests
internal/utils       crypto, CSV safety, masking, local time
prisma/              schema, migrations, seed.sql
scripts/             assert-safe-db.sh, db-reset-test.sh, db-deploy-dev.sh
```
