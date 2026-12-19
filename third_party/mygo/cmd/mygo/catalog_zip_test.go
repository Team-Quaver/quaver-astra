package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/egoist/mygo/internal/i18ngen"
)

// catalogApp writes an app into dir whose catalogs are catalogs and whose
// main prints its languages and the messages keys in each, generates its
// accessors, and returns its configuration.
func catalogApp(t *testing.T, dir string, catalogs map[string]string, keys []string) *Config {
	t.Helper()
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(checkout, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":   "module demo-app\n\ngo " + goVersion() + "\n\nrequire github.com/egoist/mygo v0.0.0\n\nreplace github.com/egoist/mygo => " + filepath.ToSlash(checkout) + "\n",
		"go.sum":   string(sum),
		jsonConfig: `{"i18n": {}}`,
		"main.go":  catalogMain(keys),
		// Not a catalog: the zip leaves it out.
		"locales/notes": "not a catalog\n",
	}
	for name, data := range catalogs {
		files["locales/"+name] = data
	}
	writeFiles(t, dir, files)
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writeI18n(c); err != nil {
		t.Fatal(err)
	}
	return c
}

func catalogMain(keys []string) string {
	var b strings.Builder
	b.WriteString("package main\n\nimport (\n\t\"fmt\"\n\n\t\"demo-app/locales\"\n)\n\nfunc main() {\n\tfmt.Println(locales.Catalog.Languages())\n")
	fmt.Fprintf(&b, "\tfor _, lang := range locales.Catalog.Languages() {\n\t\tfor _, key := range %#v {\n\t\t\tfmt.Println(locales.Catalog.Format(lang, key, nil))\n\t\t}\n\t}\n}\n", keys)
	return b.String()
}

// largeCatalogs returns catalogs in six languages that a zip makes much
// smaller, and their keys.
func largeCatalogs() (map[string]string, []string) {
	files := map[string]string{}
	var keys []string
	for i := range 300 {
		keys = append(keys, fmt.Sprintf("key%03d", i))
	}
	for _, lang := range []string{"en", "de", "fr", "es", "ja", "zh-Hant"} {
		messages := map[string]string{}
		for i, key := range keys {
			messages[key] = fmt.Sprintf("%s message %03d — 世界 %s", lang, i, strings.Repeat("repeated translation text ", 60))
		}
		data, err := json.MarshalIndent(messages, "", "  ")
		if err != nil {
			panic(err)
		}
		files[lang+".json"] = string(data) + "\n"
	}
	return files, keys
}

func TestCatalogOverlay(t *testing.T) {
	if err := catalogOverlay(&Config{}, t.TempDir(), map[string]string{}); err != nil {
		t.Errorf("an app without catalogs: %v", err)
	}

	// Small catalogs stay JSON: the zip would save less than reading it
	// costs.
	small := catalogApp(t, t.TempDir(), map[string]string{
		"en.json": "{\n  \"greeting\": \"Hello, 世界!\"\n}\n",
		"de.json": "{\n  \"greeting\": \"Grüße, 世界!\"\n}\n",
	}, []string{"greeting"})
	overlay := map[string]string{}
	if err := catalogOverlay(small, t.TempDir(), overlay); err != nil {
		t.Fatal(err)
	}
	if len(overlay) != 0 {
		t.Errorf("small catalogs are compressed: %v", overlay)
	}

	catalogs, _ := largeCatalogs()
	c := catalogApp(t, t.TempDir(), catalogs, nil)
	locales := c.path("locales")
	before, err := os.ReadFile(filepath.Join(locales, i18ngen.GoFile))
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	if err := catalogOverlay(c, work, overlay); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(locales, i18ngen.GoFile))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the project's accessors changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(locales, i18ngen.CatalogZipFile)); !os.IsNotExist(err) {
		t.Fatalf("the zip was written into the project: %v", err)
	}
	dir, err := goPackageDir(c, locales)
	if err != nil {
		t.Fatal(err)
	}
	gen, archive := overlay[filepath.Join(dir, i18ngen.GoFile)], overlay[filepath.Join(dir, i18ngen.CatalogZipFile)]
	if len(overlay) != 2 || gen == "" || archive == "" {
		t.Fatalf("overlay %v, want the accessors and the zip in %s", overlay, dir)
	}
	src, err := os.ReadFile(gen)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(src, []byte("//go:embed "+i18ngen.CatalogZipFile)) || bytes.Contains(src, []byte("*.json")) {
		t.Errorf("the overlaid accessors do not embed the zip:\n%s", src)
	}
	r, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	want := []string{"de.json", "en.json", "es.json", "fr.json", "ja.json", "zh-Hant.json"}
	if err := fstest.TestFS(r, want...); err != nil {
		t.Fatal(err)
	}
	for i, f := range r.File {
		if i >= len(want) || f.Name != want[i] || f.Method != zip.Deflate {
			t.Fatalf("entry %d is %q, method %d; want %q, deflated, of %v", i, f.Name, f.Method, want[i], want)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != catalogs[f.Name] {
			t.Errorf("%s is not the catalog as written", f.Name)
		}
	}

	// A file of the project is never replaced.
	writeFiles(t, locales, map[string]string{i18ngen.CatalogZipFile: "keep me"})
	if err := catalogOverlay(c, work, map[string]string{}); err == nil || !strings.Contains(err.Error(), "is in the way of embedding the catalogs") {
		t.Errorf("with %s in the project: %v", i18ngen.CatalogZipFile, err)
	}
}

// TestCatalogBuilds builds apps as mygo build does and as go build does,
// and checks that they say the same messages, and that compressing large
// catalogs makes the app smaller. The app's path goes through a symbolic
// link, which the overlay's paths must see through.
func TestCatalogBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds apps")
	}
	large, keys := largeCatalogs()
	for _, tc := range []struct {
		name     string
		catalogs map[string]string
		keys     []string
		compress bool
	}{
		{
			name:     "small",
			catalogs: map[string]string{"en.json": `{"greeting":"Hello!","save_as":"Save As…"}`, "zh-Hant.json": `{"greeting":"你好！"}`},
			keys:     []string{"greeting", "save_as"},
		},
		{name: "large", catalogs: large, keys: keys, compress: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			link := filepath.Join(t.TempDir(), "app")
			if err := os.Symlink(dir, link); err != nil {
				t.Logf("no symbolic link (%v): building in %s", err, dir)
				link = dir
			}
			c := catalogApp(t, link, tc.catalogs, tc.keys)
			t.Setenv("MYGO_INSPECTOR", "")
			exe := ""
			if runtime.GOOS == "windows" {
				exe = ".exe"
			}
			build := func(name string, flags ...string) ([]byte, int64) {
				t.Helper()
				out := filepath.Join(t.TempDir(), name+exe)
				if err := buildBinary(c, out, nil, append([]string{"-trimpath"}, flags...)...); err != nil {
					t.Fatal(err)
				}
				said, err := exec.Command(out).Output()
				if err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(out)
				if err != nil {
					t.Fatal(err)
				}
				return said, info.Size()
			}
			devSaid, devSize := build("dev")

			work := t.TempDir()
			overlay := map[string]string{}
			if err := catalogOverlay(c, work, overlay); err != nil {
				t.Fatal(err)
			}
			if got := len(overlay) > 0; got != tc.compress {
				t.Fatalf("compressed: %v, want %v", got, tc.compress)
			}
			flags := productionTags(false)
			if file, err := writeOverlay(filepath.Join(work, "overlay.json"), overlay); err != nil {
				t.Fatal(err)
			} else if file != "" {
				flags = append(flags, "-overlay", file)
			}
			prodSaid, prodSize := build("prod", flags...)
			if !bytes.Equal(devSaid, prodSaid) {
				t.Errorf("the apps say different messages:\ngo build:\n%s\nmygo build:\n%s", devSaid, prodSaid)
			}
			t.Logf("go build: %d bytes; mygo build: %d bytes", devSize, prodSize)
			if tc.compress && prodSize >= devSize-int64(minCatalogSaving) {
				t.Errorf("compressing the catalogs saved %d bytes", devSize-prodSize)
			}
		})
	}
}
