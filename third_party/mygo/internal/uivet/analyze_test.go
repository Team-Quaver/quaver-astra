package uivet

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestAnalyze checks the packages in testdata, which build against the
// real ui: every diagnostic is on a line whose comment says
// // want `regexp` (one per diagnostic), and every want is met.
func TestAnalyze(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles package ui")
	}
	dirs, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		t.Run(d.Name(), func(t *testing.T) {
			dir := filepath.Join("testdata", d.Name())
			wants := readWants(t, dir)
			got := map[string][]string{}
			if err := Check(dir, []string{"."}, os.Stderr, func(_ string, diag Diagnostic) {
				key := filepath.Base(diag.Position.Filename) + ":" + itoa(diag.Position.Line)
				got[key] = append(got[key], diag.Message)
			}); err != nil {
				t.Fatal(err)
			}
			for key, msgs := range got {
				res := wants[key]
				for _, msg := range msgs {
					matched := -1
					for i, re := range res {
						if re != nil && re.MatchString(msg) {
							matched = i
							break
						}
					}
					if matched < 0 {
						t.Errorf("%s: unexpected diagnostic: %s", key, msg)
						continue
					}
					res[matched] = nil
				}
			}
			for key, res := range wants {
				for _, re := range res {
					if re != nil {
						t.Errorf("%s: no diagnostic matching %q", key, re)
					}
				}
			}
		})
	}
}

var wantRE = regexp.MustCompile("`([^`]*)`")

func readWants(t *testing.T, dir string) map[string][]*regexp.Regexp {
	t.Helper()
	wants := map[string][]*regexp.Regexp{}
	fs := token.NewFileSet()
	pkgs, err := parser.ParseDir(fs, dir, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range pkgs {
		for name, f := range pkg.Files {
			for _, group := range f.Comments {
				for _, c := range group.List {
					text := strings.TrimPrefix(c.Text, "//")
					_, rest, ok := strings.Cut(text, "want ")
					if !ok || !strings.HasPrefix(strings.TrimSpace(text), "want ") {
						continue
					}
					key := filepath.Base(name) + ":" + itoa(fs.Position(c.Pos()).Line)
					for _, m := range wantRE.FindAllStringSubmatch(rest, -1) {
						wants[key] = append(wants[key], regexp.MustCompile(m[1]))
					}
				}
			}
		}
	}
	return wants
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
