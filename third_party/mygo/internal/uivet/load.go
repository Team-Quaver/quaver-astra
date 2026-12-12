package uivet

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type listedPackage struct {
	ImportPath, Dir, Export string
	GoFiles, CgoFiles       []string
	DepOnly                 bool
	Error                   *struct{ Err string }
}

// Check type-checks the packages matching patterns in dir against their
// dependencies' compiled export data (go list -export) and reports what
// Analyze finds in each, with the package's import path.
func Check(dir string, patterns []string, stderr io.Writer, report func(pkg string, d Diagnostic)) error {
	args := append([]string{"list", "-export", "-deps", "-json"}, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	var packages []listedPackage
	exports := map[string]string{}
	decoder := json.NewDecoder(stdout)
	for {
		var pkg listedPackage
		err = decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			_ = cmd.Wait()
			return err
		}
		if pkg.Error != nil {
			_ = cmd.Wait()
			return fmt.Errorf("%s", pkg.Error.Err)
		}
		// A package built for one main package, with its PGO profile,
		// is listed as "path [main]": its types are the same.
		if path := basePath(pkg.ImportPath); exports[path] == "" {
			exports[path] = pkg.Export
		}
		if !pkg.DepOnly {
			packages = append(packages, pkg)
		}
	}
	if err = cmd.Wait(); err != nil {
		return fmt.Errorf("load Go packages: %w", err)
	}
	fs := token.NewFileSet()
	imported := importer.ForCompiler(fs, "gc", func(path string) (io.ReadCloser, error) {
		file := exports[path]
		if file == "" {
			return nil, fmt.Errorf("missing compiled export for %s", path)
		}
		return os.Open(file)
	})
	for _, pkg := range packages {
		path := basePath(pkg.ImportPath)
		var files []*ast.File
		// Files that import "C" are in CgoFiles: check them with the rest,
		// against an empty package C whose members are not reported
		// undefined.
		for _, name := range append(pkg.GoFiles, pkg.CgoFiles...) {
			f, err := parser.ParseFile(fs, filepath.Join(pkg.Dir, name), nil, parser.ParseComments)
			if err != nil {
				return err
			}
			files = append(files, f)
		}
		info := &types.Info{
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Types:      map[ast.Expr]types.TypeAndValue{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Instances:  map[*ast.Ident]types.Instance{},
		}
		checked, err := (&types.Config{Importer: imported, FakeImportC: true}).Check(path, fs, files, info)
		if err != nil {
			return err
		}
		for _, d := range Analyze(fs, files, checked, info) {
			report(path, d)
		}
	}
	return nil
}

// basePath is a package's import path without the " [main]" that go list
// adds when it builds the package for one main package: when several
// packages are listed and a main package has a default.pgo, each of its
// dependencies is built for it with its profile (load.Package.Desc).
func basePath(path string) string {
	if base, _, ok := strings.Cut(path, " ["); ok {
		return base
	}
	return path
}
