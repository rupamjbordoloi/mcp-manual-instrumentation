package main

import "strings"

// otelcValueFlags are otelc's global options that take a value, so the value
// is not mistaken for the command name. Names are without leading dashes.
var otelcValueFlags = map[string]bool{
	"w":        true,
	"work-dir": true,
	"rules":    true,
	"timeout":  true,
}

// invocation is a parsed ps-otelc command line.
type invocation struct {
	otelcArgs  []string // arguments for otelc, unchanged
	subcommand string   // otelc command, such as "pin" or "go"; "" if none
	subIndex   int      // index of subcommand in otelcArgs; -1 if none
}

// parseArgs finds the otelc command after any global options.
func parseArgs(args []string) invocation {
	inv := invocation{otelcArgs: args, subIndex: -1}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			inv.subcommand = arg
			inv.subIndex = i
			break
		}
		name, _, hasVal := strings.Cut(arg, "=")
		if !hasVal && otelcValueFlags[strings.TrimLeft(name, "-")] {
			i++ // skip the option's value
		}
	}

	return inv
}

func (inv invocation) wantsHelp() bool {
	switch inv.subcommand {
	case "", "help", "h":
		return true
	}
	return false
}

// commandArgs returns the arguments after the otelc command.
func (inv invocation) commandArgs() []string {
	if inv.subIndex < 0 {
		return nil
	}
	return inv.otelcArgs[inv.subIndex+1:]
}

// pinPackages returns the package patterns given to pin. pin's own options
// are all booleans, so every argument not starting with "-" is a package.
func (inv invocation) pinPackages() []string {
	var pkgs []string
	for _, arg := range inv.commandArgs() {
		if !strings.HasPrefix(arg, "-") {
			pkgs = append(pkgs, arg)
		}
	}
	return pkgs
}

// validateArgs returns the otelc command line that re-runs pin with
// --validate. --generate and --validate are dropped from the original
// options: otelc copies them into the //go:generate directive, which must
// stay as the user left it.
func (inv invocation) validateArgs() []string {
	out := append([]string(nil), inv.otelcArgs[:inv.subIndex+1]...)
	out = append(out, "--validate")
	for _, arg := range inv.commandArgs() {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if strings.HasPrefix(arg, "-") && (name == "generate" || name == "validate") {
			continue
		}
		out = append(out, arg)
	}
	return out
}
