# AGENTS.md

This repository is the starter for new Go HTTP services using Echo v5. Use Go 1.27 or newer.

## Start a new service

- Create new services with `scripts/new-service.sh <target-dir> <module-path>`. It copies the starter, renames the module, imports, binary, and JWT issuer and audience, writes a fresh `.env` with new secrets, removes starter-only sections and the script itself, and runs `git init`.
- When you change what a new service must rename or remove, update the script in the same change.

## Agent instructions

- Keep this file in each new service so agents follow the same defaults. Add service-specific instructions when the project needs them.
- This file is the single source of agent instructions. `CLAUDE.md` only imports it with `@AGENTS.md`, so Claude Code and agents that read `AGENTS.md` follow the same rules. Put new instructions here, not in `CLAUDE.md`.
- Write `README.md` for human readers: what the service does and how to set it up, configure, and run it. Keep agent instructions out of it and put them in this file.

## Package layout

Treat these package responsibilities as requirements. When adding or changing code, put each responsibility in its owning package and call it from the packages that need it.

- `main.go` loads validated configuration and wires application dependencies.
- `server.go` runs the HTTP server and coordinates graceful shutdown.
- `internal/router` configures Echo, registers controller handlers, and attaches middleware. Keep endpoint workflows in the controller.
- `internal/background` runs detached in-process jobs using the shared application runner.
- `internal/config` is the only package that reads application settings from the environment. Capture the environment once at startup, apply defaults, parse and validate it, and retain the typed settings for the lifetime of the process. Pass those settings to consumers through constructors or function arguments. Other packages and commands must use the supplied values and must not read environment variables or `.env` files for application settings. Pass resolved values explicitly into dependencies that offer environment-based defaults.
- `internal/controller` owns HTTP handlers, request and response types, and endpoint business workflows. Call model methods for storage operations.
- `internal/helper` contains only small, reusable utilities independent of HTTP handlers, application configuration, feature workflows, and storage.
- `internal/model` owns domain types and all storage operations, including PostgreSQL queries and transactions, Redis commands, and dependency pings. Use the ant ORM (`github.com/skudra-go/ant`) for PostgreSQL queries.
- Controllers and middleware use model methods for Redis access. Keep Redis clients and Redis library calls out of both packages.
- `internal/database` owns connection setup. It opens and configures the PostgreSQL `database/sql` pool using pgx and initializes Redis clients from typed settings. The pool size comes from the required `DB_MAX_CONNS` setting; never derive it from the CPU count or hardcode it. Startup wires the connections into the application and closes them after shutdown drains.
- `internal/telegram` sends bot messages through a fixed worker pool and a shared Resty client. Telegram is required: configuration fails without `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID`, and startup always creates the pool. Submit messages with `Pool.Enqueue` and handle queue-full and shutdown errors.
- `internal/logging` owns Zap setup, sampling, and request logging. Use one Zap core for JSON logs to stdout, with the `zapslog` adapter for Echo and HTTP server logs. Sample only logs below error level. When `LOG_SQL` is true, ant logs every statement through `logging.NewSQL`, an unsampled debug-level logger on the same stdout; never pass ant `LogValues`, so argument values stay out of logs. Log ordinary HTTP 4xx responses at info level and server failures at error level. The request log redacts the values of sensitive query parameters with `redactURI`; never log a raw request URI. `logging.RequestID` keeps a client's `X-Request-ID` only when it is at most 64 characters of `[A-Za-z0-9._-]`, and otherwise lets Echo generate one; never log or forward an unchecked client ID.
- `internal/middleware` owns request middleware, including panic recovery. Put Echo JWT verification middleware here when authentication is required. Keep shared JWT signing and verification helpers in `internal/helper`.

## Shared dependencies and traceability

- Initialize one application-wide `*sql.DB` from `DATABASE_URL` in startup, before wiring features. Inject it once with `model.New(db)`, which wraps it with ant, and close it after shutdown drains. Give features such as auth access through the same shared models.
- Add PostgreSQL queries as methods on the shared `*model.Models` receiver. Register each table on `model.DB` as an `ant.Table[T]`, name its columns with a package-level `ant.Fields[T]()` value, and declare keys and sensitive columns in the type's `Configure` method. Build conditions with ant's typed helpers such as `ant.Eq(&Users.Email, email)`, never with SQL strings built from input.
- The shared ant handle does not track loaded rows. Prefer direct writes, such as `Insert` or `Where(...).Update(...)`, and return the written row when the client needs it. Create an `ant.Session` per request only for load, edit, and `SaveChanges` workflows, and never share a session between requests.
- Mark password verifiers, tokens, and other secrets with `Sensitive()` in `Configure` and `json:"-"` on the field. Load them only in the query that needs them, and use `Omit` elsewhere.
- Keep schema changes as numbered plain SQL files in `migrations/versions/`, such as `0003_add_orders.sql`, applied with `go run ./cmd/migrate up`. Never edit an applied migration; add a new one. Keep model types in step with the migrations in the same change.
- Construct one `*controller.Controller` at startup with `controller.New(controller.Dependencies{...})`; add new shared services as fields of `Dependencies`. Build the router the same way with `router.New(router.Dependencies{...})`. Add handlers in feature-specific files as methods on that shared receiver. Route groups register those methods on the same instance.
- Call the concrete `*model.Models` methods from controllers so Go to Definition leads to the query implementation. For route tests that need database access, exercise the real model with a mocked SQL connection.

## Authentication

- Store users in PostgreSQL with a UUIDv7 `user_id`. Use that ID as the JWT `sub` and derive the caller identity from the verified token.
- Hash passwords with Argon2id and unique random salts. Key each password with the `PASSWORD_PEPPER` secret (HMAC-SHA256) before Argon2id, and keep the pepper out of the database and logs. Keep password verifiers out of public models and responses.
- Record the hashing scheme of each password in `users.password_version`. To change Argon2id settings or the pepper, add a version to `passwordSchemes` in `internal/controller/password.go` and make it current; login upgrades users as they sign in. Never change or remove a version that stored hashes still use.
- Apply `middleware.RequireJWT(tokens)` to every route or route group that uses the authenticated user's identity. Run it before any other middleware that needs the user ID.
- Login returns a 15-minute access token and a signed refresh token (separate audience, UUIDv7 `jti`) that lasts 30 days from login. Refresh returns only a new access token; refresh tokens never rotate and are not stored. When one expires, the user logs in again.
- `POST /auth/logout` takes the refresh token, verifies it, and blacklists its `jti` until it expires: a Redis key with a TTL, or a `refresh_token_blacklist` row. Logging out twice succeeds. There is no "log out everywhere" endpoint; revoke all of a user's tokens with a manual user-ID entry.
- Password hashing allows one Argon2id hash per `GOMAXPROCS`, and a request waits up to `hashWait` (10 seconds) for a slot before HTTP 503. Never remove the bound: each hash takes the scheme's memory.
- `REDIS_URL` names the Redis server. Each use of Redis picks its own database number in code; give a new use its own database or key prefix.
- Revoke refresh tokens only through the blacklist, written by logout or by hand. Have the refresh and logout handlers call the model, which uses Redis database 0 when `REDIS_URL` is set or the PostgreSQL `refresh_token_blacklist` table when it is unset. If the configured store fails, fail the request. In PostgreSQL, logout starts a background cleanup, at most once an hour per instance, that deletes rows older than the refresh token lifetime plus an hour.
- Token parsing allows 30 seconds of clock skew (`clockSkew` in `internal/helper/jwt.go`), so instances with slightly different clocks accept each other's tokens.
- Let the guard verify the signature, issuer, audience, expiration, and UUIDv7 subject and store the verified `user_id` in the Echo request context. In protected code, read it directly with `middleware.UserID(c)`. The guard handles missing and invalid credentials before the handler runs.

## New environment variables

- When adding an environment variable, add its key to the local `.env` and ask the user for the correct value.
- Add the new setting to the typed configuration in `internal/config`. Load and validate the value there, then pass it to its consumer during startup.

## Idempotency

Idempotency makes a retried request run once. The backend may run as several instances behind a load balancer, so locks and stored responses live in a shared store, never in process memory.

- Apply `idempotency.Require()` (`internal/middleware/idempotency.go`) only to routes where a repeated request must not run twice, such as creating an order or a payment. Leave it off reads and naturally idempotent writes. Put it after `RequireJWT` so keys are scoped to the user.
- Clients send an `Idempotency-Key` header, 1 to 255 visible ASCII characters such as a UUID, and reuse it when retrying the same request. A route with the middleware returns HTTP 400 when the header is missing or invalid.
- The middleware scopes each key by user ID, method, route pattern, and key, and fingerprints the request by method, URI, and body. For each request it:
  1. Replays the stored response if there is one: the same status and body, with `Idempotent-Replayed: true`. A key reused with a different fingerprint gets HTTP 422.
  2. Otherwise takes the key's lock without waiting. If another request holds it, it answers HTTP 202 with status `PENDING` and `Retry-After: 1`.
  3. Checks for a stored response again, since the first request may have finished in between, then runs the handler.
  4. Writes a handler error through the shared error handler inside the middleware, so error responses are captured too, and still returns the error for the request logger.
  5. Stores the response for 15 minutes unless it is a server error (5xx) or the client closed the connection, then releases the lock.
- Never return an error for a detected repeat: replay the stored response, success or client error, or send `PENDING`. Server errors are not stored, so clients can retry them.
- Locks expire after 2 minutes, longer than the 90-second write timeout, so a crashed instance cannot block a key for long. Store and lock calls use a context detached from the client, so a finished response is stored even if the client disconnects.
- Have the middleware call the model for locks and stored responses. With `REDIS_URL` set, use redsync for locks and store responses in Redis database 1 with a Redis TTL. Otherwise use the PostgreSQL `idempotency_keys` table for both.
  - A lock is the key's row with `locked_until` and an owner `token`. One `INSERT ... ON CONFLICT ... WHERE` creates the row or takes over one whose lock expired and whose response is gone. Unlock only matches the owner's token.
  - Every time comparison uses the database's `now()`, so instances with different clocks agree.
  - PostgreSQL has no TTL. Reads ignore expired rows, and after a read the store starts a `background.Runner` job, at most once a minute per instance and never two at once, that deletes expired, unlocked rows in batches of 500.
- Without Redis or a database the middleware does nothing. Keep the Redis and PostgreSQL stores behaving the same; change both in the same change, and update their tests.

## Rate limiting

- Rate limits live in process memory only, per instance: N instances allow up to N times the configured rate. Do not move them to PostgreSQL, where every limited request would be a database write that a flood can turn against the database. A Redis store may come later.
- Startup builds one `*middleware.RateLimiter` and passes it to the router and controller. It uses GCRA and sweeps keys with a full budget once a minute.
- Describe limits with `middleware.Rate{Requests, Per, Burst}`. Register `limits.PerIP(name, rate)` on public routes and `limits.PerUser(name, rate)` after `RequireJWT`. Give each budget its own name; routes sharing a name share the budget. For limits on request content, such as the per-email login limit, call `limits.Check(c, name, identity, rate)` in the controller after binding the body.
- Invalid rates panic at registration so mistakes fail at startup.

## API responses

- Use the shared JSON response type in `internal/controller`. Set `status` to `OK` for success, `ERR` for failure, or `WARN` for a result with a warning. Only the idempotency middleware sends `PENDING`, with HTTP 202, while the first request with the same key is still running.
- Put payloads and structured error details inside `data`. Send `data: null` when there is no payload. Use the optional `message` only when there is useful text for the client.
- Request bodies are capped at 5 MiB for every route by `maxRequestBody` in `internal/router`. Each request's context is cancelled after `requestTimeout` (60 seconds), below the 90-second write timeout, and a returned deadline error becomes HTTP 503. Set a lower limit on endpoints that expect small bodies, as auth does. An over-limit body returns HTTP 413 through the shared error handler.
- Use the appropriate HTTP status code. Return every error from handlers and middleware so `controller.HandleHTTPError` writes it; never write an error response directly. Use `echo.NewHTTPError` for a status with a client message, and the controller's `apiError` for a stable `code` with details in `data`, such as `VALIDATION_FAILED` with its `fields`.

## Graceful shutdown

- Handle `SIGINT` and `SIGTERM` in the application. First call `Controller.Drain`, so `GET /ready` returns 503, and keep serving for `SHUTDOWN_DELAY` while load balancers stop routing to the instance. Then stop accepting HTTP connections and allow in-flight requests to finish within `SHUTDOWN_TIMEOUT`. Close remaining connections if the deadline expires.
- Pass the shared `background.Runner` from startup to controllers and other packages that need to detach work. Call `Start` and handle submission errors. Jobs use the supplied job context for cancellable calls. Capture only the values they need from requests, such as IDs or copied input.
- Close the Telegram queue to new messages before waiting for background jobs to drain.
- Stop accepting background jobs during shutdown and drain them within the same deadline as HTTP requests. Cancel remaining jobs at the deadline. As dependencies are added, keep shared resources available during the drain and close them after work stops.
- Use Air for local development. Run the compiled binary directly in production and give it enough time to handle the shutdown signal.

## Request error logging

- Models and helpers return errors to their callers. Wrap an error with operation context when it helps identify what failed.
- Return controller errors for the request logger to record once. Use `c.Logger()` for errors the controller handles locally and needs to record.
- The request logger and `c.Logger()` include the matched route pattern and request ID automatically.
- Recover request panics in middleware, log the request path without its query string, HTTP status, panic error, and the current goroutine's stack. Return the panic to the central HTTP error handler. If Telegram is configured, enqueue a bounded alert through the shared pool. Leave committed responses intact.

## JSON input and validation

- Use Go's standard library `encoding/json/v2` for application JSON encoding and decoding, including HTTP request and response bodies.
- For endpoints that accept a request body, decode it with the controller's `bindJSON[T](c, limit)`, which checks the JSON content type, applies the size limit, decodes into the typed request struct, calls its optional `normalize()` method, and validates it. Use `json` tags for field names.
- Ignore JSON fields a request type does not define; never reject a request for extra data. Mark every field the endpoint needs with `required`, so missing data fails with `REQUIRED`.
- Use the JSON decoder for type checks. For example, a `float64` field accepts a JSON number and rejects a quoted string. Use `*float64` when validation needs to distinguish zero from a missing or null value.
- Use `go-playground/validator/v10` for request field constraints. Add `validate` tags to request structs; `bindJSON` calls Echo's `c.Validate` with the validator initialized at startup. Check business rules separately.
- Map `validator.ValidationErrors` to stable API error codes. Read the JSON field name, rule tag, and rule parameter through `Field()`, `Tag()`, and `Param()`. For example, map `gte=1` on a numeric `amount` to `MIN_VALUE` with `min: 1`, and `min=15` on a string to `MIN_LENGTH` with `min: 15`. The mapping lives in `internal/controller/validation.go`; add a case there when a request uses a new rule. Keep raw validator error text out of API responses. Translate at the API response layer or in the client, depending on the service's contract.

## Work on a service

- Register routes and middleware with Echo. Keep endpoint business logic in `internal/controller`. Use controller functions to keep long handlers readable.
- Keep `GET /health` independent of databases and external services. It returns HTTP 200 with `{"status":"OK","data":{"status":"ok"}}`. `GET /ready` checks configured PostgreSQL and Redis through the model and returns HTTP 503 when either is unreachable. Check each new hard dependency with a short timeout.
- Read the client IP with `c.RealIP()`. It uses the header named by `CLIENT_IP_HEADER`, such as Cloudflare's `CF-Connecting-IP`, and otherwise the direct peer. Never read forwarding headers directly.
- Allow browser origins only through `CORS_ALLOWED_ORIGINS` and, in development, `CORS_ALLOW_LOCALHOST`. Never allow `*`.
- Preserve the `PORT` environment variable and default port `8080` unless the service has a different requirement.
- Keep changes focused. Reuse the packages in the Package layout section when adding a feature. Add dependencies or directories when the service needs them.
- Format Go code with `gofmt`. Prefer source inspection and checks that need no downloads or build caches.
- Ask before starting the backend, running migrations or live integration tests, accessing services that require credentials or a VPN, or running commands that may download dependencies or populate build caches.
