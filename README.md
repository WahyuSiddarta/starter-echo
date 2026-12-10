# starter-echo

A minimal HTTP service using Go 1.27 or newer and Echo v5.

## Start the server

From the repository root, start Air.

```sh
air
```

If Air is missing, install it with `go install github.com/air-verse/air@v1.67.4` and make sure your Go binary directory is on `PATH`.

In another terminal, check the server on the default port.

```sh
curl -i http://localhost:8080/health
```

Expect HTTP 200 with `{"status":"OK","data":{"status":"ok"}}`. If you changed `PORT`, use that port in the URL.

Air loads the local `.env` and restarts the service when Go source, `go.mod`, `go.sum`, or `.env` changes. Settings exported in your shell take precedence. Press `Ctrl+C` in the Air terminal to stop the server.

## Run in production

Build and run the Go binary directly.

```sh
mkdir -p bin
go build -o ./bin/server .
./bin/server
```

Provide configuration through the process environment. On `SIGINT` or `SIGTERM`, the app stops accepting HTTP connections and background jobs. Active requests and jobs share a 10-second drain deadline. At the deadline, the app closes remaining connections and cancels the job context. Give the process more than 10 seconds before forcing it to exit. Air is for local development and allows up to 12 seconds for shutdown on macOS and Linux.

## Start a new repository

From this repository, run the script with the new directory and the new Go module path.

```sh
scripts/new-service.sh ../billing github.com/your-org/billing
```

The script copies the starter's files, including uncommitted changes but not ignored files such as `.env`. In the copy, it:

- sets the module path and rewrites imports,
- names the binary, README title, and JWT issuer and audience after the last part of the module path (`billing`),
- writes a new `.env` with fresh `JWT_SECRET` and `PASSWORD_PEPPER` values, with auth commented out until you set `DATABASE_URL`,
- removes this section, the starter-only agent instructions, and the script itself,
- runs `git init` on the `main` branch.

It makes no commit and downloads nothing. Afterwards, describe the service at the top of its README, review the files, and make the first commit. Add a remote with `git remote add origin <url>` when the repository exists on your Git host.

## Layout

- `main.go` loads configuration and wires application dependencies.
- `server.go` runs the HTTP server and coordinates graceful shutdown.
- `internal/background/` runs detached jobs and drains them at shutdown.
- `internal/config/` loads and validates startup settings from the environment.
- `internal/controller/` owns Echo handlers and their business workflows. Startup creates one shared controller for all route groups.
- `internal/helper/` is for shared utilities.
- `internal/model/` owns domain types and queries, written with the [ant](https://github.com/skudra-go/ant) ORM. Startup injects the shared `*sql.DB` once into `model.Models`.
- `internal/database/` opens the shared `database/sql` pool using the pgx PostgreSQL driver.
- `internal/logging/` owns Zap setup, sampling, and request logging.
- `internal/middleware/` contains request middleware, including panic recovery.
- `internal/router/` configures Echo and registers routes and middleware.
- `internal/telegram/` sends Telegram bot messages using Resty.

## Background jobs

Pass the shared `*background.Runner` from startup to any controller or package that needs to start a job. For example:

```go
err := jobs.Start("refresh cache", func(ctx context.Context) error {
	return cache.Refresh(ctx, accountID)
})
```

Handle the returned submission error, including `background.ErrShuttingDown`. Use the supplied job context for I/O and other cancellable calls. Copy the values a job needs, such as `accountID`, before returning the HTTP response. The runner logs job failures and panics. Jobs live in memory and end with the process.

## Send Telegram messages

Set `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` in your local `.env` when enabling Telegram. Use a numeric chat ID or a supported Telegram `@username`. Leave both settings empty or unset to disable the integration. Startup validates these settings without contacting Telegram.

| Variable | Default | Meaning |
| --- | --- | --- |
| `TELEGRAM_WORKER` | `2` | Concurrent sends, from `1` to `65535` |
| `TELEGRAM_CHANNEL_BUFFER` | `64` | Queued messages, from `0` to `65535` |

With the defaults, the pool can hold up to 66 messages total when 64 are queued and 2 are in flight. A buffer of zero allows immediate handoffs to ready workers.

Startup creates one pool when Telegram is configured. Pass that pool to code that triggers notifications and call `pool.Enqueue(text)`. A successful enqueue confirms admission to the in-memory queue. Handle `telegram.ErrQueueFull` when the pool cannot accept a message and `telegram.ErrShuttingDown` after shutdown begins. Workers log delivery failures.

On shutdown, the queue stops accepting messages and workers drain accepted messages within the application's shared 10-second deadline. Each send has a five-second timeout and uses the worker context, which is cancelled at the shutdown deadline.

## Request panic recovery

The panic log includes the matched route, concrete URL path, HTTP method and status, request ID, panic error, and the current goroutine's stack. The path excludes the query string. The log also records whether the response had already been committed. If the response is still writable, the API returns HTTP 500 with `status: ERR` and `data.code: PANIC_RECOVERED`. Ordinary handler errors use the standard HTTP error path.

If Telegram is configured, the recovery middleware queues an alert with the route pattern, request ID, HTTP status, and a bounded stack trace. The panic error text stays in the application log. It logs a queueing failure and continues sending the HTTP response.

## Rate limiting

Use `middleware.GlobalRateLimiter(&rate, &burst)` on public routes or route groups. The rate counts requests per minute and the burst sets the bucket capacity. The public limiter uses Echo's client IP extractor, which defaults to the direct peer. Configure a trusted proxy extractor explicitly if deploying behind a proxy.

For authenticated routes, call `middleware.RateLimiterMiddleware(&rate, &burst, window, middleware.UserID)` after `middleware.RequireJWT(tokens)`. The rate limiter uses the verified caller's UUIDv7. Give each route group its own middleware instance when it needs an independent budget.

An exhausted bucket returns the standard HTTP 429 error response, rate-limit headers, and `Retry-After`. Buckets are local to the process. The starter leaves the policy and route selection to each service.

## PostgreSQL authentication

Set `DATABASE_URL` to your PostgreSQL URL and `JWT_SECRET` to 32 random bytes encoded as 64 hexadecimal characters. You can generate a secret with `openssl rand -hex 32`. The app creates one shared PostgreSQL pool whenever `DATABASE_URL` is set. Set `JWT_SECRET` to enable auth routes, which receive the same shared models. Auth also requires `PASSWORD_PEPPER`, a second, different secret in the same format (`openssl rand -hex 32`). Startup validates all three settings.

Apply the schema to your configured development database before using the auth endpoints.

```sh
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 --single-transaction -f migrations/001_create_users.sql
```

Export `DATABASE_URL` in the terminal where you run the migration. Air reads it from `.env` when running the app.

| Endpoint | Input | Result |
| --- | --- | --- |
| `POST /auth/register` | JSON with `email` and `password` | HTTP 201 with the public user under `data` |
| `POST /auth/login` | JSON with `email` and `password` | HTTP 200 with `data.access_token`, `data.token_type`, and `data.expires_in` |
| `GET /auth/me` | `Authorization: Bearer <access_token>` | HTTP 200 with the authenticated user under `data` |

Registration requires a password of 15 to 128 characters. The app keys the password with `PASSWORD_PEPPER` using HMAC-SHA256, hashes the result with Argon2id and a random per-user salt, and assigns a UUIDv7 `user_id`. The pepper stays out of the database, so a leaked database alone does not allow offline password guessing. Keep the pepper safe and stable: changing or losing it makes every stored password fail to verify. Login issues a 15-minute JWT with that ID as `sub`. The JWT middleware validates the signature, issuer, audience, expiration, and subject before protected handlers run. Those handlers read the verified user ID with `middleware.UserID(c)`. Registration and login each have a separate per-IP rate limit.

## API responses

JSON responses use `status` of `OK`, `ERR`, or `WARN`. The payload is in `data`, which is `null` when there is no payload. `message` is optional. HTTP status codes still describe the outcome.

Every error response, including validation failures, uses the same shape. A failed validation returns HTTP 422:

```json
{"status":"ERR","data":{"code":"VALIDATION_FAILED","fields":[{"field":"password","code":"MIN","param":"15"}]},"message":"Unprocessable Entity"}
```

Request bodies are limited to 5 MiB. A larger body returns HTTP 413. The auth endpoints accept at most 16 KiB.

## Validate JSON requests

After decoding a JSON body into a typed request struct, call `c.Validate(&request)` to apply its `validate` tags. Echo uses the shared `go-playground/validator/v10` instance configured in `main.go`.

```go
type amountRequest struct {
	Amount *float64 `json:"amount" validate:"required,gte=1"`
}
```

Use the returned field names, rule tags, and parameters to map failures to your API's error codes for translation.

## Configuration

The service loads and validates these process environment variables before initializing the HTTP server. Defaults apply to unset variables. Blank required settings or invalid values produce a JSON error and stop startup.

| Variable             | Default | Accepted values                  |
| -------------------- | ------- | -------------------------------- |
| `PORT`               | `8080`  | Whole number from `1` to `65535` |
| `LOG_LEVEL`          | `info`  | `debug`, `info`, `warn`, `error` |
| `LOG_SAMPLE_PERCENT` | `10`    | Whole number from `0` to `100`   |
| `LOG_SQL`            | `false` | `true` or `false`                |

## Logging

The service writes structured JSON logs to stdout with Zap. Startup logs use Zap directly. HTTP server errors and Echo request logs use Zap's `zapslog` adapter and write through the same Zap core. Request logs include `route` (the matched route pattern), `request_id`, method, status, and latency.

Models and helpers return errors to their callers. Errors returned by controllers are logged by the request middleware. For an error handled locally, a controller can use:

```go
c.Logger().ErrorContext(c.Request().Context(), "failed to refresh cache", "error", err)
```

The controller logger already includes `route` and `request_id`.

Set `LOG_SQL=true` to log every database statement while debugging locally. These lines are named `sql` and ignore `LOG_LEVEL` and `LOG_SAMPLE_PERCENT`: successful statements log at debug level, statements slower than 200 ms at warning level, and failures at error level. They include the SQL text and duration but never argument values. Leave it off in production, where PostgreSQL's `log_min_duration_statement` and `pg_stat_statements` are better tools for slow queries.

Sampling applies independently to each enabled log below error level. Use `0` for error-only output or `100` to keep all logs allowed by the configured level. Error-level and higher logs always bypass sampling, including HTTP 5xx responses.
