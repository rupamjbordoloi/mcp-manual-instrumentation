package main

import "strings"

// instrumentationModule is the module holding the Platform instrumentations.
const instrumentationModule = "github.hdfcbank.com/HDFCBANK/ps-otel/instrumentation"

// instrumentation describes one Platform instrumentation package and when it
// applies to an application.
type instrumentation struct {
	// Name is the short name shown in ps-otelc output.
	Name string
	// Import is the instrumentation package to blank-import.
	Import string
	// Target is the package its rules hook; it must be in the application's
	// dependency graph.
	Target string
	// Symbol, if set, is a function of Target the application must reference.
	// It tells apart instrumentations that share a Target, such as the MCP
	// server and client, which the dependency graph alone cannot.
	Symbol string
}

// instrumentations lists every Platform instrumentation. Add an entry here
// whenever a package is added under instrumentation/.
var instrumentations = []instrumentation{
	{
		Name:   "mcp-server",
		Import: instrumentationModule + "/github.com/modelcontextprotocol/go-sdk/mcp/server",
		Target: "github.com/modelcontextprotocol/go-sdk/mcp",
		Symbol: "NewServer",
	},
	{
		Name:   "mcp-client",
		Import: instrumentationModule + "/github.com/modelcontextprotocol/go-sdk/mcp/client",
		Target: "github.com/modelcontextprotocol/go-sdk/mcp",
		Symbol: "NewClient",
	},
}

func knownNames() string {
	names := make([]string, len(instrumentations))
	for i, in := range instrumentations {
		names[i] = in.Name
	}
	return strings.Join(names, ", ")
}
