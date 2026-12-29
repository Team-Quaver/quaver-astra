package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
)

func TestWebPage(t *testing.T) {
	c := &Config{Name: `The "Demo" <App>`}
	page := webPage(c, "demo.0123abcd.wasm", "icon.png", false, "")
	for _, want := range []string{`<title>The &#34;Demo&#34; &lt;App&gt;</title>`, `fetch("demo.0123abcd.wasm")`, `src="wasm_exec.js"`, `rel="icon" href="icon.png"`, `id="mygo-loading" class="spinner"`, `interactive-widget=resizes-content`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s:\n%s", want, page)
		}
	}
	if strings.Contains(page, devEvents) || strings.Contains(page, "MYGO_ENV") {
		t.Error("a production page listens to mygo dev")
	}
	dev := webPage(c, "app.wasm", "", true, "")
	for _, want := range []string{devEvents, `MYGO_ENV: "development"`, "build-error", `fetch("app.wasm")`} {
		if !strings.Contains(dev, want) {
			t.Errorf("the development page lacks %s", want)
		}
	}
	if strings.Contains(dev, `rel="icon"`) {
		t.Error("a page without an icon links one")
	}
}

func TestWebPageBasePath(t *testing.T) {
	for _, base := range []string{"/", "my app/"} {
		c := &Config{WebBasePath: base}
		c.applyDefaults()
		page := webPage(c, "demo.0123abcd.wasm", "icon.png", false, "")
		prefix := "/"
		if base != "/" {
			prefix = "/my%20app/"
		}
		for _, asset := range []string{`fetch("` + prefix + `demo.0123abcd.wasm")`, `src="` + prefix + `wasm_exec.js"`, `href="` + prefix + `icon.png"`} {
			if !strings.Contains(page, asset) {
				t.Errorf("base %q: the page lacks %s", base, asset)
			}
		}
	}
}

func TestIsWebPlatform(t *testing.T) {
	for p, want := range map[string]bool{"web": true, "js/wasm": true, "linux/amd64": false, "wasm": false} {
		if isWebPlatform(p) != want {
			t.Errorf("isWebPlatform(%q) = %v", p, !want)
		}
	}
}

// TestWebDev serves the development page and its build, and tells pages
// of new builds and failed ones.
func TestWebDev(t *testing.T) {
	d := &webDev{c: &Config{Name: "Demo"}, loader: []byte("// wasm_exec.js"), clients: map[chan [2]string]bool{}}
	d.wasm = []byte("\x00asm")
	srv := httptest.NewServer(d)
	defer srv.Close()
	get := func(path string) (string, string) {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b), res.Header.Get("Content-Type")
	}
	if page, typ := get("/"); !strings.Contains(page, devEvents) || !strings.HasPrefix(typ, "text/html") {
		t.Errorf("/ is %s: %s", typ, page)
	}
	if wasm, typ := get("/app.wasm"); wasm != "\x00asm" || typ != "application/wasm" {
		t.Errorf("/app.wasm is %q, %s", wasm, typ)
	}
	if js, _ := get("/wasm_exec.js"); js != "// wasm_exec.js" {
		t.Errorf("/wasm_exec.js is %q", js)
	}

	res, err := http.Get(srv.URL + devEvents)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	events := bufio.NewReader(res.Body)
	next := func() string {
		done := make(chan string, 1)
		go func() {
			var b strings.Builder
			for {
				line, err := events.ReadString('\n')
				if err != nil || line == "\n" {
					break
				}
				b.WriteString(line)
			}
			done <- b.String()
		}()
		select {
		case e := <-done:
			return e
		case <-time.After(wait.Guard):
			t.Fatal("no event")
			return ""
		}
	}
	if e := next(); !strings.HasPrefix(e, "event: hello") {
		t.Fatalf("first event %q", e)
	}
	d.broadcast("build-error", `"main.go:1: oops"`)
	if e := next(); !strings.Contains(e, "event: build-error") || !strings.Contains(e, "oops") {
		t.Errorf("failure %q", e)
	}
	d.broadcast("reload", "{}")
	if e := next(); !strings.HasPrefix(e, "event: reload") {
		t.Errorf("build %q", e)
	}
}

func TestWebDevRoutes(t *testing.T) {
	d := &webDev{c: &Config{WebBasePath: "/app/", Icon: "icon.svg"}, icon: []byte("<svg/>"), loader: []byte("// loader"), wasm: []byte("\x00asm")}
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		d.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	for _, path := range []string{"/app", "/app/", "/app/index.html", "/app/auth/callback?code=a.b&state=ok"} {
		if w := get(path); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `fetch("/app/app.wasm")`) {
			t.Errorf("%s did not load the app", path)
		}
	}
	for path, want := range map[string]string{"/app/wasm_exec.js": "// loader", "/app/app.wasm": "\x00asm", "/app/icon.svg": "<svg/>"} {
		if w := get(path); w.Body.String() != want {
			t.Errorf("%s served %q", path, w.Body.String())
		}
	}
	for _, path := range []string{"/apple/42", "/app/missing.wasm", "/app/notes/app.js", "/app/style.css", "/app/missing.svg", "/app/favicon.ico", "/app/a.png", "/app/a.js.map"} {
		if w := get(path); w.Code != http.StatusNotFound {
			t.Errorf("%s returned %d", path, w.Code)
		}
	}
	// What a tab opens is a route, whatever its name.
	r := httptest.NewRequest("GET", "/app/files/readme.md", nil)
	r.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
	w := httptest.NewRecorder()
	if d.ServeHTTP(w, r); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `fetch("/app/app.wasm")`) {
		t.Errorf("opening /app/files/readme.md returned %d, not the app", w.Code)
	}
	d.c.WebBasePath = ""
	if w := get("/notes/42"); w.Code != http.StatusNotFound {
		t.Errorf("without webBasePath, /notes/42 returned %d", w.Code)
	}
}

func TestWebDevReloadsConfig(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles programs")
	}
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":         "module example.com/webdev\n\n" + goDirective(t) + "\n",
		"mygo.json":      `{"name":"Before","main":"./before","icon":"before.png","webBasePath":"/app/"}`,
		"before/main.go": "package main\nfunc main() {}\n",
		"before.png":     "before icon",
	})
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	icon, err := webIcon(c)
	if err != nil {
		t.Fatal(err)
	}
	d := &webDev{c: c, icon: icon, origin: "http://localhost:5174"}
	wasm := filepath.Join(t.TempDir(), "app.wasm")
	if !d.build(context.Background(), wasm, "") {
		t.Fatal(d.failure)
	}
	client := make(chan [2]string, 1)
	d.clients = map[chan [2]string]bool{client: true}
	writeFiles(t, dir, map[string]string{
		"mygo.json":     `{"name":"After","main":"./after","icon":"after.svg","webBasePath":"/new/"}`,
		"after/main.go": "package main\nfunc main() {}\n",
		"after.svg":     "<svg></svg>",
	})
	if err := os.RemoveAll(filepath.Join(dir, "before")); err != nil {
		t.Fatal(err)
	}
	if !d.build(context.Background(), wasm, "mygo.json changed") {
		t.Fatalf("rebuild did not use the new entry point: %s", d.failure)
	}
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		d.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if event := wait.For(t, "the new app URL", client); event != [2]string{"move", "/new/"} {
		t.Fatalf("the open page received %q", event)
	}
	if got := d.url(); got != "http://localhost:5174/new/" {
		t.Errorf("the dev server opens %q", got)
	}
	page := get("/new/").Body.String()
	if !strings.Contains(page, "<title>After</title>") || !strings.Contains(page, `href="/new/icon.svg"`) {
		t.Errorf("page uses stale config: %s", page)
	}
	if icon := get("/new/icon.svg"); icon.Code != http.StatusOK || icon.Body.String() != "<svg></svg>" {
		t.Errorf("icon was not reloaded: %d %q", icon.Code, icon.Body.String())
	}
	if old := get("/new/icon.png"); old.Code != http.StatusNotFound {
		t.Errorf("old icon still served: %d", old.Code)
	}
	good := get("/new/app.wasm").Body.Bytes()
	if !bytes.HasPrefix(good, []byte("\x00asm")) {
		t.Fatal("rebuild did not serve WebAssembly")
	}
	writeFiles(t, dir, map[string]string{"mygo.json": `{`})
	if d.build(context.Background(), wasm, "mygo.json changed") || d.failure == "" {
		t.Fatal("invalid config did not fail the build")
	}
	if get("/new/").Body.String() != page || !bytes.Equal(get("/new/app.wasm").Body.Bytes(), good) {
		t.Error("a failed rebuild replaced the last successful build")
	}
}

// TestBuildWeb builds the native template for browsers: the page loads the
// WebAssembly it names, next to Go's loader.
func TestBuildWeb(t *testing.T) {
	if testing.Short() {
		t.Skip("building the app")
	}
	dir := t.TempDir()
	data := templateData{Name: "Web Demo", Slug: "web-demo", Module: "web-demo", Identifier: "com.example.webdemo"}
	if err := writeTemplate(dir, nativeTemplate, data); err != nil {
		t.Fatal(err)
	}
	checkout, _ := filepath.Abs(filepath.Join("..", ".."))
	sum, _ := os.ReadFile(filepath.Join(checkout, "go.sum"))
	gomod := "module web-demo\n\ngo " + goVersion() + "\n\nrequire github.com/egoist/mygo v0.0.0\n\nreplace github.com/egoist/mygo => " + checkout + "\n"
	if os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644) != nil || os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644) != nil {
		t.Fatal("cannot write the module")
	}
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOWORK", "off")
	if err := runBuild([]string{"-platform", "web", dir}); err != nil {
		t.Fatal(err)
	}
	web := filepath.Join(dir, "build", "web")
	page, err := os.ReadFile(filepath.Join(web, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`fetch\("(web-demo\.[0-9a-f]{12}\.wasm)"\)`).FindSubmatch(page)
	if m == nil {
		t.Fatalf("the page names no WebAssembly:\n%s", page)
	}
	wasm, err := os.ReadFile(filepath.Join(web, string(m[1])))
	if err != nil || !bytes.HasPrefix(wasm, []byte("\x00asm")) {
		t.Fatalf("%s is no WebAssembly: %v", m[1], err)
	}
	if _, err := os.Stat(filepath.Join(web, "wasm_exec.js")); err != nil {
		t.Error(err)
	}

	t.Run("replace read-only files", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("directory permissions are not enforced by chmod on Windows")
		}
		// A previous build may contain files that cannot be deleted.
		// Replacing it must not remove the rest of the site first.
		locked := filepath.Join(web, "old-assets")
		if err := os.Mkdir(locked, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(locked, "old.txt"), []byte("old asset"), 0o644); err != nil {
			t.Fatal(err)
		}
		oldDir, err := os.Open(locked)
		if err != nil {
			t.Fatal(err)
		}
		// The old directory can move during the build. Its open handle
		// lets cleanup restore its permissions wherever it ends up.
		t.Cleanup(func() {
			if err := oldDir.Chmod(0o755); err != nil {
				t.Error(err)
			}
			oldDir.Close()
		})
		if err := oldDir.Chmod(0o555); err != nil {
			t.Fatal(err)
		}
		probe, err := os.Create(filepath.Join(locked, "probe"))
		if err == nil {
			probe.Close()
			t.Skip("directory permissions do not prevent writes for this user")
		}
		if !os.IsPermission(err) {
			t.Fatal(err)
		}
		if err := runBuild([]string{"-platform", "js/wasm", dir}); err != nil {
			t.Error(err)
		}
		for _, name := range []string{"index.html", string(m[1]), "wasm_exec.js"} {
			if _, err := os.Stat(filepath.Join(web, name)); err != nil {
				t.Error(err)
			}
		}
		if _, err := os.Stat(filepath.Join(web, "old-assets")); !os.IsNotExist(err) {
			t.Errorf("old assets remain in the new build: %v", err)
		}
	})
}

func TestWebLDFlags(t *testing.T) {
	t.Setenv("MYGO_LDFLAGS", "")
	c := &Config{
		Name:       "Bob's Web App",
		Version:    "2.3.4",
		Identifier: "com.example.webmeta",
		URLSchemes: []string{"webmeta"},
		FileAssociations: []FileAssociation{
			{Ext: []string{"md"}, Platforms: []string{"darwin"}},
			{Ext: []string{"txt"}},
		},
	}
	prod := webLDFlags(c, false)
	wantProd := `-s -w -X "github.com/egoist/mygo.packageName=Bob's Web App"` +
		` -X github.com/egoist/mygo.packageVersion=2.3.4` +
		` -X github.com/egoist/mygo.packageIdentifier=com.example.webmeta` +
		` -X github.com/egoist/mygo.packageURLSchemes=webmeta` +
		` -X github.com/egoist/mygo.packageFileExtensions=txt` +
		` -X github.com/egoist/mygo.production=1`
	if prod != wantProd {
		t.Errorf("webLDFlags(false) =\n%s\nwant\n%s", prod, wantProd)
	}
	dev := webLDFlags(c, true)
	if strings.Contains(dev, "mygo.production=1") {
		t.Errorf("webLDFlags(true) sets production=1: %s", dev)
	}
	if !strings.Contains(dev, `packageName=Bob's Web App`) || !strings.Contains(dev, "packageVersion=2.3.4") {
		t.Errorf("webLDFlags(true) lacks package metadata: %s", dev)
	}
	t.Setenv("MYGO_LDFLAGS", "-X github.com/egoist/mygo.packageVersion=override")
	withExtra := webLDFlags(c, false)
	if !strings.HasSuffix(withExtra, " -X github.com/egoist/mygo.packageVersion=override") {
		t.Errorf("MYGO_LDFLAGS did not come last: %s", withExtra)
	}
}

// TestBuildWebPackageMetadata verifies that both `mygo build -platform web`
// and `mygo dev -web` link the configured app name, version, and identifier
// into the compiled WebAssembly binary so App.Name, App.Version, and
// App.IsPackaged work in browsers (including -version overrides and dev
// config reloads).
func TestBuildWebPackageMetadata(t *testing.T) {
	if testing.Short() {
		t.Skip("building the app")
	}
	dir := t.TempDir()
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(checkout, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{
		"go.mod": "module web-meta-probe\n\n" + goDirective(t) + "\n\nrequire github.com/egoist/mygo v0.0.0\n\nreplace github.com/egoist/mygo => " + filepath.ToSlash(checkout) + "\n",
		"go.sum": string(sum),
		"mygo.json": `{
			"name": "Bob's Web App",
			"identifier": "com.example.webmeta",
			"version": "1.9.0",
			"out": "build"
		}`,
		"main.go": `package main

import (
	"fmt"

	"github.com/egoist/mygo"
)

func main() {
	fmt.Printf("%s|%s|%t|%t\n", mygo.App.Name(), mygo.App.Version(), mygo.App.IsPackaged(), mygo.IsDev())
}
`,
	})
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOWORK", "off")

	node, _ := exec.LookPath("node")
	runner := ""
	if root := goEnv("GOROOT"); root != "" {
		p := filepath.Join(root, "lib", "wasm", "wasm_exec_node.js")
		if _, err := os.Stat(p); err == nil {
			runner = p
		}
	}
	checkWasm := func(t *testing.T, wasmPath, wantName, wantID, wantVer string, wantDev bool, absent ...string) {
		t.Helper()
		data, err := os.ReadFile(wasmPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(data, []byte("\x00asm")) {
			t.Fatalf("%s is not WebAssembly", wasmPath)
		}
		for _, want := range []string{wantName, wantID, wantVer} {
			if !bytes.Contains(data, []byte(want)) {
				t.Errorf("%s lacks linked metadata %q", filepath.Base(wasmPath), want)
			}
		}
		for _, unwanted := range absent {
			if bytes.Contains(data, []byte(unwanted)) {
				t.Errorf("%s unexpectedly contains %q", filepath.Base(wasmPath), unwanted)
			}
		}
		if node != "" && runner != "" {
			cmd := exec.Command(node, runner, wasmPath)
			// Go's wasm_exec.js caps total argv+env at 8 KB, so pass a minimal
			// environment rather than inheriting the host's full env block.
			if root := os.Getenv("SystemRoot"); root != "" {
				cmd.Env = []string{"SystemRoot=" + root}
			} else {
				cmd.Env = []string{}
			}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("running %s under node failed: %v\n%s", wasmPath, err, out)
			}
			want := wantName + "|" + wantVer + "|true|false"
			if wantDev {
				want = wantName + "|" + wantVer + "|true|true"
			}
			if got := strings.TrimSpace(string(out)); got != want {
				t.Errorf("runtime App metadata = %q, want %q", got, want)
			}
		}
	}

	// Production build with -version overriding mygo.json.
	if err := runBuild([]string{"-platform", "web", "-version", "2.3.4", dir}); err != nil {
		t.Fatal(err)
	}
	webDir := filepath.Join(dir, "build", "web")
	page, err := os.ReadFile(filepath.Join(webDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`fetch\("(bob-s-web-app\.[0-9a-f]{12}\.wasm)"\)`).FindSubmatch(page)
	if m == nil {
		t.Fatalf("index.html names no WebAssembly:\n%s", page)
	}
	checkWasm(t, filepath.Join(webDir, string(m[1])), "Bob's Web App", "com.example.webmeta", "2.3.4", false, "1.9.0")

	// Development build via webDev.build and config reload.
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	d := &webDev{c: c, origin: "http://localhost:5174"}
	devWasm := filepath.Join(t.TempDir(), "app.wasm")
	if !d.build(context.Background(), devWasm, "") {
		t.Fatal(d.failure)
	}
	checkWasm(t, devWasm, "Bob's Web App", "com.example.webmeta", "1.9.0", true)

	writeFiles(t, dir, map[string]string{
		"mygo.json": `{
			"name": "Renamed Web App",
			"identifier": "com.example.renamed",
			"version": "3.0.0",
			"out": "build"
		}`,
	})
	if !d.build(context.Background(), devWasm, "mygo.json changed") {
		t.Fatal(d.failure)
	}
	checkWasm(t, devWasm, "Renamed Web App", "com.example.renamed", "3.0.0", true, "1.9.0")
}
