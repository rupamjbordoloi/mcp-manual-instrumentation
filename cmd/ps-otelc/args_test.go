package main

import (
	"slices"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		sub      string
		pkgs     []string
		validate []string
	}{
		{
			name:     "pin",
			args:     []string{"pin"},
			sub:      "pin",
			validate: []string{"pin", "--validate"},
		},
		{
			name:     "global options before the command",
			args:     []string{"-w", "build", "--debug", "--timeout=5m", "pin", "./cmd/app"},
			sub:      "pin",
			pkgs:     []string{"./cmd/app"},
			validate: []string{"-w", "build", "--debug", "--timeout=5m", "pin", "--validate", "./cmd/app"},
		},
		{
			name:     "pin options are kept, except generate and validate",
			args:     []string{"pin", "--generate", "--prune=false", "--validate"},
			sub:      "pin",
			validate: []string{"pin", "--validate", "--prune=false"},
		},
		{
			name: "go command",
			args: []string{"go", "build", "-o", "app", "."},
			sub:  "go",
		},
		{
			name: "no command",
			args: []string{"--debug"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := parseArgs(tt.args)
			check(t, "otelc args", inv.otelcArgs, tt.args)
			if inv.subcommand != tt.sub {
				t.Errorf("subcommand = %q, want %q", inv.subcommand, tt.sub)
			}
			if tt.sub == "pin" {
				check(t, "packages", inv.pinPackages(), tt.pkgs)
				check(t, "validate args", inv.validateArgs(), tt.validate)
			}
		})
	}
}

func check(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}
