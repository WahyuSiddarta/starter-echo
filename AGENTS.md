# AGENTS.md

This repository is the starter for new Go HTTP services using Echo v5. Use Go 1.27 or newer.

## Start a new service

- Copy this starter into the new repository, including this file, `.air.toml`, `.gitignore`, `README.md`, `main.go`, `server.go`, `go.mod`, `go.sum`, and the `internal/` and `migrations/` directories.
- Set the Go module path to the new repository's import path, update imports that start with `starter-echo/`, and update the README with the service's name and purpose.
- Keep this file in the new repository so agents can follow the same defaults. Add service-specific instructions when the project needs them.

## Package layout

- `main.go` loads validated configuration and wires application dependencies.
- `server.go` runs the HTTP server and coordinates graceful shutdown.
- `internal/router` configures Echo and registers routes and middleware.
- `internal/background` runs detached in-process jobs using the shared application runner.
- `internal/config` owns process environment reads, defaults, parsing, and startup validation. Default unset variables and reject blank or invalid required values. Pass typed settings to consumers.
- `internal/controller` owns HTTP handlers, request and response types, and endpoint business workflows. Construct one `*controller.Controller` at startup and register handler methods on it.
- `internal/helper` contains small shared utilities that do not depend on controllers, models, or database connections.
- `internal/model` owns domain types and PostgreSQL queries. Inject the shared `*sqlx.DB` once with `model.New(db)` and use the resulting `*model.Models` receiver for new models. Pass that concrete instance to the shared controller at startup.
- `internal/database` opens the shared `sqlx` pool using the pgx PostgreSQL driver. Initialize it from the shared `DATABASE_URL` setting before wiring features that use it. Startup passes it to the model package and closes it after shutdown drains.
- `internal/telegram` sends bot messages through a fixed worker pool and a shared Resty client. Submit messages with `Pool.Enqueue` and handle queue-full and shutdown errors.
- `internal/logging` owns Zap setup, sampling, and request logging. Use one Zap core for JSON logs to stdout, with the `zapslog` adapter for Echo and HTTP server logs. Sample only logs below error level. Log ordinary HTTP 4xx responses at info level and server failures at error level.
- `internal/middleware` owns request middleware, including panic recovery. Put Echo JWT verification middleware here when authentication is required. Keep shared JWT signing and verification helpers in `internal/helper`.

## Authentication

- Store users in PostgreSQL with a UUIDv7 `user_id`. Use that ID as the JWT `sub` and derive the caller identity from the verified token.
- Hash passwords with Argon2id and unique random salts. Keep password verifiers out of public models and responses.
- Verify signature, issuer, audience, expiration, and subject before entering authenticated handlers.

## New environment variables

- When adding an environment variable, add its key to the local `.env` and ask the user for the correct value.
- Update the bootstrap config checker in `internal/config` to parse and validate the new setting before startup uses it. Pass the validated setting to its consumer through the typed config.

## API responses

- Use the shared JSON response type in `internal/controller`. Set `status` to `OK` for success, `ERR` for failure, or `WARN` for a result with a warning.
- Put payloads and structured error details inside `data`. Send `data: null` when there is no payload. Use the optional `message` only when there is useful text for the client.
- Use the appropriate HTTP status code. Return errors through the centralized Echo error handler when they do not need endpoint-specific response data.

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
