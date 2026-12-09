# starter-echo

A minimal HTTP service using Go 1.25 or newer and Echo v5.

## Start a new repository

Copy `.gitignore`, `AGENTS.md`, `README.md`, `main.go`, `go.mod`, `go.sum`, and the `internal/` directory into the new repository. From that repository, set its module path.

```sh
go mod edit -module=github.com/your-org/your-service
```

Update imports in `main.go` that begin with `starter-echo/` to use the new module path. Update the README with the service's name and purpose, and keep `AGENTS.md` at the root.

## Layout

- `main.go` wires the HTTP server, routes, and middleware.
- `internal/clock/` provides a `Clock` interface for UTC timestamps that tests can replace.
- `internal/config/` loads and validates startup settings from the environment.
- `internal/controller/` contains Echo handlers.
- `internal/helper/` is for shared utilities.
- `internal/model/` is for domain types.
- `internal/database/` is for database settings and connection setup.
- `internal/logging/` owns Zap setup, sampling, and request logging.

## Validate JSON requests

After decoding a JSON body into a typed request struct, call `c.Validate(&request)` to apply its `validate` tags. Echo uses the shared `go-playground/validator/v10` instance configured in `main.go`.

```go
type amountRequest struct {
	Amount *float64 `json:"amount" validate:"required,gte=1"`
}
```

Use the returned field names, rule tags, and parameters to map failures to your API's error codes for translation.

## Configuration

The service loads and validates these process environment variables before initializing the HTTP server. Defaults apply to unset variables. Blank or invalid values produce a JSON error and stop startup.

| Variable | Default | Accepted values |
| --- | --- | --- |
| `PORT` | `8080` | Whole number from `1` to `65535` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_SAMPLE_PERCENT` | `10` | Whole number from `0` to `100` |

## Logging

The service writes structured JSON logs to stdout with Zap. Startup logs use Zap directly. HTTP server errors and Echo request logs use Zap's `zapslog` adapter and write through the same Zap core. Request logs include `route` (the matched route pattern), `request_id`, method, status, and latency.

Models and helpers return errors to their callers. Errors returned by controllers are logged by the request middleware. For an error handled locally, a controller can use:

```go
c.Logger().ErrorContext(c.Request().Context(), "failed to refresh cache", "error", err)
```

The controller logger already includes `route` and `request_id`.

Sampling applies independently to each enabled log below error level. Use `0` for error-only output or `100` to keep all logs allowed by the configured level. Error-level and higher logs always bypass sampling, including HTTP 5xx responses.

## Clock

For a request or batch that needs the same timestamp throughout, read the time once and pass the result to its operations. Code that records timestamps, such as `created_at` fields, can accept a `clock.Clock`: pass `clock.System{}` in the service and `clock.Func` with a fixed time in tests.

Use Go's standard `time` package for deadlines, expiry checks, and elapsed-time measurements, because `clock.Clock` values carry no monotonic reading.

## Run locally

```sh
go run .
```

```sh
curl -i http://localhost:8080/health
```

`GET /health` returns HTTP 200 and `{"status":"ok"}`.
