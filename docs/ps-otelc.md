# ps-otelc -- Platform `otelc` wrapper

> **Audience:** Go developers using the Platform instrumentation modules,
> and maintainers of `cmd/ps-otelc`\
> **Owner:** Platform Solution Team

For prerequisites, `otel.instrumentation.go`, the local stack and the
`OTEL_*` variables, see the [main README](../README.md).

## Overview

`ps-otelc` is a small command-line tool in this repository
(`cmd/ps-otelc`) that wraps `otelc`. It accepts every `otelc` command
and passes it through unchanged, and it also knows about the Platform
instrumentation modules, which `otelc pin` does not.

| Command | What `ps-otelc` does |
| --- | --- |
| `ps-otelc pin` | Runs `otelc pin`, then adds every Platform module the application uses to `otel.instrumentation.go`, runs `go mod tidy` and validates the result. |
| `ps-otelc go build .` | Runs `otelc go build .`. It warns if `otel.instrumentation.go` is missing, because Platform modules would then be left out. |
| Any other command | Passed to `otelc` as is (`version`, `cleanup`, `setup`, `help`, ...). |

You do not install `otelc` yourself: on first use `ps-otelc` installs
the approved version (`v1.3.0`) and caches it in the user cache
directory (`~/.cache/ps-otelc` on Linux, or `$XDG_CACHE_HOME/ps-otelc`
when that is set; `~/Library/Caches/ps-otelc` on macOS). otelc is always
built for the machine `ps-otelc` runs on, so cross-compiling the
application works as usual:

``` bash
GOOS=linux GOARCH=amd64 ps-otelc go build -o app .
```

## Install

The repository is on the internal GitHub, so tell Go not to use the
public proxy for it (once per machine):

``` bash
go env -w GOPRIVATE=github.hdfcbank.com
```

Then install the binary:

``` bash
go install github.hdfcbank.com/HDFCBANK/ps-otel/cmd/ps-otelc@latest
ps-otelc --help
```

or, from a checkout of this repository. `cmd/ps-otelc` is its own Go
module (the repository root has no `go.mod`), so run it there:

``` bash
cd cmd/ps-otelc
go install .
```

The binary lands in `$(go env GOPATH)/bin`, which must be on your
`PATH`.

## Use it

Run these commands in the application module, the directory with
`go.mod`:

``` bash
ps-otelc pin              # create or update otel.instrumentation.go
ps-otelc go build .       # instrumented build, replaces go build .
```

Commit the resulting `otel.instrumentation.go`, `go.mod` and `go.sum`.
`ps-otelc pin` can be run again at any time; it only adds imports that
are missing and never removes the ones you added by hand.

Example output for an MCP server:

``` text
ps-otelc: mcp-server applies
ps-otelc: mcp-client skipped (mcp.NewClient is never used)
ps-otelc: added github.hdfcbank.com/HDFCBANK/ps-otel/instrumentation/github.com/modelcontextprotocol/go-sdk/mcp/server
```

## How `ps-otelc pin` decides what to add

1.  `otelc pin` runs first. It writes `otel.instrumentation.go` with the
    `otelc-contrib` modules that match the application's dependencies,
    or validates the file if it already exists.
2.  `ps-otelc` lists the application's dependencies with
    `go list -deps` (test files excluded). A Platform module is a
    candidate only if the package it instruments is a dependency.
3.  Where several Platform modules instrument the same package, the
    source code decides. For example, the MCP server module is added
    only if the code calls `mcp.NewServer`, and the client module only
    if it calls `mcp.NewClient`. Import aliases are followed.
4.  Missing imports are added to `otel.instrumentation.go` as a separate
    group, and the header, build tag and `//go:generate` line are kept.
5.  `go mod tidy` updates `go.mod` and `go.sum`, and
    `otelc pin --validate` checks that every added import is a real
    instrumentation package.

Platform modules known to `ps-otelc`:

| Name | Added when the application | Import |
| --- | --- | --- |
| `mcp-server` | calls `mcp.NewServer` from `github.com/modelcontextprotocol/go-sdk/mcp` | `.../ps-otel/instrumentation/github.com/modelcontextprotocol/go-sdk/mcp/server` |
| `mcp-client` | calls `mcp.NewClient` from `github.com/modelcontextprotocol/go-sdk/mcp` | `.../ps-otel/instrumentation/github.com/modelcontextprotocol/go-sdk/mcp/client` |

## Options and package patterns

`otelc` global options go before the command and `pin` options after
it, exactly as with `otelc`:

``` bash
ps-otelc --debug pin --prune=false
ps-otelc pin ./cmd/api        # look at the dependencies of ./cmd/api only
```

Without package patterns, `ps-otelc` looks at every package in the
module (`./...`).

## Notes

- Do not use `go generate` for `otel.instrumentation.go`: its
  `//go:generate go tool otelc pin --generate` line runs plain `otelc`,
  which does not know the Platform modules. Run `ps-otelc pin` again
  after adding a new Platform-instrumented library to the application.
- `ps-otelc` exits with the exit code of the build or `pin` it ran, so it
  can be used directly in scripts and CI.
- **Maintainers:** when a new package is added under `instrumentation/`,
  add an entry for it to `cmd/ps-otelc/registry.go` and to the table
  above.

## Build `ps-otelc` (maintainers)

`ps-otelc` uses only the Go standard library, so it builds for any
platform with the usual `GOOS` / `GOARCH` variables. It is its own Go
module, so run these in `cmd/ps-otelc`:

``` bash
cd cmd/ps-otelc

# for the current machine
go build -o ps-otelc .

# release binaries for Linux and macOS
CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -o dist/ps-otelc-linux-amd64  .
CGO_ENABLED=0 GOOS=linux  GOARCH=arm64 go build -o dist/ps-otelc-linux-arm64  .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o dist/ps-otelc-darwin-arm64 .
```

The approved `otelc` version (`v1.3.0`) is compiled in. To build a
`ps-otelc` that runs a different `otelc` release, set it at build time:

``` bash
go build -ldflags "-X main.otelcVersion=v1.3.1" -o ps-otelc .
```

`ps-otelc version` prints the `otelc` version in use. Run the tests
with:

``` bash
go test ./...       # in cmd/ps-otelc
```

## Troubleshooting

### `ps-otelc pin` skipped a Platform module

`ps-otelc` prints why it skipped each module. `... is not a dependency`
means no package being built imports the instrumented library; check the
package patterns passed to `pin`. `... is never used` means the code
never calls the function that selects the module (for example
`mcp.NewServer`). If detection is wrong for your code, add the import to
`otel.instrumentation.go` by hand; `ps-otelc pin` keeps it.

### `ps-otelc` command not found

`go install` puts `ps-otelc` in the Go binary directory. Check where
that is:

``` bash
go env GOPATH
```

Then verify that `<gopath>/bin/ps-otelc` exists and add that directory
to `PATH`.
