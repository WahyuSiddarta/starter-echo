# starter-echo

A minimal HTTP service using Go 1.27 or newer and Echo v5.

It is a JSON API server that already handles the parts every production service needs and nobody wants to rebuild: configuration, structured logging, graceful shutdown, health checks, error responses, request validation, rate limiting, panic alerts, and optional email-and-password authentication on PostgreSQL. You add your own endpoints on top; the rest is wired, tested, and documented below.

## Contents

- [What you get](#what-you-get)
- [How it fits together](#how-it-fits-together)
- [Quick start](#quick-start)
- [Add a feature](#add-a-feature)
- [Run in production](#run-in-production)
- Reference: [Layout](#layout), [Configuration](#configuration), [API responses](#api-responses), [Validate JSON requests](#validate-json-requests), [PostgreSQL authentication](#postgresql-authentication), [Idempotent requests](#idempotent-requests), [Rate limiting](#rate-limiting), [Background jobs](#background-jobs), [Send Telegram messages](#send-telegram-messages), [Request panic recovery](#request-panic-recovery), [Proxies and browsers](#proxies-and-browsers), [Health and readiness](#health-and-readiness), [Logging](#logging)

## What you get

- **One response shape.** Every response, success or error, is `{"status": ..., "data": ..., "message": ...}`. Handlers return errors and one central handler writes them, so clients never see a stack trace or a raw library message.
- **Typed, validated input.** Request bodies decode into Go structs and are checked with `validate` tags. Failures come back as HTTP 422 with a stable code per field, such as `MIN_LENGTH` with `min: 15`, that a client can translate.
- **Configuration that fails fast.** All settings come from environment variables, are read once at startup, and are validated before anything starts. A typo stops the process with a clear message instead of failing on the first request.
- **Logs you can search.** JSON logs on stdout with a request ID and route on every line. Sensitive query values are redacted, and info logs can be sampled to keep volume down while errors are always kept.
- **Safe shutdown.** On `SIGTERM` the service reports itself not ready, lets in-flight requests and background jobs finish, then exits. Deploys do not cut requests off.
- **Panic alerts.** A panic in a handler becomes an HTTP 500 for that request only, is logged with its stack, and is sent to Telegram.
- **Authentication, when you want it.** Register, login, token refresh, logout, and "who am I", with Argon2id password hashing and short-lived JWT access tokens.
- **Protection against retries and floods.** Idempotency keys make a retried "create order" run once, and per-IP, per-user, and per-email rate limits slow abuse down.

## How it fits together

### Startup

`main.go` runs once, top to bottom:

1. **Load configuration** (`internal/config`). Read the environment, apply defaults, validate everything. Stop here on any error.
2. **Open connections** (`internal/database`). The PostgreSQL pool if `DATABASE_URL` is set, Redis clients if `REDIS_URL` is set.
3. **Build shared services.** The models that hold every query (`internal/model`), the background job runner, the Telegram sender, the rate limiter, and the idempotency store.
4. **Build the controller and router.** One controller holds all handlers; the router attaches middleware and registers routes.
5. **Serve** (`server.go`) until a shutdown signal, then drain and close everything in reverse order.

Each piece receives what it needs through its constructor. Nothing reads environment variables or global state after startup, which is why every part can be tested on its own.

### A request

```text
client
  │
  ▼
request ID ─► panic recovery ─► request log ─► CORS (if configured) ─► security headers ─► 5 MiB body limit ─► 60 s timeout
  │
  ▼
route middleware (per route): rate limit, RequireJWT, idempotency
  │
  ▼
controller handler ─► model (PostgreSQL / Redis)
  │
  ▼
JSON response, or an error turned into the standard error response
```

A handler's job is small: bind and validate the input, run the business rules, call model methods for storage, and return either a response or an error. Logging, error formatting, panics, limits, and timeouts are handled around it.

### What PostgreSQL and Redis turn on

Both are optional. The service runs with neither, and each one you add turns on more:

| Feature | Neither | With PostgreSQL | With PostgreSQL and Redis |
| --- | --- | --- | --- |
| Health, readiness, your own endpoints | yes | yes | yes |
| Authentication (also needs `JWT_SECRET` and `PASSWORD_PEPPER`) | off | on | on |
| Refresh token blacklist (logout) | off | `refresh_token_blacklist` table | Redis database 0 |
| Idempotency keys | off | `idempotency_keys` table | Redis database 1 |
| Rate limits | process memory | process memory | process memory |
| `GET /ready` checks | nothing | PostgreSQL | PostgreSQL and Redis |

Telegram is always required, because panic alerts go there.

Rate limits are kept in each instance's memory, so with several instances behind a load balancer each one has its own budget. Everything else that must agree across instances, such as idempotency locks and the blacklist, lives in PostgreSQL or Redis.

## Quick start

You need Go 1.27 or newer, [Air](https://github.com/air-verse/air) for live reload, and a Telegram bot token with a chat to send alerts to (create a bot with [@BotFather](https://t.me/BotFather)).

1. Create your local settings and fill in the Telegram values:

   ```sh
   cp .env.example .env
   # edit .env: TELEGRAM_BOT_TOKEN=... and TELEGRAM_CHAT_ID=...
   ```

2. Start the server from the repository root:

   ```sh
   air
   ```

   If Air is missing, install it with `go install github.com/air-verse/air@v1.67.4` and make sure your Go binary directory is on `PATH`. Air loads `.env` and restarts the service when Go source, `go.mod`, `go.sum`, or `.env` changes. Settings exported in your shell take precedence. Press `Ctrl+C` to stop.

3. In another terminal, check it:

   ```sh
   curl -i http://localhost:8080/health
   ```

   Expect HTTP 200 with `{"status":"OK","data":{"status":"ok"}}`. If you changed `PORT`, use that port.

### Turn on authentication

1. In `.env`, set `DATABASE_URL` to a PostgreSQL database, `DB_MAX_CONNS` to a pool size such as `10`, and uncomment `JWT_SECRET` and `PASSWORD_PEPPER`. Generate each secret separately with `openssl rand -hex 32`.
2. Create the tables:

   ```sh
   export DATABASE_URL=postgres://user:password@localhost:5432/yourdb
   go run ./cmd/migrate up
   ```

3. Air restarts on the `.env` change. Try the flow:

   ```sh
   curl -s localhost:8080/auth/register -H 'Content-Type: application/json' \
     -d '{"email":"me@example.com","password":"a long enough passphrase"}'

   curl -s localhost:8080/auth/login -H 'Content-Type: application/json' \
     -d '{"email":"me@example.com","password":"a long enough passphrase"}'
   # copy data.access_token from the response

   curl -s localhost:8080/auth/me -H 'Authorization: Bearer <access_token>'
   ```

Optionally set `REDIS_URL` to move the blacklist and idempotency data to Redis.

## Add a feature

A typical endpoint, such as "create an order", touches each layer once:

1. **Schema.** Add the next numbered file in `migrations/versions/`, such as `0005_create_orders.sql`, and run `go run ./cmd/migrate up`. Never edit a migration that has already been applied.
2. **Model.** In `internal/model/orders.go`, define the `Order` type, register its table on `model.DB`, and add query methods on `*model.Models`, such as `CreateOrder`. All SQL and Redis access lives here.
3. **Controller.** In `internal/controller/orders.go`, define the request type with `json` and `validate` tags and a handler method on `*Controller`. Read the body with `bindJSON`, apply business rules, call the model, and return `c.JSON(...)` or an error.
4. **Route.** Register the handler in `internal/router`, with the middleware it needs: `middleware.RequireJWT(tokens)` for signed-in users, a rate limit, and `idempotency.Require()` if a retry must not create a second order.
5. **Settings.** If the feature needs configuration, add it to `internal/config`, validate it there, add the key to `.env.example`, and pass the value in through `main.go`.
6. **Tests.** Route tests run the real router and models against a mocked SQL connection; see `internal/router/auth_test.go` for the pattern.

## Run in production

Build and run the Go binary directly.

```sh
mkdir -p bin
go build -o ./bin/server .
./bin/server
```

Provide configuration through the process environment. On `SIGINT` or `SIGTERM`, shutdown runs in two steps:

1. `GET /ready` starts returning HTTP 503 while the app keeps serving for `SHUTDOWN_DELAY`, so load balancers and Kubernetes stop sending it new requests before the listener closes.
2. The app stops accepting HTTP connections, Telegram messages, and background jobs. Active requests and jobs share the `SHUTDOWN_TIMEOUT` drain deadline. At the deadline, the app closes remaining connections and cancels the job context.

Give the process more than `SHUTDOWN_DELAY` plus `SHUTDOWN_TIMEOUT` before forcing it to exit; in Kubernetes, set `terminationGracePeriodSeconds` above that sum. A second signal during shutdown stops the process at once. Air is for local development and allows up to 12 seconds for shutdown on macOS and Linux, so keep `SHUTDOWN_DELAY=0s` locally.

## Start a new repository

From this repository, run the script with the new directory and the new Go module path.

```sh
scripts/new-service.sh ../billing github.com/your-org/billing
```

The script copies the starter's files, including uncommitted changes but not ignored files such as `.env`. In the copy, it:

- sets the module path and rewrites imports,
- names the binary, README title, and JWT issuer and audience after the last part of the module path (`billing`),
- writes a new `.env` with fresh `JWT_SECRET` and `PASSWORD_PEPPER` values, with auth commented out until you set `DATABASE_URL` and `DB_MAX_CONNS`,
- removes this section, the starter-only agent instructions, and the script itself,
- runs `git init` on the `main` branch.

It makes no commit and downloads nothing. The service does not start until you set `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` in its `.env`. Afterwards, describe the service at the top of its README, review the files, and make the first commit. Add a remote with `git remote add origin <url>` when the repository exists on your Git host.

## Layout

```text
.
├── main.go                 startup: load settings, build everything, start serving
├── server.go               HTTP server lifecycle and graceful shutdown
├── cmd/migrate/            database migration command
├── migrations/versions/    schema as numbered SQL files, embedded in the binary
├── scripts/                helper scripts
└── internal/
    ├── config/             reads and validates every environment variable
    ├── database/           opens the PostgreSQL pool and Redis clients
    ├── model/              domain types and all storage: SQL queries and Redis commands
    ├── controller/         HTTP handlers, request and response types, business rules
    ├── router/             Echo setup, global middleware, route registration
    ├── middleware/         JWT guard, rate limits, idempotency, panic recovery
    ├── logging/            Zap JSON logs, request IDs, request logging
    ├── background/         detached jobs that drain at shutdown
    ├── telegram/           queued Telegram messages through a worker pool
    └── helper/             small utilities: JWT signing and checking, validator setup
```

Dependencies point one way: the router uses the controller and middleware, the controller uses models, and models use the database connections. Models are the only code that talks to PostgreSQL or Redis, and `internal/config` is the only code that reads the environment. Queries are written with the [ant](https://github.com/skudra-go/ant) ORM.

## Background jobs

Pass the shared `*background.Runner` from startup to any controller or package that needs to start a job. For example:

```go
err := jobs.Start("refresh cache", func(ctx context.Context) error {
	return cache.Refresh(ctx, accountID)
})
```

Handle the returned submission error, including `background.ErrShuttingDown`. Use the supplied job context for I/O and other cancellable calls. Copy the values a job needs, such as `accountID`, before returning the HTTP response. The runner logs job failures and panics. Jobs live in memory and end with the process.

## Send Telegram messages

Telegram is required. Set `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` in your local `.env` and in every deployment. Use a numeric chat ID or a supported Telegram `@username`. Startup stops with an error when either is missing or invalid, and validates them without contacting Telegram.

| Variable | Default | Meaning |
| --- | --- | --- |
| `TELEGRAM_WORKER` | `2` | Concurrent sends, from `1` to `65535` |
| `TELEGRAM_CHANNEL_BUFFER` | `64` | Queued messages, from `0` to `65535` |

With the defaults, the pool can hold up to 66 messages total when 64 are queued and 2 are in flight. A buffer of zero allows immediate handoffs to ready workers.

Startup creates one pool. Pass that pool to code that triggers notifications and call `pool.Enqueue(text)`. A successful enqueue confirms admission to the in-memory queue. Handle `telegram.ErrQueueFull` when the pool cannot accept a message and `telegram.ErrShuttingDown` after shutdown begins. Workers log delivery failures.

On shutdown, the queue stops accepting messages and workers drain accepted messages within the application's shared `SHUTDOWN_TIMEOUT` deadline. Each send has a five-second timeout and uses the worker context, which is cancelled at the shutdown deadline.

## Request panic recovery

The panic log includes the matched route, concrete URL path, HTTP method and status, request ID, panic error, and the current goroutine's stack. The path excludes the query string. The log also records whether the response had already been committed. If the response is still writable, the API returns HTTP 500 with `status: ERR` and `data.code: PANIC_RECOVERED`. Ordinary handler errors use the standard HTTP error path.

The recovery middleware queues a Telegram alert with the route pattern, request ID, HTTP status, and a bounded stack trace. The panic error text stays in the application log. It logs a queueing failure and continues sending the HTTP response.

## Rate limiting

Startup creates one `*middleware.RateLimiter`, which keeps its state in process memory. Each instance has its own budget, so N instances behind a load balancer allow up to N times the configured rate. It uses GCRA and forgets keys whose budget is full again.

A `middleware.Rate` allows `Requests` per `Per` on average, with up to `Burst` at once:

```go
rate := middleware.Rate{Requests: 10, Per: time.Minute, Burst: 5} // 5 at once, then one every 6 seconds
group.POST("/search", handlers.Search, limits.PerIP("search", rate))
group.POST("/orders", handlers.CreateOrder, middleware.RequireJWT(tokens), limits.PerUser("orders", rate))
```

The name identifies the budget: routes that use the same name share it. `PerIP` keys on the client IP; see [Proxies and browsers](#proxies-and-browsers) for how the app finds it behind a proxy. `PerUser` keys on the verified user ID, so register it after `RequireJWT`. For a limit on request content, call `limits.Check(c, name, identity, rate)` in the handler, as login does for the email address. An invalid rate panics at startup.

Responses carry `X-RateLimit-Limit` (the burst) and `X-RateLimit-Remaining`, or `X-Private-RateLimit-*` for per-user limits. An exhausted budget returns the standard HTTP 429 error response with `Retry-After`.

Registration, login, and refresh each have a per-IP limit. Login also allows each email address 10 attempts at once, then one every 6 minutes, from any IP, so credential stuffing spread across many addresses still slows down.

## Proxies and browsers

The client IP, used by the rate limiters and request logs, is the direct connection unless `CLIENT_IP_HEADER` names a header that your proxy sets to the original client IP:

- Cloudflare, with or without nginx behind it: `CLIENT_IP_HEADER=CF-Connecting-IP`. Cloudflare sets it on every request. nginx passes request headers through unchanged by default.
- nginx without Cloudflare: set `proxy_set_header X-Real-IP $remote_addr;` in nginx and `CLIENT_IP_HEADER=X-Real-IP`.

When the header is missing or does not hold a single IP, the app uses the direct connection. The app takes the header as given, so it must come from your proxy: make sure clients cannot reach the app or nginx without going through Cloudflare, for example with a firewall rule that only accepts Cloudflare's addresses. Otherwise a client can send the header itself and choose the IP that rate limits and logs see.

Browsers may call the API from the origins in `CORS_ALLOWED_ORIGINS`, such as `https://app.example.com`. For local development, `CORS_ALLOW_LOCALHOST=true` also allows any `http://localhost` or `http://127.0.0.1` port; leave it off in production. Without either, the app sends no CORS headers and browsers on other origins cannot call it. Responses also carry security headers for a JSON API (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Content-Security-Policy`). Set HSTS at Cloudflare or nginx, where TLS ends.

## Health and readiness

`GET /health` returns HTTP 200 while the process runs and checks nothing else. Use it as a liveness probe. `GET /ready` also pings the database and, when `REDIS_URL` is set, Redis, each with a 2-second limit, and returns HTTP 503 while one is unreachable or once shutdown has started. Use it as a readiness probe or load balancer health check, so traffic waits until the app can serve it.

The server allows 90 seconds to read a request and 90 seconds to write its response, and closes kept-alive connections after 90 idle seconds. Each request's context is cancelled after 60 seconds, which stops its database and Redis calls; a handler that returns the resulting error gets HTTP 503. A request whose client disconnects is logged with status 499 at info level, not as a server error.

## PostgreSQL authentication

Set `DATABASE_URL` to your PostgreSQL URL, `DB_MAX_CONNS` to the pool size, and `JWT_SECRET` to 32 random bytes encoded as 64 hexadecimal characters. You can generate a secret with `openssl rand -hex 32`. The app creates one shared PostgreSQL pool whenever `DATABASE_URL` is set. Set `JWT_SECRET` to enable auth routes, which receive the same shared models. Auth also requires `PASSWORD_PEPPER`, a second, different secret in the same format (`openssl rand -hex 32`). Startup validates all three settings.

Apply the schema before using the auth endpoints. Migrations are numbered SQL files in `migrations/versions/`, applied by ant's migration runner, which records each one in the `ant_migrations` table and takes a lock so two deploys cannot migrate at once.

```sh
go run ./cmd/migrate status   # applied and pending migrations
go run ./cmd/migrate up       # apply pending migrations
```

Export `DATABASE_URL` before running a migration command that needs a database. The command loads the default connection string through the same configuration package as the server. An explicit `--dsn` overrides it. The migrations are embedded in the binary, so a built `migrate` command also works on a server without the source. To add a migration, create the next numbered file, such as `0003_add_orders.sql`. Never edit a migration that has been applied; add a new one instead.

A database that already had `0001_create_users.sql` applied by hand can record it without running it again with `go run ./cmd/migrate baseline 0001`.

| Endpoint | Input | Result |
| --- | --- | --- |
| `POST /auth/register` | JSON with `email` and `password` | HTTP 201 with the public user under `data` |
| `POST /auth/login` | JSON with `email` and `password` | HTTP 200 with `data.access_token`, `data.token_type`, `data.expires_in`, `data.refresh_token`, and `data.refresh_expires_in` |
| `POST /auth/refresh` | JSON with `refresh_token` | HTTP 200 with a new `data.access_token`, `data.token_type`, and `data.expires_in` |
| `POST /auth/logout` | JSON with `refresh_token` | HTTP 200 with `data: null`; the refresh token no longer works |
| `GET /auth/me` | `Authorization: Bearer <access_token>` | HTTP 200 with the authenticated user under `data` |

Registration requires a password of 15 to 128 characters. Password hashing runs at most one hash per usable CPU (`GOMAXPROCS`), which also bounds its memory to 19 MiB per hash. A login or registration waits up to 10 seconds for a free slot, then gets HTTP 503. The app keys the password with `PASSWORD_PEPPER` using HMAC-SHA256, hashes the result with Argon2id and a random per-user salt, and assigns a UUIDv7 `user_id`. The pepper stays out of the database, so a leaked database alone does not allow offline password guessing. Keep the pepper safe: losing it makes every stored password fail to verify. Each user row records which hashing scheme made its hash in `password_version`. When the hashing settings change, a new version is added and becomes current: a user's next successful login rehashes the password with it, while older hashes keep verifying with their own settings. Login issues a 15-minute JWT with that ID as `sub`. The JWT middleware validates the signature, issuer, audience, expiration, and subject before protected handlers run. Those handlers read the verified user ID with `middleware.UserID(c)`. Registration, login, and refresh each have a separate per-IP rate limit, and login also has a per-email limit; see [Rate limiting](#rate-limiting). Token checks allow 30 seconds of clock difference between instances.

Access tokens last 15 minutes. To get a new one, the client sends its refresh token to `POST /auth/refresh`, which works whether or not the old access token has expired. The refresh token is a signed token, separate from access tokens, that lasts 30 days from login and never changes; then the user logs in again. Refresh tokens are not stored. To log out, the client sends its refresh token to `POST /auth/logout`, which adds the token's ID to the blacklist until the token expires, then deletes both tokens. The access token keeps working until it expires, at most 15 minutes. Logging out an already revoked token succeeds. Store the refresh token where scripts on other origins cannot read it, and send it only to the refresh endpoint.

### Revoking refresh tokens

Refresh checks a blacklist. Logout adds token IDs to it, and you can add entries by hand. With `REDIS_URL` set it reads Redis database 0, whatever database the URL names, and ignores PostgreSQL, and otherwise it reads the `refresh_token_blacklist` table. If the configured store is unreachable, refresh fails with HTTP 500 rather than skip the check. A revoked login keeps its current access token until it expires, at most 15 minutes.

An entry is either a refresh token's ID, its `jti` claim, which revokes that login, or a user ID, which revokes the user's refresh tokens issued before a cutoff. Logins after the cutoff work normally. Entries older than 30 days no longer revoke anything that has not expired.

```sh
# Redis database 0: keys refresh_blacklist:<id>, kept for the 30-day token lifetime.
redis-cli -n 0 SET refresh_blacklist:<token_id> 1 EX 2592000              # one login
redis-cli -n 0 SET refresh_blacklist:<user_id> "$(date +%s)" EX 2592000    # all of a user's current logins
```

```sql
-- PostgreSQL, when REDIS_URL is not set. revoked_before defaults to now().
INSERT INTO refresh_token_blacklist (id, note) VALUES ('<token_id>', 'leaked token');
INSERT INTO refresh_token_blacklist (id, note) VALUES ('<user_id>', 'account compromised');
```

Logout entries in Redis expire with their token. In PostgreSQL, after a logout the app starts a background job, at most once an hour per instance, that deletes rows older than the 30-day token lifetime plus an hour, including old manual entries, which no longer revoke anything.

A user ID key in Redis holds a Unix time in seconds; any other value revokes all of that user's refresh tokens until the key is removed.

## Idempotent requests

Routes that must not run twice, such as creating an order or a payment, take the idempotency middleware:

```go
group.POST("/orders", handlers.CreateOrder, idempotency.Require())
```

The client sends an `Idempotency-Key` header, such as a UUID, and reuses it when it retries the same request. The middleware then:

- runs the first request with a key and stores its response for 15 minutes
- answers a repeat that arrives while the first is still running with HTTP 202, `{"status":"PENDING","data":null,...}`, and `Retry-After: 1`
- answers a later repeat with the stored status and body, success or client error, and `Idempotent-Replayed: true`
- runs the request again after a server error (5xx) or a closed connection, which are not stored
- returns HTTP 422 when a key is reused with a different body, and HTTP 400 when a route requires the header and it is missing

Keys are scoped to the authenticated user when the route has `RequireJWT` before the middleware. With `REDIS_URL` set, locks use redsync and locks and responses live in Redis database 1. Otherwise they live in the PostgreSQL `idempotency_keys` table. Since PostgreSQL has no TTL, reads start a background job, at most once a minute per instance, that deletes expired rows. Either way every instance behind a load balancer shares them.

## API responses

JSON responses use `status` of `OK`, `ERR`, or `WARN`, and `PENDING` for a repeated idempotent request that is still running. The payload is in `data`, which is `null` when there is no payload. `message` is optional. HTTP status codes still describe the outcome.

Every error response, including validation failures, uses the same shape. A failed validation returns HTTP 422:

```json
{"status":"ERR","data":{"code":"VALIDATION_FAILED","fields":[{"field":"password","code":"MIN_LENGTH","min":15}]},"message":"Unprocessable Entity"}
```

Each field has a stable `code`, with the rule's parameter under its own name:

| Rule | Code | Parameter |
| --- | --- | --- |
| `required` | `REQUIRED` | |
| `email`, `url`, `uuid` | `INVALID_EMAIL`, `INVALID_URL`, `INVALID_UUID` | |
| `oneof` | `INVALID_CHOICE` | `allowed` |
| `len` | `INVALID_LENGTH` | `length` |
| `min`, `gte` | `MIN_LENGTH` for strings, slices, and maps; `MIN_VALUE` for numbers | `min` |
| `max`, `lte` | `MAX_LENGTH` or `MAX_VALUE` | `max` |
| `gt`, `lt` | `MIN_VALUE_EXCLUSIVE`, `MAX_VALUE_EXCLUSIVE` (or `_LENGTH_` for sizes) | `min`, `max` |
| any other rule | `INVALID` | |

Add a case to `internal/controller/validation.go` when a request uses a new rule.

Request bodies are limited to 5 MiB. A larger body returns HTTP 413. The auth endpoints accept at most 16 KiB.

## Validate JSON requests

Decode and validate a JSON body with the controller's `bindJSON` helper:

```go
type amountRequest struct {
	Amount *float64 `json:"amount" validate:"required,gte=1"`
}

func (h *Controller) Pay(c *echo.Context) error {
	input, err := bindJSON[amountRequest](c, 16<<10)
	if err != nil {
		return err
	}
	// ...
}
```

It returns HTTP 415 for a content type other than `application/json`, 413 for a body over the limit, 400 for malformed JSON or a value of the wrong type, and 422 with the field codes above when validation fails. Fields the request type does not define are ignored, so clients can send extra data; mark every field the endpoint needs with `required`, and use a pointer when zero is a valid value, so a missing field fails validation. A request type with a `normalize()` method, such as one that trims and lowercases an email, has it called between decoding and validation.

## Configuration

The service loads and validates these process environment variables before initializing the HTTP server. Defaults apply to unset variables. Blank required settings or invalid values produce a JSON error and stop startup.

| Variable             | Default | Accepted values                  |
| -------------------- | ------- | -------------------------------- |
| `PORT`               | `8080`  | Whole number from `1` to `65535` |
| `LOG_LEVEL`          | `info`  | `debug`, `info`, `warn`, `error` |
| `LOG_SAMPLE_PERCENT` | `10`    | Whole number from `0` to `100`   |
| `LOG_SQL`            | `false` | `true` or `false`                |
| `CLIENT_IP_HEADER`     | none    | A header name, such as `CF-Connecting-IP` |
| `SHUTDOWN_DELAY`       | `0s`    | Duration from `0s` to `1m` that `/ready` reports 503 before the listener closes |
| `SHUTDOWN_TIMEOUT`     | `10s`   | Duration from `1s` to `5m` to drain requests and background jobs |
| `TELEGRAM_BOT_TOKEN`   | required | A bot token, such as `123456:ABC-DEF` |
| `TELEGRAM_CHAT_ID`     | required | A nonzero numeric chat ID or `@username` |
| `DATABASE_URL`         | none    | `postgres://` or `postgresql://` URL |
| `DB_MAX_CONNS`         | required with `DATABASE_URL` | Whole number from `1` to `65535`; the pool's open connections per instance |
| `REDIS_URL`            | none    | `redis://` or `rediss://` URL of the Redis server. The database in the URL is ignored: the refresh token blacklist uses database 0 and idempotency database 1 |
| `CORS_ALLOWED_ORIGINS` | none    | Comma-separated origins, such as `https://app.example.com` |
| `CORS_ALLOW_LOCALHOST` | `false` | `true` or `false`                |

## Logging

The service writes structured JSON logs to stdout with Zap. Startup logs use Zap directly. HTTP server errors and Echo request logs use Zap's `zapslog` adapter and write through the same Zap core. Request logs include `route` (the matched route pattern), `request_id`, method, status, and latency.

Models and helpers return errors to their callers. Errors returned by controllers are logged by the request middleware. For an error handled locally, a controller can use:

```go
c.Logger().ErrorContext(c.Request().Context(), "failed to refresh cache", "error", err)
```

The controller logger already includes `route` and `request_id`.

The request ID is the client's `X-Request-ID` when it is at most 64 characters of letters, digits, `.`, `_`, and `-`, such as a UUID or an ID forwarded by a proxy. Otherwise the app generates one. The ID is returned in the `X-Request-ID` response header.

The request log's `uri` keeps the path and query, but replaces the values of sensitive query parameters with `REDACTED`: names containing `token`, `password`, `secret`, `apikey`, `signature`, `auth`, `session`, `credential`, `jwt`, or `otp`, and the names `code`, `key`, `sig`, `pin`, and `state`, ignoring case, `-`, and `_`. Extend the lists in `internal/logging/redact.go` when a service uses other secret parameters.

Set `LOG_SQL=true` to log every database statement while debugging locally. These lines are named `sql` and ignore `LOG_LEVEL` and `LOG_SAMPLE_PERCENT`: successful statements log at debug level, statements slower than 200 ms at warning level, and failures at error level. They include the SQL text and duration but never argument values. Leave it off in production, where PostgreSQL's `log_min_duration_statement` and `pg_stat_statements` are better tools for slow queries.

Sampling applies independently to each enabled log below error level. Use `0` for error-only output or `100` to keep all logs allowed by the configured level. Error-level and higher logs always bypass sampling, including HTTP 5xx responses.
