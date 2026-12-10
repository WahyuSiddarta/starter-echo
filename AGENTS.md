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

- `main.go` loads validated configuration and wires application dependencies.
- `server.go` runs the HTTP server and coordinates graceful shutdown.
- `internal/router` configures Echo and registers routes and middleware.
- `internal/background` runs detached in-process jobs using the shared application runner.
- `internal/config` owns process environment reads, defaults, parsing, and startup validation. Default unset variables and reject blank or invalid required values. Pass typed settings to consumers.
- `internal/controller` owns HTTP handlers, request and response types, and endpoint business workflows.
- `internal/helper` contains small shared utilities that do not depend on controllers, models, or database connections.
- `internal/model` owns domain types and PostgreSQL queries, written with the ant ORM (`github.com/skudra-go/ant`).
- `internal/database` opens and configures the `database/sql` pool using the pgx PostgreSQL driver.
- `internal/telegram` sends bot messages through a fixed worker pool and a shared Resty client. Submit messages with `Pool.Enqueue` and handle queue-full and shutdown errors.
- `internal/logging` owns Zap setup, sampling, and request logging. Use one Zap core for JSON logs to stdout, with the `zapslog` adapter for Echo and HTTP server logs. Sample only logs below error level. When `LOG_SQL` is true, ant logs every statement through `logging.NewSQL`, an unsampled debug-level logger on the same stdout; never pass ant `LogValues`, so argument values stay out of logs. Log ordinary HTTP 4xx responses at info level and server failures at error level.
- `internal/middleware` owns request middleware, including panic recovery. Put Echo JWT verification middleware here when authentication is required. Keep shared JWT signing and verification helpers in `internal/helper`.

## Shared dependencies and traceability

- Initialize one application-wide `*sql.DB` from `DATABASE_URL` in startup, before wiring features. Inject it once with `model.New(db)`, which wraps it with ant, and close it after shutdown drains. Give features such as auth access through the same shared models.
- Add model queries as methods on the shared `*model.Models` receiver. Register each table on `model.DB` as an `ant.Table[T]`, name its columns with a package-level `ant.Fields[T]()` value, and declare keys and sensitive columns in the type's `Configure` method. Build conditions with ant's typed helpers such as `ant.Eq(&Users.Email, email)`, never with SQL strings built from input.
- The shared ant handle does not track loaded rows. Prefer direct writes, such as `Insert` or `Where(...).Update(...)`, and return the written row when the client needs it. Create an `ant.Session` per request only for load, edit, and `SaveChanges` workflows, and never share a session between requests.
- Mark password verifiers, tokens, and other secrets with `Sensitive()` in `Configure` and `json:"-"` on the field. Load them only in the query that needs them, and use `Omit` elsewhere.
- Keep schema changes as plain SQL files in `migrations/`. Keep model types in step with them.
- Construct one `*controller.Controller` at startup with `controller.New`. Add handlers in feature-specific files as methods on that shared receiver. Route groups register those methods on the same instance.
- Call the concrete `*model.Models` methods from controllers so Go to Definition leads to the query implementation. For route tests that need database access, exercise the real model with a mocked SQL connection.
- Keep endpoint workflows, including registration and login, in the controller package. Put reusable JWT operations in `internal/helper`, request verification in `internal/middleware`, and SQL in `internal/model`.

## Authentication

- Store users in PostgreSQL with a UUIDv7 `user_id`. Use that ID as the JWT `sub` and derive the caller identity from the verified token.
- Hash passwords with Argon2id and unique random salts. Key each password with the `PASSWORD_PEPPER` secret (HMAC-SHA256) before Argon2id, and keep the pepper out of the database and logs. Keep password verifiers out of public models and responses.
- Apply `middleware.RequireJWT(tokens)` to every route or route group that uses the authenticated user's identity. Run it before any other middleware that needs the user ID.
- Let the guard verify the signature, issuer, audience, expiration, and UUIDv7 subject and store the verified `user_id` in the Echo request context. In protected code, read it directly with `middleware.UserID(c)`. The guard handles missing and invalid credentials before the handler runs.

## New environment variables

- When adding an environment variable, add its key to the local `.env` and ask the user for the correct value.
- Update the bootstrap config checker in `internal/config` to parse and validate the new setting before startup uses it. Pass the validated setting to its consumer through the typed config.

## API responses

- Use the shared JSON response type in `internal/controller`. Set `status` to `OK` for success, `ERR` for failure, or `WARN` for a result with a warning.
- Put payloads and structured error details inside `data`. Send `data: null` when there is no payload. Use the optional `message` only when there is useful text for the client.
- Request bodies are capped at 5 MiB for every route by `maxRequestBody` in `internal/router`. Set a lower limit on endpoints that expect small bodies, as auth does. An over-limit body returns HTTP 413 through the shared error handler.
- Use the appropriate HTTP status code. Return every error from handlers and middleware so `controller.HandleHTTPError` writes it; never write an error response directly. Use `echo.NewHTTPError` for a status with a client message, and the controller's `apiError` for a stable `code` with details in `data`, such as `VALIDATION_FAILED` with its `fields`.

## Graceful shutdown

- Handle `SIGINT` and `SIGTERM` in the application. Stop accepting HTTP connections and allow in-flight requests to finish within a bounded shutdown deadline. Close remaining connections if the deadline expires.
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
- For endpoints that accept a request body, accept JSON and decode it into a typed request struct. Use `json` tags for field names.
- Use the JSON decoder for type checks. For example, a `float64` field accepts a JSON number and rejects a quoted string. Use `*float64` when validation needs to distinguish zero from a missing or null value.
- Use `go-playground/validator/v10` for request field constraints. Add `validate` tags to request structs and call Echo's `c.Validate(&request)` explicitly after successful JSON decoding. Reuse the validator initialized at startup. Check business rules separately.
- Map `validator.ValidationErrors` to stable API error codes. Read the JSON field name, rule tag, and rule parameter through `Field()`, `Tag()`, and `Param()`. For example, map `gte=1` on a numeric `amount` to `MIN_VALUE` with `min: 1`. Keep raw validator error text out of API responses. Translate at the API response layer or in the client, depending on the service's contract.

## Work on a service

- Register routes and middleware with Echo. Keep endpoint business logic in `internal/controller`. Use controller functions to keep long handlers readable.
- Keep `GET /health` independent of databases and external services. It returns HTTP 200 with `{"status":"OK","data":{"status":"ok"}}`.
- Preserve the `PORT` environment variable and default port `8080` unless the service has a different requirement.
- Keep changes focused. Reuse existing packages and helpers, and add dependencies or directories when the service needs them.
- Format Go code with `gofmt`. Prefer source inspection and checks that need no downloads or build caches.
- Ask before starting the backend, running migrations or live integration tests, accessing services that require credentials or a VPN, or running commands that may download dependencies or populate build caches.
