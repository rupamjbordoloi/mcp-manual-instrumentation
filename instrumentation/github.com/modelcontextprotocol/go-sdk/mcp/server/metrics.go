package server

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otelc-contrib/pkg/runtime"
)

const (
	// otherAttrValue replaces any client-controlled attribute value that is
	// not on a known, bounded list, so a client cannot inflate metric
	// cardinality by sending arbitrary strings.
	otherAttrValue = "_OTHER"

	methodResourcesRead = "resources/read"
)

var (
	// durationBuckets are the bucket boundaries the MCP semantic conventions
	// recommend for duration histograms. See
	// https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/mcp.md#metrics
	durationBuckets = []float64{0.01, 0.02, 0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 30, 60, 120, 300}

	// messageSizeBuckets cover 64 B to 4 MiB.
	messageSizeBuckets = []float64{
		64, 128, 256, 512, 1024, 2048, 4096, 8192, 16384, 32768,
		65536, 131072, 262144, 524288, 1048576, 4194304,
	}
)

// serverMetrics groups every instrument this package records. Instruments
// that fail to build are replaced by no-ops, so recording code never needs
// nil checks.
type serverMetrics struct {
	// MCP semantic-convention metric.
	operationDuration metric.Float64Histogram // mcp.server.operation.duration

	// Tool execution.
	toolInvocationTotal    metric.Int64Counter     // mcp.tool.invocation.total
	toolInvocationSuccess  metric.Int64Counter     // mcp.tool.invocation.success
	toolInvocationFailure  metric.Int64Counter     // mcp.tool.invocation.failure
	toolInvocationDuration metric.Float64Histogram // mcp.tool.invocation.duration
	toolRequestSize        metric.Int64Histogram   // mcp.tool.request.message.size
	toolResponseSize       metric.Int64Histogram   // mcp.tool.response.message.size

	// Session lifecycle.
	sessionCreated  metric.Int64Counter       // mcp.session.created
	sessionClosed   metric.Int64Counter       // mcp.session.closed
	sessionActive   metric.Int64UpDownCounter // mcp.session.active
	sessionRequest  metric.Int64Counter       // mcp.session.request
	sessionDuration metric.Float64Histogram   // mcp.session.duration

	// Protocol layer. HTTP-level request counts, status codes and body sizes
	// come from otelc-contrib's net/http server instrumentation.
	serverError metric.Int64Counter // mcp.server.error

	// Agentic accounting.
	resourceReads metric.Int64Counter // mcp.resource.reads.total
}

// metrics returns the instruments, creating them on first use. The meter is
// resolved then rather than at start-up so the runtime has had the chance to
// install its MeterProvider first.
var metrics = sync.OnceValue(func() *serverMetrics {
	meter := otel.GetMeterProvider().Meter(
		instrumentationName,
		metric.WithInstrumentationVersion(runtime.ModuleVersion()),
	)

	logger.Info("MCP server metric instrumentation initialized")

	return newServerMetrics(meter)
})

func newServerMetrics(meter metric.Meter) *serverMetrics {
	return &serverMetrics{
		operationDuration: floatHistogram(meter, "mcp.server.operation.duration", "s",
			"MCP request or notification duration as observed on the receiver from the time it was received until the result or ack is sent.",
			durationBuckets),

		toolInvocationTotal: counter(meter, "mcp.tool.invocation.total", "{invocation}",
			"Number of MCP tool invocations, successful or not."),
		toolInvocationSuccess: counter(meter, "mcp.tool.invocation.success", "{invocation}",
			"Number of MCP tool invocations that completed without a protocol error or an isError result."),
		toolInvocationFailure: counter(meter, "mcp.tool.invocation.failure", "{invocation}",
			"Number of MCP tool invocations that failed, either with a protocol error or an isError result."),
		toolInvocationDuration: floatHistogram(meter, "mcp.tool.invocation.duration", "s",
			"Duration of MCP tool execution on the server.",
			durationBuckets),
		toolRequestSize: intHistogram(meter, "mcp.tool.request.message.size", "By",
			"Size in bytes of a tools/call request's arguments, as received over the wire.",
			messageSizeBuckets),
		toolResponseSize: intHistogram(meter, "mcp.tool.response.message.size", "By",
			"Size in bytes of a tools/call response as returned by the tool handler, JSON-encoded.",
			messageSizeBuckets),

		sessionCreated: counter(meter, "mcp.session.created", "{session}",
			"Number of MCP sessions created on the server."),
		sessionClosed: counter(meter, "mcp.session.closed", "{session}",
			"Number of MCP sessions closed on the server."),
		sessionActive: upDownCounter(meter, "mcp.session.active", "{session}",
			"Number of MCP sessions currently active on the server."),
		sessionRequest: counter(meter, "mcp.session.request", "{request}",
			"Number of MCP requests handled, excluding notifications, by method."),
		sessionDuration: floatHistogram(meter, "mcp.session.duration", "s",
			"The duration of the MCP session as observed on the MCP server.",
			durationBuckets),

		serverError: counter(meter, "mcp.server.error", "{error}",
			"Number of MCP requests, of any method, that failed with a protocol error or an isError result."),

		resourceReads: counter(meter, "mcp.resource.reads.total", "{read}",
			"Number of MCP resources/read requests."),
	}
}

func counter(meter metric.Meter, name, unit, description string) metric.Int64Counter {
	c, err := meter.Int64Counter(name, metric.WithUnit(unit), metric.WithDescription(description))
	if err != nil {
		logger.Error("failed to create metric instrument", "name", name, "error", err)
		return noop.Int64Counter{}
	}

	return c
}

func upDownCounter(meter metric.Meter, name, unit, description string) metric.Int64UpDownCounter {
	c, err := meter.Int64UpDownCounter(name, metric.WithUnit(unit), metric.WithDescription(description))
	if err != nil {
		logger.Error("failed to create metric instrument", "name", name, "error", err)
		return noop.Int64UpDownCounter{}
	}

	return c
}

func floatHistogram(meter metric.Meter, name, unit, description string, buckets []float64) metric.Float64Histogram {
	h, err := meter.Float64Histogram(
		name,
		metric.WithUnit(unit),
		metric.WithDescription(description),
		metric.WithExplicitBucketBoundaries(buckets...),
	)
	if err != nil {
		logger.Error("failed to create metric instrument", "name", name, "error", err)
		return noop.Float64Histogram{}
	}

	return h
}

func intHistogram(meter metric.Meter, name, unit, description string, buckets []float64) metric.Int64Histogram {
	h, err := meter.Int64Histogram(
		name,
		metric.WithUnit(unit),
		metric.WithDescription(description),
		metric.WithExplicitBucketBoundaries(buckets...),
	)
	if err != nil {
		logger.Error("failed to create metric instrument", "name", name, "error", err)
		return noop.Int64Histogram{}
	}

	return h
}

// ---- Bounded attribute values ----
//
// Tool names and protocol versions are chosen by the client. Using them
// verbatim as metric attributes would let any client create unbounded time
// series, so both are checked against a known set first. (Traces are not
// affected; span attributes are not aggregated.)

var (
	// registeredTools holds every tool name ever added to a server in this
	// process; see BeforeServerAddTool/AfterServerAddTool.
	registeredTools sync.Map // map[string]struct{}

	// knownProtocolVersions guards mcp.protocol.version against an
	// unbounded value from the client. It is the set of versions the SDK the
	// application is built with supports, so it follows SDK upgrades.
	knownProtocolVersions = sync.OnceValue(func() map[string]struct{} {
		versions := mcp.SupportedProtocolVersions()
		known := make(map[string]struct{}, len(versions))

		for _, v := range versions {
			known[v] = struct{}{}
		}

		return known
	})
)

func registerTool(name string) {
	registeredTools.Store(name, struct{}{})
}

// metricToolName returns name if it is a registered tool, otherwise _OTHER.
func metricToolName(name string) string {
	if _, ok := registeredTools.Load(name); ok {
		return name
	}

	return otherAttrValue
}

// metricProtocolVersion returns version if the SDK supports it, otherwise
// _OTHER. An empty version stays empty so the attribute is omitted.
func metricProtocolVersion(version string) string {
	if version == "" {
		return ""
	}

	if _, ok := knownProtocolVersions()[version]; ok {
		return version
	}

	return otherAttrValue
}

// withErrorType returns attrs plus error.type when errType is set. It never
// mutates attrs' backing array, so callers can reuse the input slice.
func withErrorType(attrs []attribute.KeyValue, errType string) []attribute.KeyValue {
	if errType == "" {
		return attrs
	}

	return append(attrs[:len(attrs):len(attrs)], attribute.String(attrErrorType, errType))
}

// ---- Protocol operations: duration, resource reads, tokens ----

// operationObservation measures one inbound MCP request handled by
// serverProtocolMiddleware. It is created just before the handler runs and
// ended right after, so tracing and metrics observe the same window.
type operationObservation struct {
	start    time.Time
	method   string
	toolName string // already bounded via metricToolName; empty unless tools/call
	attrs    []attribute.KeyValue
}

func beginOperation(method, toolName, protocolVersion string, overHTTP bool) operationObservation {
	attrs := make([]attribute.KeyValue, 0, 6)
	attrs = append(attrs, attribute.String(attrMCPMethodName, method))

	if v := metricProtocolVersion(protocolVersion); v != "" {
		attrs = append(attrs, attribute.String(attrMCPProtocolVersion, v))
	}

	tool := ""
	if method == "tools/call" && toolName != "" {
		tool = metricToolName(toolName)
		attrs = append(attrs,
			attribute.String(attrGenAIToolName, tool),
			attribute.String(attrGenAIOperationName, genAIOperationExecuteTool),
		)
	}

	if overHTTP {
		attrs = append(attrs,
			attribute.String(attrNetworkTransport, "tcp"),
			attribute.String(attrNetworkProtocolName, "http"),
		)
	}

	return operationObservation{start: time.Now(), method: method, toolName: tool, attrs: attrs}
}

// end records mcp.server.operation.duration, mcp.session.request, and, on
// failure, mcp.server.error — all for any method, not just tools/call. For
// the methods that have one, it also records mcp.resource.reads.total and
// mcp.tokens.consumed. errType is "" on success (see resultErrorType).
func (o operationObservation) end(ctx context.Context, errType string) {
	m := metrics()

	m.operationDuration.Record(ctx, time.Since(o.start).Seconds(),
		metric.WithAttributes(withErrorType(o.attrs, errType)...))

	m.sessionRequest.Add(ctx, 1, metric.WithAttributes(attribute.String(attrMCPMethodName, o.method)))

	if errType != "" {
		m.serverError.Add(ctx, 1, metric.WithAttributes(
			attribute.String(attrMCPMethodName, o.method),
			attribute.String(attrErrorType, errType),
		))
	}

	if o.method == methodResourcesRead {
		m.resourceReads.Add(ctx, 1, metric.WithAttributes(withErrorType(nil, errType)...))
	}
}

// ---- Tool execution: invocations, duration, errors, message size ----

// toolObservation measures one (*Server).callTool invocation, from
// BeforeCallTool to AfterCallTool.
type toolObservation struct {
	start       time.Time
	name        string // already bounded via metricToolName
	requestSize int64  // bytes of the raw tools/call arguments
}

// beginToolObservation starts a toolObservation. requestSize should be
// len(req.Params.Arguments) — the raw wire bytes of the call's arguments —
// captured in BeforeCallTool before the handler runs.
func beginToolObservation(name string, requestSize int64) toolObservation {
	return toolObservation{start: time.Now(), name: metricToolName(name), requestSize: requestSize}
}

// end records mcp.tool.invocation.total/.success/.failure,
// mcp.tool.invocation.duration, and mcp.tool.{request,response}.message.size.
// A tool fails either by returning a Go/JSON-RPC error or by returning a
// result with isError=true.
func (o toolObservation) end(ctx context.Context, res *mcp.CallToolResult, err error) {
	m := metrics()

	errType := resultErrorType(res, err)
	opts := metric.WithAttributes(withErrorType(
		[]attribute.KeyValue{attribute.String(attrGenAIToolName, o.name)},
		errType,
	)...)

	m.toolInvocationTotal.Add(ctx, 1, opts)
	m.toolInvocationDuration.Record(ctx, time.Since(o.start).Seconds(), opts)

	if errType != "" {
		m.toolInvocationFailure.Add(ctx, 1, opts)
	} else {
		m.toolInvocationSuccess.Add(ctx, 1, opts)
	}

	toolAttr := metric.WithAttributes(attribute.String(attrGenAIToolName, o.name))

	m.toolRequestSize.Record(ctx, o.requestSize, toolAttr)

	// res can be nil when the call failed before producing a result (e.g.
	// unknown tool name); there is then no response body to measure.
	if res != nil {
		m.toolResponseSize.Record(ctx, jsonSize(res), toolAttr)
	}
}

// jsonSize returns the byte length of v JSON-encoded, or 0 if it cannot be
// marshaled (which should not happen for an SDK result type).
func jsonSize(v any) int64 {
	b, err := json.Marshal(v)
	if err != nil {
		logger.Debug("jsonSize: marshal failed", "error", err)
		return 0
	}

	return int64(len(b))
}
