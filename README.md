# starter-echo

A minimal HTTP service using Go 1.25 or newer and Echo v5.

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

Copy `.air.toml`, `.gitignore`, `AGENTS.md`, `README.md`, `main.go`, `server.go`, `go.mod`, `go.sum`, and the `internal/` directory into the new repository. From that repository, set its module path.

```sh
go mod edit -module=github.com/your-org/your-service
```

Update Go imports that begin with `starter-echo/` to use the new module path. Update the README with the service's name and purpose, and keep `AGENTS.md` at the root.

## Layout

- `main.go` loads configuration and wires application dependencies.
- `server.go` runs the HTTP server and coordinates graceful shutdown.
- `internal/background/` runs detached jobs and drains them at shutdown.
- `internal/config/` loads and validates startup settings from the environment.
- `internal/controller/` contains Echo handlers.
- `internal/helper/` is for shared utilities.
- `internal/model/` is for domain types.
- `internal/database/` is for database settings and connection setup.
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

## API responses

JSON responses use `status` of `OK`, `ERR`, or `WARN`. The payload is in `data`, which is `null` when there is no payload. `message` is optional. HTTP status codes still describe the outcome.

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

## Logging

The service writes structured JSON logs to stdout with Zap. Startup logs use Zap directly. HTTP server errors and Echo request logs use Zap's `zapslog` adapter and write through the same Zap core. Request logs include `route` (the matched route pattern), `request_id`, method, status, and latency.

Models and helpers return errors to their callers. Errors returned by controllers are logged by the request middleware. For an error handled locally, a controller can use:

```go
c.Logger().ErrorContext(c.Request().Context(), "failed to refresh cache", "error", err)
```

The controller logger already includes `route` and `request_id`.

Sampling applies independently to each enabled log below error level. Use `0` for error-only output or `100` to keep all logs allowed by the configured level. Error-level and higher logs always bypass sampling, including HTTP 5xx responses.
