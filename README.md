# Go Applications -- OpenTelemetry Compile-Time Auto-Instrumentation

> **Audience:** Go developers adding OpenTelemetry to their services\
> **Owner:** Platform Solution Team\
> **Status:** Developer Integration Guide

------------------------------------------------------------------------

## 1. Overview

The Platform Solution Team provides Go instrumentation modules that add
OpenTelemetry to applications at **compile time**.

The solution is built on the OpenTelemetry Go compile-time
instrumentation tool, `otelc`. `otelc` wraps the normal Go build process
and injects instrumentation into the application binary during
compilation. This means developers do **not** need to add OpenTelemetry
middleware, tracer, meter or logger initialization, or other runtime
instrumentation code to their application.

The developer integration is intentionally lightweight:

1.  Install the Platform CLI, [`ps-otelc`](docs/ps-otelc.md#install).
2.  Run `ps-otelc pin` to generate `otel.instrumentation.go`.
3.  Build the application using `ps-otelc go build .`.
4.  Configure telemetry through environment variables.
5.  Run the application normally.

`ps-otelc` runs the approved `otelc` version for you; `otelc` itself
does not need to be installed.

Reference: https://opentelemetry.io/docs/zero-code/go/compile-time/

### Documentation

| Document | What it covers |
| --- | --- |
| [Quick start](docs/quickstart.md) | Build `ps-otelc`, run the MCP demo server and client with the local stack, send tool calls and view the telemetry in Grafana. |
| [ps-otelc guide](docs/ps-otelc.md) | Installing `ps-otelc`, `ps-otelc pin` and `ps-otelc go build`, how modules are picked, building the CLI, troubleshooting. |
| [MCP guide](docs/mcp.md) | Instrumentation for `github.com/modelcontextprotocol/go-sdk` clients and servers: imports, demo, traces, metrics, runtime control, troubleshooting. |
| [MCP Confluence page](docs/confluence-mcp.md) | The MCP guide as a single page to paste into Confluence (Insert, Markup, Markdown). |

This README covers only what applies to every Platform module. Step by
step setup, build, demo, trace examples and module troubleshooting are
in the documents above.

### Developers do NOT need to change

Developers do **not** need to:

- Add OpenTelemetry middleware manually, such as
  `otelhttp.NewHandler(...)`.
- Add `otel.SetTracerProvider(...)`, `otel.SetMeterProvider(...)` or
  `global.SetLoggerProvider(...)`.
- Add manual OpenTelemetry exporter initialization.
- Modify existing business logic.
- Add runtime instrumentation agents.

The compile-time instrumentation provided by `otelc` and the Platform
modules handles these changes during the build process.

------------------------------------------------------------------------

# 2. How the solution works

The instrumentation has two parts.

### 2.1 Platform instrumentation modules

The Platform Solution Team provides instrumentation packages in the
`github.hdfcbank.com/HDFCBANK/ps-otel/instrumentation` module (the
`instrumentation/` directory of this repository). Each package contains
`otelc` rules (`*.otelc.yaml`) and the hook code they inject.

### 2.2 OpenTelemetry `otelc`

`otelc` uses the Go toolchain's compile-time instrumentation mechanism
(`-toolexec`) to identify supported packages/functions and inject
instrumentation hooks into the compiled application. General-purpose
instrumentation (OpenTelemetry SDK setup, `net/http`, `log/slog`, gRPC,
databases and more) comes from the OpenTelemetry `otelc-contrib` modules
(`go.opentelemetry.io/otelc-contrib/...`,
https://github.com/open-telemetry/opentelemetry-go-compile-contrib).

Developers do not run `otelc` directly: the Platform CLI, `ps-otelc`,
runs the approved `otelc` release and adds the Platform modules on top.

The important point is that instrumentation is applied **during
compilation**. The application source code does not need to be modified
to add middleware or OpenTelemetry SDK setup.

------------------------------------------------------------------------

# 3. Prerequisites

- **Go 1.26 or newer** (otelc v1.3.0 requires it). Check with
  `go version`.
- The application is a **Go module**: `go env GOMOD` returns the path
  to its `go.mod`.
- **Network access** to the Go module proxy or the organization's
  configured Go module repository, and to `github.hdfcbank.com`.
- Each Platform module may add its own requirements (for example a
  minimum library version); see its guide.

------------------------------------------------------------------------

# 4. Local development stack

`demo/infrastructure` runs an OpenTelemetry Collector with local
backends:

| Service | Purpose | Address |
| --- | --- | --- |
| `otel-collector` | Receives OTLP from applications | `localhost:4317` (gRPC), `localhost:4318` (HTTP) |
| `tempo` | Traces | via Grafana |
| `prometheus` | Metrics | `localhost:9090` |
| `loki` | Logs | `localhost:3100` |
| `grafana` | Dashboards and Explore | `http://localhost:3000` |

Starting it, running the demo and finding the telemetry in Grafana are
covered in the [quick start](docs/quickstart.md).

------------------------------------------------------------------------

# 5. Configuration

The instrumented application is configured only through the standard
OpenTelemetry environment variables. The full list, defaults and
allowed values are in the official documentation:

- SDK environment variables (service name, resource attributes,
  exporters, sampling, propagators, limits, log level):
  https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/
- OTLP exporter (endpoints, protocol, headers, timeouts):
  https://opentelemetry.io/docs/languages/sdk-configuration/otlp-exporter/
- Enabling and disabling individual instrumentations
  (`OTEL_GO_ENABLED_INSTRUMENTATIONS`,
  `OTEL_GO_DISABLED_INSTRUMENTATIONS`):
  https://github.com/open-telemetry/opentelemetry-go-compile-instrumentation

Example values for the local stack are in the
[quick start](docs/quickstart.md).

Platform-specific notes:

- Each Platform module has an instrumentation key, listed in its guide
  (for example `MCP`). Add it to `OTEL_GO_DISABLED_INSTRUMENTATIONS` to
  switch the module off without rebuilding. Names are compared
  case-insensitively.
- The instrumentation's own logging is off unless `OTEL_LOG_LEVEL` is
  set, and it is written to stderr. Use `debug` only for
  troubleshooting.
- `OTEL_METRIC_EXPORT_INTERVAL=1000` is for local testing; the default
  is 60 seconds.
- In production, the deployment platform supplies these values; do not
  hard-code them in the application.

------------------------------------------------------------------------

# 6. Common metrics

Besides the metrics of each Platform module (see its guide), the
`otelc-contrib` modules record:

- **Go runtime metrics** (goroutines, memory, GC, scheduler), started by
  the `otel/init` module. Switch off with
  `OTEL_GO_DISABLED_INSTRUMENTATIONS=runtimemetrics`. Reference:
  https://opentelemetry.io/docs/specs/semconv/runtime/go-metrics/
- **HTTP server metrics** (`http.server.request.duration`,
  `http.server.active_requests`, `http.server.request.body.size`,
  `http.server.response.body.size`), recorded by the
  `net/http/otelchttp/server` module. Reference:
  https://opentelemetry.io/docs/specs/semconv/http/http-metrics/

------------------------------------------------------------------------

# 7. CI/CD integration

Use the same build in CI/CD. Install `ps-otelc` in the pipeline, pinned
to a released version, and build with it:

``` bash
go install github.hdfcbank.com/HDFCBANK/ps-otel/cmd/ps-otelc@<version>
ps-otelc go build .
```

Run `ps-otelc pin` locally and commit its result, so CI builds use the
reviewed `otel.instrumentation.go`; CI only runs `ps-otelc go build`.
`ps-otelc` always runs the approved `otelc` version, so CI does not need
its own `otelc` setup. The runtime environment provides the `OTEL_*`
configuration (section 5).

------------------------------------------------------------------------

# 8. Troubleshooting

- `ps-otelc` problems (command not found, a Platform module not added):
  [ps-otelc guide](docs/ps-otelc.md#troubleshooting).
- No traces or metrics visible:
  [MCP Confluence page, section 9](docs/confluence-mcp.md#9-troubleshooting).
- MCP spans missing or misplaced, `_OTHER` tool names:
  [MCP troubleshooting](docs/mcp.md#11-troubleshooting).

## Build takes significantly longer

Compile-time instrumentation performs additional work during the build
because `otelc` (run by `ps-otelc`) intercepts compilation and applies
instrumentation rules. A longer build time is expected, particularly on
the first instrumented build or after dependency/cache changes.

------------------------------------------------------------------------

# 9. Platform Solution Team -- Maintainer Information

|  |  |
| --- | --- |
|  Instrumentation owner           | Platform Solution Team |
|  Instrumentation module          | `github.hdfcbank.com/HDFCBANK/ps-otel/instrumentation` |
|  Approved `otelc` version        | `v1.3.0` |
|  Wrapper CLI                     | `github.hdfcbank.com/HDFCBANK/ps-otel/cmd/ps-otelc` |
|  Approved OpenTelemetry version  | `[TBD]` |
|  Collector endpoint              | `[TBD]` |
|  Grafana URL                     | `[TBD]` |
|  Support channel                 | `[TBD]` |
|  Repository                      | `[TBD]` |
