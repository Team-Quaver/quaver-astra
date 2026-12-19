// Command styleattrs rewrites the ui.Style values of the repository's Go
// files, of the code blocks of their comments and of its Markdown's Go
// code blocks into style attributes (uimigrate.Attrs). It runs again
// over code rewritten already:
//
//	go run ./internal/uimigrate/cmd/styleattrs [dir...]
package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/internal/uimigrate"
)

func main() {
	dirs := os.Args[1:]
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	failed := false
	for _, dir := range dirs {
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				switch d.Name() {
				case "node_modules", ".git", "testdata", "dist", ".mygo", "build", ".claude":
					return filepath.SkipDir
				}
				return nil
			}
			var out []byte
			var changed bool
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			switch {
			case strings.HasSuffix(path, ".go"):
				if !bytes.Contains(src, []byte("mygo/ui")) && !bytes.Contains(src, []byte("mygo/style")) && !bytes.HasPrefix(src, []byte("package ui")) && !bytes.Contains(src, []byte("\npackage ui\n")) {
					return nil
				}
				out, changed, err = uimigrate.Attrs(path, src)
				if err == nil {
					// And the examples of its comments.
					var c bool
					out, c = uimigrate.AttrsComments(out)
					changed = changed || c
				}
			case strings.HasSuffix(path, ".md") || strings.HasSuffix(path, ".mdx"):
				out, changed, err = uimigrate.AttrsMarkdown(src)
			default:
				return nil
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, path+":", err)
				failed = true
				return nil
			}
			if changed {
				return os.WriteFile(path, out, 0o644)
			}
			return nil
		})
	}
	if failed {
		os.Exit(1)
	}
}
