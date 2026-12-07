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

1.  Install `otelc`.
2.  Add the Platform instrumentation modules to the
    `otel.instrumentation.go` file.
3.  Build the application using `otelc go build .`.
4.  Configure telemetry through environment variables.
5.  Run the application normally.

The Platform wrapper [`ps-otelc`](docs/ps-otelc.md)
installs `otelc` for you and fills in `otel.instrumentation.go`
(steps 1 and 2) with a single `ps-otelc pin`.

OpenTelemetry documents compile-time instrumentation as a build-time
approach that injects instrumentation into the resulting binary rather
than requiring a runtime agent.\
Reference: https://opentelemetry.io/docs/zero-code/go/compile-time/

### Instrumentation guides

Each Platform instrumentation module has its own guide under `docs/`,
covering what it records, the imports to add, and a demo application.

- [MCP clients and servers](docs/mcp.md) -- traces and metrics for
  `github.com/modelcontextprotocol/go-sdk` applications.

Tools:

- [ps-otelc](docs/ps-otelc.md) -- `otelc` wrapper that installs the
  approved `otelc` and pins the Platform modules an application uses.

### Developers do NOT need to change

Developers do **not** need to:

- Add OpenTelemetry middleware manually.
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
to identify supported packages/functions and inject instrumentation
hooks into the compiled application. General-purpose instrumentation
(OpenTelemetry SDK setup, `net/http`, `log/slog`, gRPC, databases and
more) comes from the OpenTelemetry `otelc-contrib` modules
(`go.opentelemetry.io/otelc-contrib/...`).

The important point is that instrumentation is applied **during
compilation**. The application source code does not need to be modified
to add middleware or OpenTelemetry SDK setup.

------------------------------------------------------------------------

# 3. Prerequisites

Before integrating the instrumentation, make sure the following are
available.

## 3.1 Go

**Go 1.26 or newer** (otelc v1.3.0 requires it) is required for this project.

Verify:

``` bash
go version
```

Expected:

``` text
go version go1.26.x ...
```

## 3.2 Go application

The application must be a Go module.

Verify:

``` bash
go env GOMOD
```

The command should return the path to the application's `go.mod`.

## 3.3 Network access

The first build may need access to the Go module proxy or the
organization's configured Go module repository.

------------------------------------------------------------------------

# 4. Install `otelc`

Add `otelc` as a Go tool of the application module, pinned to the
approved version:

``` bash
go get -tool go.opentelemetry.io/otelc/tool/cmd/otelc@v1.3.0
```

It is then run through the Go toolchain, with no `PATH` setup:

``` bash
go tool otelc --help
```

Alternatively, install it globally:

``` bash
go install go.opentelemetry.io/otelc/tool/cmd/otelc@v1.3.0
otelc --help
```

If a global `otelc` is not found, make sure the Go binary directory,
`$(go env GOPATH)/bin`, is on your `PATH`.

> **Recommendation:** pin the `otelc` version (the `go get -tool`
> approach records it in `go.mod`) instead of relying on `@latest`, so
> that application builds remain reproducible.

## 4.1 Platform wrapper: `ps-otelc` (recommended)

`ps-otelc` (`cmd/ps-otelc`) wraps `otelc`: it installs the approved
`otelc` version for you, and `ps-otelc pin` also adds the Platform
modules the application uses to `otel.instrumentation.go`.

``` bash
go install github.hdfcbank.com/HDFCBANK/ps-otel/cmd/ps-otelc@latest
ps-otelc pin
ps-otelc go build .
```

See the [ps-otelc guide](docs/ps-otelc.md) for installing, building,
how it picks modules, and troubleshooting.

------------------------------------------------------------------------

# 5. Add `otel.instrumentation.go`

The only application-side source file required for instrumentation is:

``` text
otel.instrumentation.go
```

The file should be placed in the Go package that is being built:

``` text
<application>
├── go.mod
├── go.sum
├── otel.instrumentation.go
├── main.go
└── ...
```

It is a `tools`-tagged file that lists the instrumentation modules to
apply as blank imports:

``` go
// This file is automatically generated by otelc pin for tracking instrumentations.
// Additional instrumentation imports may be added manually.

//go:build tools

//go:generate go tool otelc pin --generate
package tools

import (
	// Platform modules: see the guide under docs/ for each one
	_ "github.hdfcbank.com/HDFCBANK/ps-otel/instrumentation/<package>"

	// OpenTelemetry SDK setup (required)
	_ "go.opentelemetry.io/otelc-contrib/instrumentation/go.opentelemetry.io/otel/init"
)
```

Then pull the modules into `go.mod`:

``` bash
go mod tidy
```

The `tools` build tag keeps the file out of normal builds; `otelc`
reads it to decide what to instrument.

## 5.1 `otelc pin`

`otelc pin` creates and maintains the instrumentation tracking file. It
adds the `otelc-contrib` modules that match the application's
dependencies.

The intended workflow is:

``` text
Developer adds/updates instrumentation
             |
             v
       otelc pin
             |
             v
    otel.instrumentation.go
             |
             v
     otelc go build .
             |
             v
    Instrumented binary
```

The `go:generate` directive in the file is:

``` go
//go:generate go tool otelc pin --generate
```

Run:

``` bash
go generate
```

or run the pin command directly:

``` bash
go tool otelc pin --generate
```

> **Important:** `otelc pin` only knows the `otelc-contrib` modules. Use
> [`ps-otelc pin`](docs/ps-otelc.md) to add the Platform modules as well, or
> add their imports by hand from the guide under `docs/`.

------------------------------------------------------------------------

# 6. Build the application

Once `otel.instrumentation.go` has been added, build the application
using `otelc`:

``` bash
go tool otelc go build .
```

This replaces the normal:

``` bash
go build .
```

for instrumented builds. With the Platform wrapper the same build is:

``` bash
ps-otelc go build .
```

### What happens during the build?

`otelc` intercepts the Go compilation process and injects the applicable
instrumentation into the generated binary. The developer's application
source remains unchanged.

Conceptually:

``` text
                 otelc go build .
                         |
                         v
              +----------------------+
              | Go compilation       |
              +----------------------+
                         |
             +-----------+-----------+
             |                       |
             v                       v
      Standard Go code       OpenTelemetry hooks
             |                       |
             +-----------+-----------+
                         |
                         v
                 Instrumented binary
```

OpenTelemetry describes this as compile-time instrumentation using the
Go toolchain's `-toolexec` mechanism.\
Reference: https://opentelemetry.io/docs/zero-code/go/compile-time/

------------------------------------------------------------------------

# 7. Local development stack

`demo/infrastructure` runs an OpenTelemetry Collector with local
backends:

| Service | Purpose | Address |
| --- | --- | --- |
| `otel-collector` | Receives OTLP from applications | `localhost:4317` (gRPC), `localhost:4318` (HTTP) |
| `tempo` | Traces | via Grafana |
| `prometheus` | Metrics | `localhost:9090` |
| `loki` | Logs | `localhost:3100` |
| `grafana` | Dashboards and Explore | `http://localhost:3000` |

## 7.1 Start the stack

``` bash
cd demo/infrastructure
docker compose up -d
```

Verify:

``` bash
docker compose ps
```

View Collector logs:

``` bash
docker compose logs --tail 0 -f otel-collector
```

## 7.2 View telemetry in Grafana

Open `http://localhost:3000`, then:

1.  Open **Explore**.
2.  Select the Tempo, Prometheus or Loki data source.
3.  Search for your service name (`OTEL_SERVICE_NAME`).

Traces link to the HTTP request-rate metric in Prometheus and to the
logs that carry their `trace_id` in Loki.

------------------------------------------------------------------------

# 8. OpenTelemetry environment variables

OpenTelemetry defines standard environment variables for configuring SDK
behavior.

Reference:

https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/

## 8.1 Service/resource configuration

  ---------------------------------------------------------------------------------------------------------
  Variable                     Purpose                 Example
  ---------------------------- ----------------------- ----------------------------------------------------
  `OTEL_SERVICE_NAME`          Sets the `service.name` `orders-api`
                               resource attribute      

  `OTEL_RESOURCE_ATTRIBUTES`   Adds resource           `deployment.environment=dev,service.version=1.0.0`
                               attributes              

  `OTEL_SDK_DISABLED`          Disables the            `true` / `false`
                               OpenTelemetry SDK       
  ---------------------------------------------------------------------------------------------------------

Example:

``` bash
OTEL_SERVICE_NAME=orders-api
OTEL_RESOURCE_ATTRIBUTES="deployment.environment=dev,service.version=1.0.0"
```

`OTEL_SERVICE_NAME` takes precedence if `service.name` is also supplied
through `OTEL_RESOURCE_ATTRIBUTES`.

------------------------------------------------------------------------

# 9. OTLP exporter configuration

## 9.1 Common endpoint

``` text
OTEL_EXPORTER_OTLP_ENDPOINT
```

Example:

``` text
http://localhost:4318
```

For OTLP/HTTP, signal-specific paths are derived from the base endpoint.

For example:

``` text
http://localhost:4318/v1/traces
http://localhost:4318/v1/metrics
http://localhost:4318/v1/logs
```

Reference:

https://opentelemetry.io/docs/languages/sdk-configuration/otlp-exporter/

## 9.2 Signal-specific endpoints

| Variable | Purpose |
| --- | --- |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | Trace endpoint |
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | Metrics endpoint |
| `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT`  | Logs endpoint |

Example:

``` bash
OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://localhost:4318/v1/traces
OTEL_EXPORTER_OTLP_METRICS_ENDPOINT=http://localhost:4318/v1/metrics
OTEL_EXPORTER_OTLP_LOGS_ENDPOINT=http://localhost:4318/v1/logs
```

Signal-specific endpoint variables take precedence over the common
endpoint for that signal.

------------------------------------------------------------------------

# 10. Exporter selection

## Traces

``` text
OTEL_TRACES_EXPORTER
```

Supported standard values include:

| Value | Purpose |
| --- | --- |
| `otlp` | Export using OTLP |
| `zipkin` | Export using Zipkin |
| `console`  | Write traces to stdout |
| `none`  | Disable automatic trace exporting |

Example:

``` bash
OTEL_TRACES_EXPORTER=otlp
```

## Metrics

``` text
OTEL_METRICS_EXPORTER
```

Supported standard values include:

| Value | Purpose |
| --- | --- |
| `otlp` | Export using OTLP |
| `prometheus` | Prometheus exporter |
| `console`  | Write metrics to stdout |
| `none`  | Disable automatic metric exporting |

Example:

``` bash
OTEL_METRICS_EXPORTER=otlp
```

## Logs

``` text
OTEL_LOGS_EXPORTER
```

Supported standard values include:

| Value | Purpose |
| --- | --- |
| `otlp` | Export using OTLP |
| `console`  | Write logs to stdout |
| `none`  | Disable automatic log exporting |

Example:

``` bash
OTEL_LOGS_EXPORTER=otlp
```

The OpenTelemetry specification also documents `logging` as a deprecated
compatibility value. New configurations should prefer `console` where
stdout export is required.

Reference:

https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/

------------------------------------------------------------------------

# 11. Metrics export interval

The periodic metric reader uses:

``` text
OTEL_METRIC_EXPORT_INTERVAL
```

The value is specified in milliseconds. The OpenTelemetry specification
defines the default as 60,000 milliseconds.

For local testing:

``` text
OTEL_METRIC_EXPORT_INTERVAL=1000
```

This requests a 1-second interval between the start of metric export
attempts. For production, use an interval appropriate for the
application's telemetry volume and backend requirements.

------------------------------------------------------------------------

# 12. Metric export timeout

``` text
OTEL_METRIC_EXPORT_TIMEOUT
```

Example:

``` text
OTEL_METRIC_EXPORT_TIMEOUT=30000
```

The value is in milliseconds.

------------------------------------------------------------------------

# 13. Trace sampling

Trace sampling can be configured using:

``` text
OTEL_TRACES_SAMPLER
```

Common standard values include:

| Value | Description  |
| --- | --- |
| `always_on` | Sample every trace |
| `always_off` | Sample no traces |
| `traceidratio` | Sample based on a trace ID ratio |
| `parentbased_always_on` | Parent-based sampler with always-on root behavior |
| `parentbased_always_off` | Parent-based sampler with always-off root behavior |
| `parentbased_traceidratio` | Parent-based ratio sampler |

For a local development environment:

``` bash
OTEL_TRACES_SAMPLER=always_on
```

The sampling configuration should be reviewed before using high sampling
rates in production.

## 13.1 Trace sampling ratio

When using a ratio sampler:

``` text
OTEL_TRACES_SAMPLER_ARG
```

Example:

``` bash
OTEL_TRACES_SAMPLER=traceidratio
OTEL_TRACES_SAMPLER_ARG=0.10
```

This requests approximately 10% sampling.

------------------------------------------------------------------------

# 14. Propagators

OpenTelemetry context propagation can be configured using:

``` text
OTEL_PROPAGATORS
```

Common propagators include:

``` text
tracecontext
baggage
```

Example:

``` bash
OTEL_PROPAGATORS=tracecontext,baggage
```

The exact supported propagators depend on the SDK/instrumentation
implementation.

------------------------------------------------------------------------

# 15. Attribute and span limits

OpenTelemetry also supports limits such as:

``` text
OTEL_ATTRIBUTE_COUNT_LIMIT
OTEL_ATTRIBUTE_VALUE_LENGTH_LIMIT
OTEL_SPAN_ATTRIBUTE_COUNT_LIMIT
OTEL_SPAN_ATTRIBUTE_VALUE_LENGTH_LIMIT
OTEL_SPAN_EVENT_COUNT_LIMIT
OTEL_SPAN_LINK_COUNT_LIMIT
```

These can be useful when controlling telemetry size and cardinality.

Example:

``` bash
OTEL_SPAN_ATTRIBUTE_COUNT_LIMIT=128
```

Refer to the OpenTelemetry environment-variable specification for the
complete set of limits.

------------------------------------------------------------------------

# 16. Compile-time instrumentation selection

The Go compile-time instrumentation supports runtime enable/disable
controls for instrumentation packages. The hooks are still present in
the binary, but each instrumentation can be gated at runtime.

## Enable instrumentation

``` text
OTEL_GO_ENABLED_INSTRUMENTATIONS
```

When set, only the listed instrumentations run:

``` bash
OTEL_GO_ENABLED_INSTRUMENTATIONS=nethttp,grpc
```

## Disable instrumentation

``` text
OTEL_GO_DISABLED_INSTRUMENTATIONS
```

Example:

``` bash
OTEL_GO_DISABLED_INSTRUMENTATIONS=runtimemetrics
```

Each Platform guide under `docs/` lists the keys of its
instrumentation. Names are compared case-insensitively.

Reference:

https://github.com/open-telemetry/opentelemetry-go-compile-instrumentation

------------------------------------------------------------------------

# 17. OpenTelemetry log level

For troubleshooting the instrumentation itself:

``` text
OTEL_LOG_LEVEL
```

Common values:

``` text
debug
info
warn
error
```

Example:

``` bash
OTEL_LOG_LEVEL=debug
```

Recommended usage:

-   `debug` -- local troubleshooting
-   `info` -- normal development/operational visibility
-   `warn` -- reduced logging
-   `error` -- errors only

The instrumentation's own logging is off unless this variable is set,
and it is written to stderr. Avoid leaving verbose debug logging enabled
in production unless required for troubleshooting.

------------------------------------------------------------------------

# 18. Recommended local configuration

A useful local configuration against `demo/infrastructure` is:

``` text
OTEL_SERVICE_NAME=<service-name>
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
OTEL_LOG_LEVEL=info
OTEL_TRACES_EXPORTER=otlp
OTEL_METRICS_EXPORTER=otlp
OTEL_LOGS_EXPORTER=otlp
OTEL_METRIC_EXPORT_INTERVAL=1000
```

For production, environment values should be supplied by the deployment
platform rather than hard-coded into the application.

------------------------------------------------------------------------

# 19. Common metrics

These come from the `otelc-contrib` modules rather than the Platform
modules; the Platform guides document their own metrics.

## 19.1 Runtime metrics

The `otel/init` module starts the Go runtime metrics instrumentation
(goroutines, memory, GC and scheduler metrics). Disable it with
`OTEL_GO_DISABLED_INSTRUMENTATIONS=runtimemetrics`.

## 19.2 HTTP metrics

The `net/http/otelchttp/server` module records, per the HTTP semantic
conventions:

- `http.server.request.duration` -- request duration, with
  `http.request.method`, `http.response.status_code` and `http.route`
- `http.server.active_requests`
- `http.server.request.body.size`
- `http.server.response.body.size`

------------------------------------------------------------------------

# 20. Application changes that are NOT required

Developers do not need to add code similar to:

``` go
otel.SetTracerProvider(...)
```

or:

``` go
otel.SetMeterProvider(...)
```

or:

``` go
http.Handle("/", otelhttp.NewHandler(...))
```

or manually initialize an OpenTelemetry exporter.

The Platform modules and the `otelc` build process are responsible for
injecting the required instrumentation.

------------------------------------------------------------------------

# 21. CI/CD integration

The same build process should be used in CI/CD.

Example:

``` bash
go tool otelc go build .
```

With `otelc` recorded as a Go tool in `go.mod`, CI uses the pinned
version automatically. The production runtime environment should provide
the OpenTelemetry configuration.

Example:

``` text
OTEL_SERVICE_NAME=<service-name>
OTEL_EXPORTER_OTLP_ENDPOINT=<collector-endpoint>
OTEL_TRACES_EXPORTER=otlp
OTEL_METRICS_EXPORTER=otlp
OTEL_LOGS_EXPORTER=otlp
```

### CI/CD recommendation

Do not depend on a developer's local global installation of `otelc`.
The CI pipeline should use the `otelc` version pinned in `go.mod`, or
otherwise provide the approved version explicitly. `ps-otelc go build .`
also works in CI and always uses the approved `otelc` version; keep
running `ps-otelc pin` locally and commit its result, so CI builds use
the reviewed `otel.instrumentation.go`.

------------------------------------------------------------------------

# 22. Troubleshooting

## 22.1 `otelc` command not found

Prefer `go tool otelc`, which needs no `PATH` setup. For a global
install, check:

``` bash
go env GOPATH
```

Then verify that `<gopath>/bin/otelc` exists and add the Go binary
directory to `PATH`.

## 22.2 No telemetry is visible

Check the following:

1.  The application was built with `otelc go build .`, not only
    `go build .`.
2.  `otel.instrumentation.go` imports `otel/init` and the Platform
    module(s).
3.  `OTEL_SERVICE_NAME` is set.
4.  The exporter for the signal (`OTEL_TRACES_EXPORTER`,
    `OTEL_METRICS_EXPORTER`, `OTEL_LOGS_EXPORTER`) is `otlp`.
5.  `OTEL_EXPORTER_OTLP_ENDPOINT` points to the Collector.
6.  The Collector is running and its logs show received telemetry.
7.  The instrumentation has not been switched off through
    `OTEL_GO_DISABLED_INSTRUMENTATIONS`.

Run:

``` bash
docker compose ps
docker compose logs --tail 0 -f otel-collector
```

For metrics, reduce the export interval while testing:

``` text
OTEL_METRIC_EXPORT_INTERVAL=1000
```

## 22.3 Instrumentation is not being applied

Verify that `otel.instrumentation.go` contains the Platform imports from
the relevant guide under `docs/`, then rebuild with:

``` bash
go tool otelc go build .
```

Do not use only `go build .` when testing compile-time instrumentation.

## 22.4 Instrumentation disappears after regeneration

If `otel.instrumentation.go` is regenerated using `otelc pin`, verify
that the Platform instrumentation imports are still present, or run
`ps-otelc pin`, which adds any that are missing.

## 22.5 Build takes significantly longer

Compile-time instrumentation performs additional work during the build
because `otelc` intercepts compilation and applies instrumentation
rules. A longer build time is expected, particularly on the first
instrumented build or after dependency/cache changes.

------------------------------------------------------------------------

# 23. References

1.  OpenTelemetry Go compile-time instrumentation\
    https://opentelemetry.io/docs/zero-code/go/compile-time/

2.  OpenTelemetry SDK environment variables\
    https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/

3.  OpenTelemetry OTLP exporter configuration\
    https://opentelemetry.io/docs/languages/sdk-configuration/otlp-exporter/

4.  OpenTelemetry Protocol exporter specification\
    https://opentelemetry.io/docs/specs/otel/protocol/exporter/

5.  OpenTelemetry Go compile-time instrumentation repository\
    https://github.com/open-telemetry/opentelemetry-go-compile-instrumentation

6.  OpenTelemetry Go compile-time instrumentations (otelc-contrib)\
    https://github.com/open-telemetry/opentelemetry-go-compile-contrib

------------------------------------------------------------------------

# 24. Platform Solution Team -- Maintainer Information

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
