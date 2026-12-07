package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// selectImports returns the import paths of the Platform instrumentations
// that apply to the module in modDir, given the packages its code depends
// on.
func selectImports(modDir string, deps map[string]bool, log io.Writer) ([]string, error) {
	var imports []string

	for _, in := range instrumentations {
		if !deps[in.Target] {
			fmt.Fprintf(log, "ps-otelc: %s skipped (%s is not a dependency)\n", in.Name, in.Target)
			continue
		}
		if in.Symbol != "" {
			found, err := referencesSymbol(modDir, in.Target, in.Symbol)
			if err != nil {
				return nil, err
			}
			if !found {
				fmt.Fprintf(log, "ps-otelc: %s skipped (%s.%s is never used)\n", in.Name, path.Base(in.Target), in.Symbol)
				continue
			}
		}
		fmt.Fprintf(log, "ps-otelc: %s applies\n", in.Name)
		imports = append(imports, in.Import)
	}

	return imports, nil
}

// listDeps returns every package, standard library included, that the
// given packages depend on, the way otelc pin matches rule targets. With no
// packages it lists the whole module in modDir. Test files and files behind
// the tools build tag, such as otel.instrumentation.go, are not included.
func listDeps(modDir string, pkgs []string) (map[string]bool, error) {
	cmd := exec.Command("go", append([]string{"list", "-deps", "-f", "{{.ImportPath}}"}, pkgs...)...)
	if len(pkgs) == 0 {
		cmd.Args = append(cmd.Args, "./...")
		cmd.Dir = modDir
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list -deps: %w\n%s", err, stderr.String())
	}

	deps := map[string]bool{}
	for line := range strings.Lines(stdout.String()) {
		if line = strings.TrimSpace(line); line != "" {
			deps[line] = true
		}
	}
	return deps, nil
}

// referencesSymbol reports whether non-test Go code in the module rooted at
// modDir uses pkgPath.symbol (for example mcp.NewServer), following import
// aliases. Nested modules, vendor, testdata and dot-directories are skipped,
// and files that do not parse are ignored.
func referencesSymbol(modDir, pkgPath, symbol string) (bool, error) {
	found := false
	fset := token.NewFileSet()

	err := filepath.WalkDir(modDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != modDir && skipDir(p, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}

		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		if fileReferences(f, pkgPath, symbol) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})

	return found, err
}

func skipDir(dir, name string) bool {
	switch {
	case strings.HasPrefix(name, "."), strings.HasPrefix(name, "_"),
		name == "vendor", name == "testdata", name == "node_modules":
		return true
	}
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	return err == nil // nested module
}

// fileReferences reports whether f uses symbol from the package imported as
// pkgPath. Blank and dot imports cannot be referred to by name and are
// ignored.
func fileReferences(f *ast.File, pkgPath, symbol string) bool {
	local := ""
	for _, im := range f.Imports {
		if p, _ := strconv.Unquote(im.Path.Value); p != pkgPath {
			continue
		}
		switch {
		case im.Name == nil:
			local = path.Base(pkgPath)
		case im.Name.Name != "_" && im.Name.Name != ".":
			local = im.Name.Name
		}
	}
	if local == "" {
		return false
	}

	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == symbol {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == local {
				found = true
			}
		}
		return !found
	})
	return found
}
