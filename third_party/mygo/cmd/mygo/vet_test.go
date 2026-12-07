package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVetJSON(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles programs")
	}
	const badPrintf = "package lib\nimport \"fmt\"\nfunc F() { fmt.Printf(\"%d\", \"text\") }\n"
	const selfAssignment = "func G(x int) { x = x }\n"
	for _, tc := range []struct {
		name       string
		files      map[string]string
		wantGo     []string
		wantGoFix  bool
		wantUI     bool
		buildError bool
	}{
		{name: "clean", files: map[string]string{
			"main.go": "package main\nfunc main() {}\n",
		}},
		{name: "both checks", files: map[string]string{
			"main.go":     "package main\nimport \"github.com/egoist/mygo/ui\"\nvar saved = ui.Box()\nfunc main() { _ = saved }\n",
			"a/a.go":      badPrintf + selfAssignment,
			"b/b.go":      badPrintf,
			"b/b_test.go": "package lib\nimport (\"fmt\"; \"testing\")\nfunc TestExample(t *testing.T) { fmt.Printf(\"%d\", \"test\") }\n",
		}, wantGo: []string{"a.go", "b.go", "b_test.go"}, wantGoFix: true, wantUI: true},
		{name: "Go findings alone", files: map[string]string{
			"a/a.go": badPrintf,
		}, wantGo: []string{"a.go"}},
		{name: "native UI findings alone", files: map[string]string{
			"main.go": "package main\nimport \"github.com/egoist/mygo/ui\"\nvar saved = ui.Box()\nfunc main() { _ = saved }\n",
		}, wantUI: true},
		{name: "failed build", files: map[string]string{
			"main.go": "package main\nfunc main() { missing() }\n",
		}, buildError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testModule(t, tc.files)
			var stdout, stderr bytes.Buffer
			err := vet([]string{"-json", dir}, &stdout, &stderr)
			if tc.buildError {
				if err == nil || stdout.Len() != 0 || !strings.Contains(stderr.String(), "undefined: missing") {
					t.Fatalf("error = %v, stdout = %q, stderr = %q", err, &stdout, &stderr)
				}
				return
			}
			if wantError := tc.wantUI || len(tc.wantGo) != 0; (err != nil) != wantError || stderr.Len() != 0 {
				t.Fatalf("error = %v, want error = %v, stderr = %q", err, wantError, &stderr)
			}
			var report vetReport
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatalf("invalid report: %v\n%s", err, &stdout)
			}
			if report.SchemaVersion != 1 || report.Go == nil || report.NativeUI == nil {
				t.Fatalf("missing schema version or arrays: %s", &stdout)
			}
			found := map[string]bool{}
			suggestedFix := false
			for _, pkg := range report.Go {
				for path, analyzers := range pkg {
					if path == "example.com/app/a" {
						suggestedFix = bytes.Contains(analyzers["assign"], []byte(`"suggested_fixes"`))
					}
					var findings []struct {
						Posn, End, Message string
					}
					if err := json.Unmarshal(analyzers["printf"], &findings); err != nil {
						t.Fatalf("missing printf findings: %s", &stdout)
					}
					for _, d := range findings {
						if d.End == "" || !strings.Contains(d.Message, "wrong type string") {
							t.Fatalf("incomplete Go diagnostic: %+v", d)
						}
						for _, file := range tc.wantGo {
							if strings.Contains(d.Posn, file+":") {
								found[file] = true
							}
						}
					}
				}
			}
			for _, file := range tc.wantGo {
				if !found[file] {
					t.Errorf("missing Go vet finding for %s: %s", file, &stdout)
				}
			}
			if len(tc.wantGo) == 0 && len(report.Go) != 0 {
				t.Errorf("unexpected Go vet findings: %s", &stdout)
			}
			if suggestedFix != tc.wantGoFix {
				t.Errorf("suggested fix present = %t, want %t: %s", suggestedFix, tc.wantGoFix, &stdout)
			}
			if tc.wantUI {
				if len(report.NativeUI) != 1 {
					t.Fatalf("want one native UI diagnostic: %s", &stdout)
				}
				d := report.NativeUI[0]
				if d.Package != "example.com/app" || filepath.Base(d.File) != "main.go" || d.Line != 3 || d.Column != 13 ||
					!strings.Contains(d.Message, "ui.Box made in package initialization") {
					t.Errorf("unexpected native UI diagnostic: %+v", d)
				}
			} else if len(report.NativeUI) != 0 {
				t.Errorf("unexpected native UI diagnostics: %s", &stdout)
			}
		})
	}
}

// TestVetCgo checks the native UI of packages with cgo files (#378):
// what those files declare is defined, and they are checked too.
func TestVetCgo(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles programs")
	}
	if out, err := exec.Command("go", "env", "CGO_ENABLED", "CC").Output(); err != nil {
		t.Fatal(err)
	} else if env := strings.Fields(string(out)); len(env) < 2 || env[0] != "1" {
		t.Skip("cgo is disabled")
	} else if _, err := exec.LookPath(env[1]); err != nil {
		t.Skip("no C compiler")
	} else if out, err := exec.Command("go", "build", "runtime/cgo").CombinedOutput(); err != nil {
		// A compiler for another architecture, as the x64 GCC of a
		// Windows ARM64 runner, can't build cgo.
		t.Skipf("cgo does not build: %v\n%s", err, out)
	}
	answer := "package main\n\n// int answer(void) { return 42; }\nimport \"C\"\n\nfunc answer() int { return int(C.answer()) }\n"
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{name: "clean", files: map[string]string{
			"main.go":   "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(answer()) }\n",
			"answer.go": answer,
		}},
		{name: "stored element", files: map[string]string{
			"main.go":   "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(answer(), saved) }\n",
			"answer.go": strings.Replace(answer, "import \"C\"\n", "import \"C\"\n\nimport \"github.com/egoist/mygo/ui\"\n\nvar saved = ui.Box()\n", 1),
		}, want: "1 native UI issue(s)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if err := runVet([]string{testModule(t, tt.files)}); err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// TestVetPGO checks an app whose main package has a profile (#2673): go
// list names the packages built for it "path [main]", and vet finds their
// exports by their import paths.
func TestVetPGO(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles programs")
	}
	dir := testModule(t, map[string]string{
		"main.go":      "package main\n\nimport \"github.com/egoist/mygo/ui\"\n\nvar saved = ui.Box()\n\nfunc main() { _ = saved }\n",
		"default.pgo":  "",                                                  // an empty profile is a valid one
		"util/util.go": "package util\n\nfunc Answer() int { return 42 }\n", // ui is a dependency of main alone
	})
	got := ""
	if err := runVet([]string{dir}); err != nil {
		got = err.Error()
	}
	if want := "1 native UI issue(s)"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
