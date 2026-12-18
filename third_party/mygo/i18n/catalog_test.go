package i18n

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/egoist/mygo/internal/i18nlink"
)

// resetRegistry forgets the catalogs a test registered.
func resetRegistry(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		registry.mu.Lock()
		registry.catalogs = nil
		i18nlink.CatalogVersion.Add(1)
		registry.mu.Unlock()
	})
}

func files(m map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, data := range m {
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return fsys
}

var appFiles = map[string]string{
	"en.json": `{
		"@@locale": "en",
		"hello": "Hello, {name}!",
		"@hello": {"description": "A greeting.", "placeholders": {"name": {"type": "String"}}},
		"color": "Color",
		"files": "{n, plural, one {# file} other {# files}}",
		"onlyEnglish": "Only in English",
		"broken": "Fine in English"
	}`,
	"en-001.json":  `{"color": "Colour"}`,
	"de.json":      `{"@@locale": "de", "hello": "Hallo, {name}!", "files": "{n, plural, one {# Datei} other {# Dateien}}", "broken": "{kaputt"}`,
	"zh-Hans.json": `{"hello": "你好，{name}！"}`,
	"zh-Hant.json": `{"hello": "你好，{name}！", "color": "顏色"}`,
	"pt.json":      `{"color": "Cor"}`,
	"pt-PT.json":   `{"hello": "Olá, {name}!"}`,
}

func TestNewCatalog(t *testing.T) {
	c, err := NewCatalog(files(appFiles), "en")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := c.Languages(), []string{"en", "de", "en-001", "pt", "pt-PT", "zh-Hans", "zh-Hant"}; !slices.Equal(got, want) {
		t.Errorf("Languages() = %v, want %v", got, want)
	}
	if c.Source() != "en" || c.Namespace() != "" {
		t.Errorf("Source() = %q, Namespace() = %q", c.Source(), c.Namespace())
	}
	for _, bad := range []struct {
		files  map[string]string
		source string
		want   string
	}{
		{map[string]string{"en.json": "{}"}, "", "not a language"},
		{map[string]string{"en.json": "{}"}, "en-XA", "not a language"},
		{map[string]string{"de.json": "{}"}, "en", "no en.json"},
		{map[string]string{"en.json": "{}", "zh_CN.json": "{}"}, "en", "zh_CN.json is not named"},
		{map[string]string{"en.json": "{}", "EN-gb.json": "{}"}, "en", "EN-gb.json is not named"},
		{map[string]string{"en.json": "{}", "messages.json": "{}"}, "en", "messages.json is not named"},
		{map[string]string{"en.json": "{}", "en-XA.json": "{}"}, "en", "pseudo"},
	} {
		_, err := NewCatalog(files(bad.files), bad.source)
		if err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("NewCatalog(%v, %q) = %v, want an error saying %q", slices.Collect(func(yield func(string) bool) {
				for k := range bad.files {
					yield(k)
				}
			}), bad.source, err, bad.want)
		}
	}
	if _, err := NewLibraryCatalog(files(appFiles), "en", "my.go"); err == nil {
		t.Error("a namespace with a dot")
	}
}

func TestCatalogFormat(t *testing.T) {
	c, err := NewCatalog(files(appFiles), "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		locale, key string
		args        map[string]any
		want        string
	}{
		{"en", "hello", map[string]any{"name": "Ada"}, "Hello, Ada!"},
		{"", "hello", map[string]any{"name": "Ada"}, "Hello, Ada!"},
		{"de", "hello", map[string]any{"name": "Ada"}, "Hallo, Ada!"},
		{"de-CH", "hello", map[string]any{"name": "Ada"}, "Hallo, Ada!"},
		{"de", "color", nil, "Color"},            // falls back to the source
		{"de", "broken", nil, "Fine in English"}, // de's does not parse
		{"en-AU", "color", nil, "Colour"},        // en-AU -> en-001
		{"en-GB", "hello", map[string]any{"name": "Ada"}, "Hello, Ada!"},
		{"en-US", "color", nil, "Color"}, // en-US -> en
		{"zh-TW", "color", nil, "顏色"},    // matched to zh-Hant
		{"zh-Hant-HK", "color", nil, "顏色"},
		{"zh-CN", "color", nil, "Color"}, // zh-Hans has none; never zh-Hant's
		{"zh", "hello", map[string]any{"name": "Ada"}, "你好，Ada！"},
		{"pt-AO", "hello", map[string]any{"name": "Ada"}, "Olá, Ada!"}, // pt-AO -> pt-PT
		{"pt-AO", "color", nil, "Cor"},                                 // pt-PT -> pt
		{"pt-BR", "hello", map[string]any{"name": "Ada"}, "Hello, Ada!"},
		{"fr", "hello", map[string]any{"name": "Ada"}, "Hello, Ada!"},
		{"C", "color", nil, "Color"},
		{"de", "missing", nil, "missing"},
		{"de", "files", map[string]any{"n": 1}, "1 Datei"},
		// English's plural rules for an English message, whatever the
		// locale: French says one for 0.
		{"fr", "files", map[string]any{"n": 0}, "0 files"},
		{"en-XA", "color", nil, "[Çöļöŕ one]"},
		{"en-XA", "missing", nil, "missing"},
		{"ar-XB", "color", nil, rlm + rlo + "Color" + pdf + rlm},
	} {
		if got := c.Format(x.locale, x.key, x.args); got != x.want {
			t.Errorf("Format(%q, %q) = %q, want %q", x.locale, x.key, got, x.want)
		}
	}
	m, lang, ok := c.Message("en-AU", "color")
	if !ok || lang != "en-001" || m.String() != "Colour" {
		t.Errorf("Message(en-AU, color) = %v, %q, %v", m, lang, ok)
	}
	if _, _, ok := c.Message("en", "nope"); ok {
		t.Error("Message of a missing key")
	}
}

// countingFS counts the files it opens.
type countingFS struct {
	fs.FS
	mu     sync.Mutex
	opened map[string]int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.mu.Lock()
	c.opened[name]++
	c.mu.Unlock()
	return c.FS.Open(name)
}

func TestCatalogLazyAndConcurrent(t *testing.T) {
	fsys := &countingFS{FS: files(appFiles), opened: map[string]int{}}
	c, err := NewCatalog(fsys, "en")
	if err != nil {
		t.Fatal(err)
	}
	delete(fsys.opened, ".") // listed, not read
	if len(fsys.opened) != 0 {
		t.Fatalf("NewCatalog read %v", fsys.opened)
	}
	var wg sync.WaitGroup
	var bad atomic.Int32
	for i := range 32 {
		wg.Go(func() {
			locale := []string{"de", "en", "zh-TW", "en-AU"}[i%4]
			want := map[string]string{"de": "Hallo, Ada!", "en": "Hello, Ada!", "zh-TW": "你好，Ada！", "en-AU": "Hello, Ada!"}[locale]
			for range 100 {
				if c.Format(locale, "hello", map[string]any{"name": "Ada"}) != want {
					bad.Add(1)
				}
			}
		})
	}
	wg.Wait()
	if bad.Load() != 0 {
		t.Errorf("%d wrong messages", bad.Load())
	}
	for name, n := range fsys.opened {
		if n != 1 {
			t.Errorf("read %s %d times", name, n)
		}
	}
	if fsys.opened["pt.json"] != 0 || fsys.opened["de.json"] != 1 {
		t.Errorf("read %v", fsys.opened)
	}
}

var libFiles = map[string]string{
	"en.json":      `{"cancel": "Cancel", "quitApp": "Quit {app}", "close": "Close"}`,
	"zh-Hans.json": `{"cancel": "取消", "quitApp": "退出{app}"}`,
	"zh-Hant.json": `{"cancel": "取消", "quitApp": "結束{app}"}`,
}

func TestLibraryCatalog(t *testing.T) {
	resetRegistry(t)
	lib, err := NewLibraryCatalog(files(libFiles), "en", "mygo")
	if err != nil {
		t.Fatal(err)
	}
	// Without an app's catalog: the library's own.
	if got := lib.Format("zh-TW", "cancel", nil); got != "取消" {
		t.Errorf("zh-TW cancel = %q", got)
	}
	if got := lib.Format("de", "cancel", nil); got != "Cancel" {
		t.Errorf("de cancel = %q", got)
	}

	app, err := NewCatalog(files(map[string]string{
		"de.json":      `{"title": "Titel", "mygo.cancel": "Abbrechen"}`,
		"en.json":      `{"title": "Title", "mygo.close": "Dismiss"}`,
		"zh-Hans.json": `{"title": "标题", "mygo.quitApp": "退出 {app}"}`,
		"zh-TW.json":   `{"title": "標題"}`,
	}), "de")
	if err != nil {
		t.Fatal(err)
	}
	Register(app)
	Register(app) // once
	if got, want := Languages(), []string{"de", "en", "zh-Hans", "zh-TW"}; !slices.Equal(got, want) {
		t.Errorf("Languages() = %v, want %v", got, want)
	}
	for _, x := range []struct {
		locale, key string
		want        string
	}{
		{"de", "cancel", "Abbrechen"},          // the app's translation
		{"de-AT", "cancel", "Abbrechen"},       // along the chain
		{"en", "close", "Dismiss"},             // the app's change
		{"en", "cancel", "Cancel"},             // the library's
		{"zh-Hans", "quitApp", "退出 Notes"},     // the app's change
		{"zh-Hans", "cancel", "取消"},            // the library's
		{"zh-TW", "quitApp", "結束Notes"},        // the library's zh-Hant
		{"ja", "cancel", "Abbrechen"},          // the app's source language
		{"ja", "close", "Dismiss"},             // the library's source, as the app changed it
		{"ja", "quitApp", "Quit Notes"},        // the library's source
		{"", "cancel", "Abbrechen"},            // "": the app's source language
		{"en-XA", "cancel", "[Åƀƀŕéçĥéñ one]"}, // the app's source language, transformed
		{"de", "missing", "missing"},
	} {
		if got := lib.Format(x.locale, x.key, map[string]any{"app": "Notes"}); got != x.want {
			t.Errorf("library Format(%q, %q) = %q, want %q", x.locale, x.key, got, x.want)
		}
	}
	// The app's own keys are not the library's.
	if got := lib.Format("de", "title", nil); got != "title" {
		t.Errorf("library Format(de, title) = %q", got)
	}
	if got := app.Format("zh-TW", "title", nil); got != "標題" {
		t.Errorf("app Format(zh-TW, title) = %q", got)
	}

	defer func() {
		if recover() == nil {
			t.Error("Register of a library's catalog did not panic")
		}
	}()
	Register(lib)
}

func TestLocaleFunc(t *testing.T) {
	t.Cleanup(func() { SetLocaleFunc(nil) })
	if Locale() != "" {
		t.Errorf("Locale() = %q before SetLocaleFunc", Locale())
	}
	SetLocaleFunc(func() string { return "de" })
	if Locale() != "de" {
		t.Errorf("Locale() = %q", Locale())
	}
	SetLocaleFunc(nil)
	if Locale() != "" {
		t.Errorf("Locale() = %q after SetLocaleFunc(nil)", Locale())
	}
}

func BenchmarkCatalogFormat(b *testing.B) {
	c, err := NewCatalog(files(appFiles), "en")
	if err != nil {
		b.Fatal(err)
	}
	args := map[string]any{"n": 3}
	for b.Loop() {
		_ = c.Format("de", "files", args)
	}
}

func ExampleCatalog_Format() {
	c, _ := NewCatalog(fstest.MapFS{
		"en.json": {Data: []byte(`{"files": "{n, plural, =0 {No files} one {# file} other {# files}}"}`)},
		"de.json": {Data: []byte(`{"files": "{n, plural, =0 {Keine Dateien} one {# Datei} other {# Dateien}}"}`)},
	}, "en")
	fmt.Println(c.Format("en", "files", map[string]any{"n": 1}))
	fmt.Println(c.Format("de-AT", "files", map[string]any{"n": 0}))
	fmt.Println(c.Format("en-XA", "files", map[string]any{"n": 3}))
	// Output:
	// 1 file
	// Keine Dateien
	// [3 ƒîļéš one]
}

func TestCatalogFormatKeepsTexts(t *testing.T) {
	c, err := NewCatalog(files(appFiles), "en")
	if err != nil {
		t.Fatal(err)
	}
	first := c.Format("de", "title", nil)
	if allocs := testing.AllocsPerRun(100, func() {
		if c.Format("de", "title", nil) != first {
			t.Fatal("the message changed")
		}
	}); allocs != 0 {
		t.Errorf("a kept message allocates %v times", allocs)
	}
}

func BenchmarkCatalogText(b *testing.B) {
	c, err := NewCatalog(files(appFiles), "en")
	if err != nil {
		b.Fatal(err)
	}
	c.Format("de", "title", nil)
	b.ReportAllocs()
	for b.Loop() {
		_ = c.Format("de", "title", nil)
	}
}

// TestCatalogAdd checks the translations a catalog takes from elsewhere,
// as MyGo's own strings take those of the packages an app imports.
func TestCatalogAdd(t *testing.T) {
	c, err := NewLibraryCatalog(files(map[string]string{"en.json": `{"undo": "Undo", "redo": "Redo"}`}), "en", "lib")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Format("de", "undo", nil); got != "Undo" {
		t.Fatalf("before German was added: %q", got)
	}
	if err := c.Add(files(map[string]string{"de.json": `{"undo": "Rückgängig"}`})); err != nil {
		t.Fatal(err)
	}
	if err := c.Add(files(map[string]string{"zh-Hant.json": `{"undo": "復原"}`})); err != nil {
		t.Fatal(err)
	}
	if got, want := c.Languages(), []string{"en", "de", "zh-Hant"}; !slices.Equal(got, want) {
		t.Errorf("Languages() = %v, want %v", got, want)
	}
	for _, tc := range [][3]string{{"de", "undo", "Rückgängig"}, {"de-AT", "undo", "Rückgängig"}, {"de", "redo", "Redo"}, {"zh-TW", "undo", "復原"}} {
		if got := c.Format(tc[0], tc[1], nil); got != tc[2] {
			t.Errorf("Format(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
	if err := c.Add(files(map[string]string{"de.json": `{}`})); err == nil {
		t.Error("adding German twice did not fail")
	}
	if err := c.Add(files(map[string]string{"german.json": `{}`})); err == nil {
		t.Error("a file not named after a language was added")
	}
}

func TestCatalogSetAndRemove(t *testing.T) {
	resetRegistry(t)
	lib, err := NewLibraryCatalog(files(libFiles), "en", "mygo")
	if err != nil {
		t.Fatal(err)
	}
	app, err := NewCatalog(files(map[string]string{
		"en.json":      `{"title": "Title", "only": "English only", "mygo.cancel": "Stop"}`,
		"zh-Hans.json": `{"title": "旧标题", "mygo.cancel": "旧取消"}`,
	}), "en")
	if err != nil {
		t.Fatal(err)
	}

	var notifications atomic.Int32
	prevHook := i18nlink.OnCatalogChanged.Load()
	hook := func() { notifications.Add(1) }
	i18nlink.OnCatalogChanged.Store(&hook)
	t.Cleanup(func() { i18nlink.OnCatalogChanged.Store(prevHook) })

	Register(app)
	if notifications.Load() != 1 {
		t.Fatalf("Register notifications = %d, want 1", notifications.Load())
	}

	// Warm caches for both app and library catalogs.
	if got := app.Format("zh-Hans", "title", nil); got != "旧标题" {
		t.Fatalf("before Set: app title = %q", got)
	}
	if got := lib.Format("zh-Hans", "cancel", nil); got != "旧取消" {
		t.Fatalf("before Set: lib cancel = %q", got)
	}

	// Set replaces an existing language and adds a new one at the same time.
	if err := app.Set(files(map[string]string{
		"zh-Hans.json": `{"title": "新标题", "mygo.cancel": "新取消"}`,
		"de.json":      `{"title": "Titel", "mygo.cancel": "Abbrechen"}`,
	})); err != nil {
		t.Fatal(err)
	}
	if notifications.Load() != 2 {
		t.Errorf("Set notifications = %d, want 2", notifications.Load())
	}
	if got, want := app.Languages(), []string{"en", "de", "zh-Hans"}; !slices.Equal(got, want) {
		t.Errorf("app.Languages() = %v, want %v", got, want)
	}
	if got, want := Languages(), []string{"en", "de", "zh-Hans"}; !slices.Equal(got, want) {
		t.Errorf("Languages() = %v, want %v", got, want)
	}
	if got := app.Format("zh-Hans", "title", nil); got != "新标题" {
		t.Errorf("after Set: app title = %q, want 新标题", got)
	}
	if got := lib.Format("zh-Hans", "cancel", nil); got != "新取消" {
		t.Errorf("after Set: lib cancel = %q, want 新取消", got)
	}
	if got := lib.Format("de", "cancel", nil); got != "Abbrechen" {
		t.Errorf("after Set: lib de cancel = %q, want Abbrechen", got)
	}

	// Set can also replace the source language while keeping it first.
	if err := app.Set(files(map[string]string{
		"en.json": `{"title": "Updated Title", "only": "New English only", "mygo.cancel": "Abort"}`,
	})); err != nil {
		t.Fatal(err)
	}
	if got := app.Languages()[0]; got != "en" {
		t.Errorf("source language moved to %q", got)
	}
	if got := app.Format("en", "title", nil); got != "Updated Title" {
		t.Errorf("updated source title = %q", got)
	}
	if got := app.Format("de", "only", nil); got != "New English only" {
		t.Errorf("fallback to updated source = %q", got)
	}

	// Empty Set and invalid Set leave catalog unchanged and do not notify.
	before := notifications.Load()
	if err := app.Set(files(map[string]string{})); err != nil {
		t.Errorf("empty Set: %v", err)
	}
	if err := app.Set(files(map[string]string{"not_a_tag.json": `{}`})); err == nil {
		t.Error("invalid Set did not fail")
	}
	if notifications.Load() != before {
		t.Errorf("no-op/failed Set notified: %d -> %d", before, notifications.Load())
	}

	// Remove rejects source language and invalid tags atomically.
	if err := app.Remove("en"); err == nil {
		t.Error("Remove(source) did not fail")
	}
	if err := app.Remove("de", "en"); err == nil {
		t.Error("Remove(de, source) did not fail")
	}
	if err := app.Remove("de", "not a tag"); err == nil {
		t.Error("Remove(de, invalid) did not fail")
	}
	if got, want := app.Languages(), []string{"en", "de", "zh-Hans"}; !slices.Equal(got, want) {
		t.Errorf("failed Remove mutated catalog: %v", got)
	}

	// Removing absent tags or no tags is a no-op.
	if err := app.Remove(); err != nil {
		t.Errorf("Remove() = %v", err)
	}
	if err := app.Remove("fr"); err != nil {
		t.Errorf("Remove(absent) = %v", err)
	}
	if notifications.Load() != before {
		t.Errorf("no-op Remove notified: %d -> %d", before, notifications.Load())
	}

	// Remove normalizes tags and removes overrides from library lookups.
	if err := app.Remove("zh_hans"); err != nil {
		t.Fatal(err)
	}
	if notifications.Load() != before+1 {
		t.Errorf("Remove notifications = %d, want %d", notifications.Load(), before+1)
	}
	if got, want := app.Languages(), []string{"en", "de"}; !slices.Equal(got, want) {
		t.Errorf("after Remove(zh-Hans): app.Languages() = %v, want %v", got, want)
	}
	if got, want := Languages(), []string{"en", "de"}; !slices.Equal(got, want) {
		t.Errorf("after Remove(zh-Hans): Languages() = %v, want %v", got, want)
	}
	if got := app.Format("zh-Hans", "title", nil); got != "Updated Title" {
		t.Errorf("after Remove(zh-Hans): app title = %q, want fallback to source", got)
	}
	if got := lib.Format("zh-Hans", "cancel", nil); got != "取消" {
		t.Errorf("after Remove(zh-Hans): lib cancel = %q, want library's own 取消", got)
	}

	// Unregister drops the catalog's languages and overrides.
	Unregister(app)
	Unregister(app) // idempotent
	if got := Languages(); got != nil {
		t.Errorf("after Unregister: Languages() = %v, want nil", got)
	}
	if got := lib.Format("de", "cancel", nil); got != "Cancel" {
		t.Errorf("after Unregister: lib de cancel = %q, want Cancel", got)
	}
}

func TestCatalogSetRemoveConcurrent(t *testing.T) {
	c, err := NewCatalog(files(map[string]string{
		"en.json": `{"hello": "Hello"}`,
		"de.json": `{"hello": "Hallo 0"}`,
	}), "en")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 50 {
			_ = c.Set(files(map[string]string{"de.json": fmt.Sprintf(`{"hello": "Hallo %d"}`, i)}))
			if i%5 == 0 {
				_ = c.Remove("de")
			}
		}
	})
	for range 8 {
		wg.Go(func() {
			for range 200 {
				got := c.Format("de", "hello", nil)
				if got != "Hello" && !strings.HasPrefix(got, "Hallo ") {
					t.Errorf("unexpected Format = %q", got)
				}
			}
		})
	}
	wg.Wait()
}

func TestCatalogSay(t *testing.T) {
	c, err := NewCatalog(files(appFiles), "en")
	if err != nil {
		t.Fatal(err)
	}
	var lang atomic.Value
	lang.Store("en")
	SetLocaleFunc(func() string { return lang.Load().(string) })
	t.Cleanup(func() {
		SetLocaleFunc(nil)
		i18nlink.Said.Store(nil)
	})

	readsBefore := i18nlink.LocaleReads.Load()
	if got := c.Say("color", nil); got != "Color" {
		t.Errorf("Say(en, color) = %q, want %q", got, "Color")
	}
	if got := c.Say("hello", map[string]any{"name": "Ada"}); got != "Hello, Ada!" {
		t.Errorf("Say(en, hello) = %q, want %q", got, "Hello, Ada!")
	}
	if got := i18nlink.LocaleReads.Load(); got != readsBefore+2 {
		t.Errorf("LocaleReads advanced by %d, want 2", got-readsBefore)
	}

	lang.Store("de")
	if got := c.Say("hello", map[string]any{"name": "Ada"}); got != "Hallo, Ada!" {
		t.Errorf("Say(de, hello) = %q, want %q", got, "Hallo, Ada!")
	}

	// Without a Said hook, a kept message without arguments allocates nothing.
	if allocs := testing.AllocsPerRun(100, func() {
		if c.Say("color", nil) != "Color" {
			t.Fatal("the message changed")
		}
	}); allocs != 0 {
		t.Errorf("Say without hook allocates %v times", allocs)
	}

	var gotText string
	var gotAt uint64
	var gotResay func(string) string
	said := func(s string, at uint64, say func(string) string) {
		gotText, gotAt, gotResay = s, at, say
	}
	i18nlink.Said.Store(&said)

	lang.Store("en")
	before := i18nlink.LocaleReads.Load()
	if got := c.Say("color", nil); got != "Color" {
		t.Errorf("Say with hook (color) = %q, want %q", got, "Color")
	}
	if gotText != "Color" || gotAt != before+1 || gotResay == nil {
		t.Fatalf("hook got (%q, %d, %v), want (%q, %d, non-nil)", gotText, gotAt, gotResay != nil, "Color", before+1)
	}
	if got := gotResay("en-AU"); got != "Colour" {
		t.Errorf("resay(en-AU, color) = %q, want %q", got, "Colour")
	}
	if got := gotResay("zh-TW"); got != "顏色" {
		t.Errorf("resay(zh-TW, color) = %q, want %q", got, "顏色")
	}

	before = i18nlink.LocaleReads.Load()
	if got := c.Say("files", map[string]any{"n": 1}); got != "1 file" {
		t.Errorf("Say with hook (files) = %q, want %q", got, "1 file")
	}
	if gotText != "1 file" || gotAt != before+1 || gotResay == nil {
		t.Fatalf("hook got (%q, %d, %v), want (%q, %d, non-nil)", gotText, gotAt, gotResay != nil, "1 file", before+1)
	}
	if got := gotResay("de"); got != "1 Datei" {
		t.Errorf("resay(de, files) = %q, want %q", got, "1 Datei")
	}
}
