package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const (
	toolName    = "otelc"
	toolPackage = "go.opentelemetry.io/otelc/tool/cmd/otelc@v1.3.0"
	toolFile    = "otel.instrumentation.go"

	instrBase  = "github.hdfcbank.com/HDFCBANK/ps-otel/instrumentation/"
	customFlag = "--custom-instrument"
)

// customInstr describes one of your instrumentation packages and when it applies.
type customInstr struct {
	Import string // instrumentation package to blank-import
	Target string // package that must be in the dependency graph (the rule's target)
	// Symbol, if set, is a function of Target the application must actually call.
	// Needed where several instrumentations share one Target (mcp server vs client),
	// which the dependency graph alone cannot tell apart.
	Symbol string
}

// Add a line here whenever you add a package under instrumentation/.
var customModules = map[string]customInstr{
	"mcp-server": {instrBase + "github.com/modelcontextprotocol/go-sdk/mcp/server", "github.com/modelcontextprotocol/go-sdk/mcp", "NewServer"},
	"mcp-client": {instrBase + "github.com/modelcontextprotocol/go-sdk/mcp/client", "github.com/modelcontextprotocol/go-sdk/mcp", "NewClient"},
	"zerolog":    {instrBase + "github.com/rs/zerolog", "github.com/rs/zerolog", ""},
	"zap":        {instrBase + "go.uber.org/zap", "go.uber.org/zap", ""},
	"slog":       {instrBase + "log/slog", "log/slog", ""},
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	otelcArgs, selection, err := parseWrapperArgs(args)
	if err != nil {
		return err
	}

	tempDir, err := os.MkdirTemp("", "go-session-tools-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	toolPath, err := installToDir(toolName, toolPackage, tempDir)
	if err != nil {
		return fmt.Errorf("installation failed: %w", err)
	}

	// Step 1: the normal otelc invocation.
	if err := runTool(toolPath, tempDir, otelcArgs...); err != nil {
		return err
	}
	if len(otelcArgs) == 0 || otelcArgs[0] != "pin" {
		return nil // only `pin` manages otel.instrumentation.go
	}

	// Step 2: decide which custom instrumentations apply, from the dependency graph.
	imports, err := detectImports(".", selection)
	if err != nil {
		return err
	}
	if len(imports) == 0 {
		return nil
	}

	// Step 3: add them to the generated file.
	if _, statErr := os.Stat(toolFile); statErr != nil {
		// otelc pin skips generating the file when no built-in matched.
		if err := os.WriteFile(toolFile, []byte("//go:build tools\n\npackage tools\n"), 0o644); err != nil {
			return err
		}
	}
	changed, err := addImports(toolFile, imports)
	if err != nil {
		return fmt.Errorf("adding custom imports: %w", err)
	}
	if !changed {
		return nil
	}

	// Step 4: update go.mod/go.sum.
	if err := runGo("mod", "tidy"); err != nil {
		return fmt.Errorf("go mod tidy failed: %w", err)
	}

	// Step 5: validate the new imports are real instrumentation packages.
	return runTool(toolPath, tempDir, append(otelcArgs, "--validate")...)
}

// selection narrows which custom instrumentations are considered.
// aliases == nil means "all known"; raw paths are added unconditionally.
type selection struct {
	aliases []string
	raw     []string
}

// parseWrapperArgs strips the optional --custom-instrument=a,b,c flag.
// Without it every entry in customModules is a candidate; with it only the
// listed aliases are. Either way a candidate is added only if the dependency
// graph says it applies. Values containing "/" are full import paths, added
// unconditionally.
func parseWrapperArgs(args []string) (rest []string, sel selection, err error) {
	for i := 0; i < len(args); i++ {
		name, val, hasVal := strings.Cut(args[i], "=")
		if name != customFlag {
			rest = append(rest, args[i])
			continue
		}
		if !hasVal {
			if i+1 >= len(args) {
				return nil, sel, fmt.Errorf("%s needs a value", customFlag)
			}
			i++
			val = args[i]
		}
		for item := range strings.SplitSeq(val, ",") {
			item = strings.TrimSpace(item)
			switch {
			case item == "":
			case strings.Contains(item, "/"):
				sel.raw = append(sel.raw, item)
			default:
				if _, ok := customModules[item]; !ok {
					return nil, sel, fmt.Errorf("unknown %s value %q (known: %s)", customFlag, item, knownAliases())
				}
				sel.aliases = append(sel.aliases, item)
			}
		}
	}
	return rest, sel, nil
}

func knownAliases() string {
	names := make([]string, 0, len(customModules))
	for k := range customModules {
		names = append(names, k)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// detectImports returns the import paths of the custom instrumentations that
// apply to the module in dir, mirroring how otelc matches rule targets
// against the dependency graph.
func detectImports(dir string, sel selection) ([]string, error) {
	candidates := sel.aliases
	if len(candidates) == 0 && len(sel.raw) == 0 {
		for k := range customModules {
			candidates = append(candidates, k)
		}
	}
	sort.Strings(candidates)

	imports := append([]string(nil), sel.raw...)
	if len(candidates) > 0 {
		deps, err := goListDeps(dir)
		if err != nil {
			return nil, err
		}
		for _, alias := range candidates {
			c := customModules[alias]
			switch {
			case !deps[c.Target]:
				fmt.Fprintf(os.Stderr, "custom instrumentation %s: skipped (%s not in dependency graph)\n", alias, c.Target)
				continue
			case c.Symbol != "":
				found, err := callsSymbol(dir, c.Target, c.Symbol)
				if err != nil {
					return nil, err
				}
				if !found {
					fmt.Fprintf(os.Stderr, "custom instrumentation %s: skipped (%s never called)\n", alias, c.Symbol)
					continue
				}
			}
			fmt.Fprintf(os.Stderr, "custom instrumentation %s: applies\n", alias)
			imports = append(imports, c.Import)
		}
	}
	return imports, nil
}

// goListDeps returns every package (incl. stdlib) the module's non-test
// packages depend on. Files behind the `tools` build tag, such as
// otel.instrumentation.go itself, are excluded by the default build context.
func goListDeps(dir string) (map[string]bool, error) {
	cmd := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "./...")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list -deps failed: %w\n%s", err, stderr.String())
	}
	deps := map[string]bool{}
	for _, l := range strings.Split(stdout.String(), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			deps[l] = true
		}
	}
	return deps, nil
}

// callsSymbol reports whether non-test Go code in the module rooted at dir
// references pkgPath.symbol (e.g. mcp.NewServer), honouring import aliases.
// Nested modules, vendor/ and dot-directories are skipped.
func callsSymbol(dir, pkgPath, symbol string) (bool, error) {
	found := false
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if p != dir && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			if p != dir {
				if _, statErr := os.Stat(filepath.Join(p, "go.mod")); statErr == nil {
					return filepath.SkipDir // nested module
				}
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || found {
			return nil
		}
		f, perr := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if perr != nil {
			return nil // unparsable file: ignore rather than fail the pin
		}
		local := ""
		for _, im := range f.Imports {
			ip, _ := strconv.Unquote(im.Path.Value)
			if ip != pkgPath {
				continue
			}
			switch {
			case im.Name != nil && (im.Name.Name == "_" || im.Name.Name == "."):
			case im.Name != nil:
				local = im.Name.Name
			default:
				local = path.Base(pkgPath)
			}
		}
		if local == "" {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == symbol {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == local {
					found = true
				}
			}
			return !found
		})
		return nil
	})
	return found, err
}

func runGo(args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runTool(toolPath, tempDir string, args ...string) error {
	cmd := exec.Command(toolPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), fmt.Sprintf("PATH=%s%c%s", tempDir, os.PathListSeparator, os.Getenv("PATH")))
	return cmd.Run()
}

// addImports inserts missing blank imports using plain text edits, so the
// header comments, build tag and //go:generate line stay untouched.
// Idempotent: imports already present are skipped.
func addImports(file string, want []string) (bool, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return false, err
	}
	have := map[string]bool{}
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		have[p] = true
	}
	var missing []string
	for _, w := range want {
		if !have[w] {
			missing = append(missing, w)
		}
	}
	if len(missing) == 0 {
		return false, nil
	}
	sort.Strings(missing)

	var block *ast.GenDecl
	for _, d := range f.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT && gd.Lparen.IsValid() {
			block = gd
		}
	}
	var out bytes.Buffer
	if block != nil {
		at := fset.Position(block.Rparen).Offset
		out.Write(src[:at])
		out.WriteString("\n")
		for _, m := range missing {
			fmt.Fprintf(&out, "\t_ %q\n", m)
		}
		out.Write(src[at:])
	} else {
		at := fset.Position(f.Name.End()).Offset
		out.Write(src[:at])
		out.WriteString("\n\nimport (\n")
		for _, m := range missing {
			fmt.Fprintf(&out, "\t_ %q\n", m)
		}
		out.WriteString(")")
		out.Write(src[at:])
	}
	return true, os.WriteFile(file, out.Bytes(), 0o644)
}

func installToDir(binaryName, pkgURL, targetDir string) (string, error) {
	installCmd := exec.Command("go", "install", pkgURL)
	installCmd.Env = append(os.Environ(), "GOBIN="+targetDir)
	installCmd.Stdout = os.Stderr
	installCmd.Stderr = os.Stderr
	if err := installCmd.Run(); err != nil {
		return "", fmt.Errorf("go install failed: %w", err)
	}
	if runtime.GOOS == "windows" && !strings.HasSuffix(binaryName, ".exe") {
		binaryName += ".exe"
	}
	return filepath.Join(targetDir, binaryName), nil
}
