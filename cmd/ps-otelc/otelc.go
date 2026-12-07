package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const otelcPackage = "go.opentelemetry.io/otelc/tool/cmd/otelc"

// otelcVersion is the otelc release ps-otelc runs. The Platform
// instrumentations are built and tested against it. It can be changed when
// building ps-otelc:
//
//	go build -ldflags "-X main.otelcVersion=v1.3.1" .
var otelcVersion = "v1.3.0"

// installOtelc returns the path of the otelc binary, installing it with
// go install on first use. Binaries are cached per version under the user
// cache directory, so later runs start immediately.
func installOtelc(log io.Writer) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "ps-otelc", "otelc-"+otelcVersion)

	// go install names the binary otelc plus the executable suffix of the
	// platform it is built for, which Go reports as GOEXE (empty on Linux
	// and macOS).
	goexe, err := goEnv("GOEXE", hostPlatform()...)
	if err != nil {
		return "", err
	}
	exe := filepath.Join(dir, "otelc"+goexe)

	if _, err := os.Stat(exe); err == nil {
		return exe, nil
	}

	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	// Install into a fresh directory and move it into place, so a concurrent
	// run never sees a half-written binary.
	tmp, err := os.MkdirTemp(filepath.Dir(dir), "install-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)

	fmt.Fprintf(log, "ps-otelc: installing otelc %s\n", otelcVersion)
	cmd := exec.Command("go", "install", otelcPackage+"@"+otelcVersion)
	cmd.Env = append(os.Environ(), append(hostPlatform(), "GOBIN="+tmp)...)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("installing otelc %s: %w", otelcVersion, err)
	}

	if err := os.Rename(tmp, dir); err != nil {
		if _, statErr := os.Stat(exe); statErr != nil {
			return "", fmt.Errorf("installing otelc %s: %w", otelcVersion, err)
		}
		// Another run installed it first.
	}
	return exe, nil
}

// hostPlatform returns environment settings that make go build for the
// machine ps-otelc runs on. otelc must run here even when the application
// is cross-compiled, for example GOOS=linux ps-otelc go build on a Mac;
// go install also refuses to cross-compile into GOBIN.
func hostPlatform() []string {
	return []string{"GOOS=", "GOARCH="}
}

// goEnv returns the value of one go env variable. extraEnv is added to the
// environment of the go command.
func goEnv(name string, extraEnv ...string) (string, error) {
	cmd := exec.Command("go", "env", name)
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %w", name, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// runOtelc runs otelc with the terminal attached. Its directory is put first
// on PATH so anything that looks otelc up by name finds this same binary.
func runOtelc(otelc string, args ...string) error {
	cmd := exec.Command(otelc, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(),
		"PATH="+filepath.Dir(otelc)+string(os.PathListSeparator)+os.Getenv("PATH"))
	return cmd.Run()
}

// runGo runs a go command in dir, with its output on stderr.
func runGo(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}
