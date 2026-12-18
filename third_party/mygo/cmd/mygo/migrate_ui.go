package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/internal/nativelib"
	"github.com/egoist/mygo/internal/uimigrate"
)

func runMigrateUI(args []string) error {
	return migrateUI(args, os.Stdout)
}

// migrateUI rewrites an app's native UI from the ui of before 1.0 toward
// 1.0's (internal/uimigrate): with -write it writes the files, and
// otherwise lists them. Either way it lists the TODOs left to do by hand.
func migrateUI(args []string, stdout io.Writer) error {
	flags := newFlags("migrate-ui", "[flags] [dir]", "Rewrites native UI written for the ui of before 1.0 toward 1.0's, and lists what is left to do by hand.")
	write := flags.Bool("write", false, "write the changes (by default only list the files that would change)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("migrate-ui accepts one directory")
	}
	dir := "."
	if flags.NArg() == 1 {
		dir = flags.Arg(0)
	}
	sources := map[string][]byte{}
	modes := map[string]fs.FileMode{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == dir {
				return nil
			}
			// What go build leaves out of ./... (directories starting
			// with . or _, testdata and other modules, as worktrees kept
			// in .claude), and what is not the app's own.
			name := d.Name()
			switch {
			case strings.HasPrefix(name, "."), strings.HasPrefix(name, "_"),
				name == "node_modules", name == "vendor", name == "build", name == "testdata":
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sources[path] = source
		info, err := d.Info()
		if err != nil {
			return err
		}
		modes[path] = info.Mode().Perm()
		return nil
	})
	if err != nil {
		return err
	}
	root, _ := nativelib.ModuleRoot(dir)
	var module string
	if root != "" {
		data, err := os.ReadFile(filepath.Join(root, "go.mod"))
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			line, _, _ = strings.Cut(line, "//")
			if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == "module" {
				module = strings.Trim(fields[1], `"`)
				break
			}
		}
	}
	results, err := uimigrate.ModuleFiles(sources, root, module)
	if err != nil {
		return err
	}
	var paths []string
	for path := range results {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	changed, todos := 0, 0
	for _, path := range paths {
		result := results[path]
		if result.Changed {
			changed++
			if *write {
				if err := os.WriteFile(path, result.Source, modes[path]); err != nil {
					return err
				}
				fmt.Fprintf(stdout, "migrated %s\n", path)
			} else {
				fmt.Fprintf(stdout, "would migrate %s\n", path)
			}
		}
		for _, note := range result.Notes {
			fmt.Fprintf(stdout, "%s:%s\n", path, note)
			todos++
		}
	}
	switch {
	case changed == 0 && todos == 0:
		fmt.Fprintln(stdout, "nothing to migrate")
	case !*write && changed > 0:
		fmt.Fprintf(stdout, "%d file(s) to migrate, %d TODO(s) (the lines are those after the migration): run again with -write\n", changed, todos)
	default:
		fmt.Fprintf(stdout, "%d file(s) migrated, %d TODO(s) left: see docs/ui/migration.md, then run mygo vet\n", changed, todos)
	}
	return nil
}
