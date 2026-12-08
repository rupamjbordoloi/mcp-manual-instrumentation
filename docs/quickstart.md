# Quick start -- MCP demo

Run the MCP demo end to end: build `ps-otelc`, generate the
instrumentation file, build and run the demo server and client, send
some tool calls, and look at the telemetry in Grafana.

All commands start from the repository root. You need Go 1.26 or newer
and Podman (or Docker) with Compose. For details on each step, see the
[main README](../README.md), the [ps-otelc guide](ps-otelc.md) and the
[MCP guide](mcp.md).

------------------------------------------------------------------------

## 1. Build `ps-otelc`

``` bash
cd cmd/ps-otelc
go install .
cd ../..
ps-otelc version
```

`cmd/ps-otelc` is its own Go module (the repository root has no
`go.mod`), so the install runs in that directory. This installs
`ps-otelc` to `$(go env GOPATH)/bin`, which must be on
your `PATH`. The first run downloads and caches the approved `otelc`
version, so `ps-otelc version` should print `otelc version v1.3.0`.

------------------------------------------------------------------------

## 2. Start the services

``` bash
cd demo/infrastructure
podman compose up -d
```

This starts the OpenTelemetry Collector, Tempo, Prometheus, Loki and
Grafana. With Docker, use `docker compose up -d`.

------------------------------------------------------------------------

## 3. Build and run the server

``` bash
cd demo/app/mcp/server
ps-otelc pin
ps-otelc go build -o mcp-server .

OTEL_SERVICE_NAME=mcp-server \
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 \
OTEL_METRIC_EXPORT_INTERVAL=1000 \
./mcp-server
```

`ps-otelc pin` generates `otel.instrumentation.go` and adds the MCP
server instrumentation. The demo already contains the file, so here it
only checks it; for your own application, run it once in the directory
that contains `go.mod`. The server listens on `:8080`.

> **Note:** set `OTEL_EXPORTER_OTLP_ENDPOINT` with `http://`. Without it
> the exporter uses `https://localhost:4318`, the local collector only
> speaks plain HTTP, and every export fails silently: the app works but
> nothing reaches Grafana. Add `OTEL_LOG_LEVEL=debug` to see export
> errors.

------------------------------------------------------------------------

## 4. Build and run the client

In a second terminal:

``` bash
cd demo/app/mcp/client
ps-otelc pin
ps-otelc go build -o mcp-client .

OTEL_SERVICE_NAME=mcp-client \
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 \
./mcp-client
```

`ps-otelc pin` adds the MCP client instrumentation here. The client
connects to the server on `:8080` and accepts tool calls on `:8090`.

------------------------------------------------------------------------

## 5. Test

### 5.1 Single tool call

``` bash
curl -X POST http://localhost:8090/call \
  -H "Content-Type: application/json" \
  -d '{"tools": [{"tool": "greet", "args": {"name": "HDFC"}}]}'
```

### 5.2 Another single tool call

``` bash
curl -X POST http://localhost:8090/call \
  -H "Content-Type: application/json" \
  -d '{"tools": [{"tool": "bye", "args": {"name": "HDFC"}}]}'
```

### 5.3 Multiple tool calls

``` bash
curl -X POST http://localhost:8090/call \
  -H "Content-Type: application/json" \
  -d '{"tools": [
        {"tool": "greet", "args": {"name": "HDFC"}},
        {"tool": "bye", "args": {"name": "HDFC"}}
  ]}'
```

------------------------------------------------------------------------

## 6. View traces in Grafana

Open Grafana at <http://localhost:3000>.

- **Traces:** Explore, then Tempo, then search for service `mcp-client`
  or `mcp-server`.
- **Metrics:** Explore, then Prometheus, then query the `mcp_*` metrics.
- **Logs:** the MCP demo does not export logs, so Loki stays empty.
  Instead, check the server console: in an instrumented build each
  `greet:` / `bye:` line ends with `trace_id=... span_id=...`, the IDs
  of the tool span in Tempo.

Each tool-call request is its own trace. The client session
(`mcp.session`, with `initialize` and the shutdown) is a separate trace
that ends when the client stops. See the [MCP guide](mcp.md), sections
7 and 8.

------------------------------------------------------------------------

## 7. Run the test cases

``` bash
cd instrumentation
go test -cover ./...
```

and for `ps-otelc`:

``` bash
cd cmd/ps-otelc
go test -cover ./...
```

------------------------------------------------------------------------

## 8. Stop the services

``` bash
cd demo/infrastructure
podman compose down
```
