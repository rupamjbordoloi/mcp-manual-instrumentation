package server

const (
	instrumentationName = "github.hdfcbank.com/HDFCBANK/ps-otel/instrumentation/github.com/modelcontextprotocol/go-sdk/mcp/server"
	instrumentationKey  = "MCP"
)

// httpSpanContextHeader is the private RequestExtra.Header key used to
// bridge the HTTP server span from BeforeStreamableHTTP into
// serverProtocolMiddleware. See hook.go.
const httpSpanContextHeader = "X-OTel-MCP-HTTP-Span"
