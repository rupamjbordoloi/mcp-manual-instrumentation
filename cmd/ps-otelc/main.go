// Command ps-otelc is a drop-in wrapper around otelc, the OpenTelemetry Go
// compile-time instrumentation tool, that also knows about the Platform
// (ps-otel) instrumentation modules.
//
// Every command is passed to otelc unchanged. After `ps-otelc pin`, the
// Platform instrumentations that apply to the module are also added to
// otel.instrumentation.go, which otelc pin cannot do on its own because it
// only knows its built-in instrumentations.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// otelc (or go) already reported the failure.
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "ps-otelc: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, log io.Writer) error {
	inv := parseArgs(args)
	if inv.wantsHelp() {
		printUsage(log)
	}

	otelc, err := installOtelc(log)
	if err != nil {
		return err
	}

	if inv.subcommand == "go" {
		warnIfNotPinned(log)
	}

	if err := runOtelc(otelc, inv.otelcArgs...); err != nil {
		return err
	}
	if inv.subcommand != "pin" {
		return nil
	}

	return pinPlatform(otelc, inv, log)
}

// pinPlatform adds the Platform instrumentations that apply to the module to
// its otel.instrumentation.go, after otelc pin has generated or updated it.
func pinPlatform(otelc string, inv invocation, log io.Writer) error {
	modDir, err := moduleDir()
	if err != nil {
		return err
	}

	deps, err := listDeps(modDir, inv.pinPackages())
	if err != nil {
		return err
	}

	imports, err := selectImports(modDir, deps, log)
	if err != nil {
		return err
	}
	if len(imports) == 0 {
		return nil
	}

	toolFile := filepath.Join(modDir, toolFileName)
	if err := ensureToolFile(toolFile); err != nil {
		return err
	}

	added, err := addImports(toolFile, imports)
	if err != nil {
		return fmt.Errorf("updating %s: %w", toolFileName, err)
	}
	if len(added) == 0 {
		return nil
	}
	for _, imp := range added {
		fmt.Fprintf(log, "ps-otelc: added %s\n", imp)
	}

	if err := runGo(modDir, "mod", "tidy"); err != nil {
		return fmt.Errorf("go mod tidy: %w", err)
	}

	// Check that every added import is a real instrumentation package; otelc
	// reports (and prunes) any that is not.
	return runOtelc(otelc, inv.validateArgs()...)
}

// warnIfNotPinned tells the user when otelc go will run without an
// otel.instrumentation.go. otelc then instruments only its built-in
// libraries, so Platform instrumentations would be silently missing.
func warnIfNotPinned(log io.Writer) {
	modDir, err := moduleDir()
	if err != nil {
		return // let otelc report it
	}
	if _, err := os.Stat(filepath.Join(modDir, toolFileName)); err == nil {
		return
	}
	fmt.Fprintf(log, "ps-otelc: warning: %s not found in %s; only otelc's built-in instrumentations will be applied. Run `ps-otelc pin` first to add Platform instrumentations.\n",
		toolFileName, modDir)
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `ps-otelc wraps otelc %s and adds Platform (ps-otel) instrumentations.

Usage:
  ps-otelc [otelc global options] <command> [options]

All otelc commands work as usual. In addition, after pin the Platform
instrumentations the module uses are added to %s
(known: %s).

otelc's own help follows.

`, otelcVersion, toolFileName, knownNames())
}
