package ui

import (
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/i18nlink"
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// translatedApp has the Testers of the test follow the app's language as
// an app with catalogs does, saying messages of a catalog in English and
// German. It returns the function saying a message as the functions
// `mygo generate` writes do (Catalog.Say), the one saying it as they did
// before them, reading the language and formatting (In(i18n.Locale())),
// and the one changing the app's language, which tells tt's window as an
// app does.
func translatedApp(t *testing.T) (say, sayRead func(key string, args ...any) string, setLang func(tt *Tester, tag string)) {
	t.Helper()
	cat, err := i18n.NewCatalog(fstest.MapFS{
		"en.json": {Data: []byte(`{"hello": "Hello", "items": "{n} items", "more": "More", "name": "Name", "type": "Type here", "agree": "Agree", "file": "File", "open": "Open", "count": "Count", "row": "Row {n}"}`)},
		"de.json": {Data: []byte(`{"hello": "Hallo", "items": "{n} Dinge", "more": "Mehr", "name": "Name", "type": "Hier tippen", "agree": "Zustimmen", "file": "Datei", "open": "Öffnen", "count": "Anzahl", "row": "Zeile {n}"}`)},
	}, "en")
	if err != nil {
		t.Fatal(err)
	}
	var lang atomic.Value
	lang.Store("en")
	i18n.SetLocaleFunc(func() string { return lang.Load().(string) })
	translated = func() bool { return true }
	t.Cleanup(func() {
		i18n.SetLocaleFunc(nil)
		translated = i18nlink.Translated.Load
		languageChanged, views, lastLanguage, lastCatalog = nil, nil, "", 0
		i18nlink.Said.Store(nil)
		sayAgain, said, saidNext = nil, [len(said)]saidMessage{}, 0
		reactive.Outside(nil, nil)
	})
	named := func(args []any) map[string]any {
		if len(args) == 0 {
			return nil
		}
		return map[string]any{"n": args[0]}
	}
	say = func(key string, args ...any) string { return cat.Say(key, named(args)) }
	sayRead = func(key string, args ...any) string { return cat.Format(i18n.Locale(), key, named(args)) }
	setLang = func(tt *Tester, tag string) {
		lang.Store(tag)
		tt.SetLocale(tag)
	}
	return say, sayRead, setLang
}

// As the app's language changes, a binding that says a message says it
// again in place: the view is not made anew, so what it made itself (a
// signal made in its body), the focus and an open menu stay.
func TestLanguageSaysBindingsAgainInPlace(t *testing.T) {
	say, _, setLang := translatedApp(t)
	made := 0
	var count *Signal[int]
	tt := NewTester(func() {
		made++
		count = NewSignal(0)
		text := NewSignal("")
		Column().Children(func() {
			Text(func() string { return say("hello") })
			Text(func() string { return say("items", count.Get()) })
			TextInput(text).Label("Name")
			PopoverMenuButton("File", func(m *Menu) { m.Item("Open") })
		})
	}, 300, 200)
	count.Set(4)
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Hello") || !tt.HasExactText("4 items") {
		t.Fatalf("before: %q", tt.Texts())
	}
	setLang(tt, "de")
	tt.Frame()
	if !tt.HasExactText("Hallo") || !tt.HasExactText("4 Dinge") || tt.HasExactText("Hello") {
		t.Errorf("after the language changed: %q", tt.Texts())
	}
	if !tt.Focused("Name") {
		t.Error("the focus left the field")
	}
	if err := tt.Click("File"); err != nil {
		t.Fatal(err)
	}
	setLang(tt, "en")
	tt.Frame()
	if !tt.HasExactText("Open") || !tt.HasExactText("Hello") {
		t.Errorf("the menu closed, or the text stayed: %q", tt.Texts())
	}
	if made != 1 {
		t.Errorf("the view was made %d times", made)
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("untracked reads: %v", tt.Untracked())
	}
}

// A body that says messages once and shows them as they were said, as
// views written before 1.0 do (Text(locales.Title())), shows them in the
// new language as it changes, in place: the view is not made anew, so
// nothing the user did or sees goes. A signal the body made keeps its
// value, the text typed and its selection stay, as do the focus, a list
// scrolled, a check box checked and an open menu, whose items follow too.
func TestLanguageKeepsWhatABodySaid(t *testing.T) {
	say, _, setLang := translatedApp(t)
	made := 0
	var count *Signal[int]
	var input *TextInputElement
	var list Element
	tt := NewTester(func() {
		made++
		count = NewSignal(0)
		name := NewSignal("")
		Column().Children(func() {
			Text(say("hello"))
			Text(say("count"))
			Textf("%d", count)
			Button(say("more")).OnClick(func() { count.Update(func(n int) int { return n + 1 }) })
			input = TextInput(name).Placeholder(say("type"))
			input.Label(say("name"))
			Checkbox(NewSignal(false), say("agree"))
			PopoverMenuButton(say("file"), func(m *Menu) { m.Item(say("open")) })
			list = ScrollView().Style(style.Height(60)).Children(func() {
				for i := range 20 {
					Text(say("row", i))
				}
			})
			// Bodies of their own: a row of a For, a branch of a Show.
			For([]int{100, 101}, func(n int) int { return n }, func(n int) { Text(say("items", n)) })
			Show(func() bool { return count.Get() > 0 }, func() { Text(say("items", 7)).Tooltip(say("more")) })
		})
	}, 300, 500)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Ada Lovelace")
	input.SetTextSelection(0, 3)
	if err := tt.Click("Agree"); err != nil {
		t.Fatal(err)
	}
	r, _ := tt.Find("Row 0")
	tt.Scroll(Point{r.X + 5, r.Y + 5}, 0, 50)
	tt.Frame()
	scrollY := func() float32 { _, y := tt.e.scrollOffset(tt.e.x(list.node())); return y }
	scrolled := scrollY()
	if scrolled == 0 {
		t.Fatal("the list did not scroll")
	}
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("File"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Open") || !tt.HasExactText("Count") || !tt.HasExactText("1") {
		t.Fatalf("before: %q", tt.Texts())
	}

	setLang(tt, "de")
	tt.Frame()
	for _, s := range []string{"Hallo", "Anzahl", "1", "Mehr", "Zustimmen", "Datei", "Zeile 0", "Zeile 19", "100 Dinge", "101 Dinge"} {
		if !tt.HasExactText(s) {
			t.Errorf("%q does not show: %q", s, tt.Texts())
		}
	}
	for _, s := range []string{"Hello", "More", "Agree", "File", "Row 0", "100 items"} {
		if tt.HasExactText(s) {
			t.Errorf("%q still shows", s)
		}
	}
	if made != 1 {
		t.Errorf("the view was made %d times", made)
	}
	if !tt.HasExactText("7 Dinge") {
		t.Errorf("the Show's branch, made after the view, did not follow: %q", tt.Texts())
	}
	if count.Peek() != 1 {
		t.Errorf("the body's signal is %d, want 1", count.Peek())
	}
	if !tt.HasExactText("Öffnen") {
		t.Errorf("the menu closed, or did not follow: %q", tt.Texts())
	}
	if got := scrollY(); got != scrolled {
		t.Errorf("the list scrolled to %v, was %v", got, scrolled)
	}
	if v := input.ed.value.Peek(); v != "Ada Lovelace" {
		t.Errorf("the input holds %q", v)
	}
	if a, b := input.TextSelection(); a != 0 || b != 3 {
		t.Errorf("the selection is %d–%d, want 0–3", a, b)
	}
	if a, ok := tt.AccessNamed("Zustimmen"); !ok || !a.Checked {
		t.Errorf("the check box: %+v, %v", a, ok)
	}
	if a, ok := tt.AccessNamed("Name"); !ok || a.Placeholder != "Hier tippen" {
		t.Errorf("the input: %+v, %v", a, ok)
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("untracked reads: %v", tt.Untracked())
	}
}

// A body that makes something else of a message, as joining it with
// other text, or that says one as catalogs' functions did before
// i18n.Say, reading the language and formatting, has the view made anew
// as the language changes, so that it says it in the new language; the
// focus stays where it was, what shows of the app's signals stays, an
// open dialog shows again at once, and the same language again makes
// nothing anew.
func TestLanguageRemakesWhatABodySaid(t *testing.T) {
	say, sayRead, setLang := translatedApp(t)
	made := 0
	count := NewSignal(3)
	open := NewSignal(false)
	name := NewSignal("")
	tt := NewTester(func() {
		made++
		Column().Children(func() {
			Text(sayRead("hello"))
			Text(say("more") + "!")
			Textf("%d items", count)
			TextInput(name).Label("Name")
			Dialog(open, func(Element) { Text(sayRead("more")) })
		})
	}, 300, 200)
	count.Set(4)
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	setLang(tt, "de")
	if made != 2 || !tt.HasExactText("Hallo") || tt.HasExactText("Hello") || !tt.HasExactText("Mehr!") || !tt.HasExactText("4 items") {
		t.Fatalf("after the language changed: made %d times, %q", made, tt.Texts())
	}
	if !tt.Focused("Name") {
		t.Error("the focus left the field as the view was made anew")
	}
	// A dialog's body that says a message makes the view anew too, and
	// shows again at once, with no motion.
	open.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	setLang(tt, "en")
	if made != 3 || !tt.HasExactText("More") || tt.Animating() {
		t.Errorf("with the dialog open: made %d times, animating %v, %q", made, tt.Animating(), tt.Texts())
	}
	setLang(tt, "en")
	if made != 3 {
		t.Errorf("the same language made the view %d times", made)
	}
}

// A branch of a Show made after the view, whose body reads the language
// once, has the view made anew as it changes too, as one made with the
// view does.
func TestLanguageRemakesABranchMadeLater(t *testing.T) {
	say, sayRead, setLang := translatedApp(t)
	made := 0
	on := NewSignal(false)
	tt := NewTester(func() {
		made++
		Show(on, func() {
			Text(sayRead("hello"))
			Text(say("more") + "!")
		})
	}, 300, 100)
	on.Set(true)
	tt.Frame()
	setLang(tt, "de")
	tt.Frame()
	if made != 2 || !tt.HasExactText("Hallo") || !tt.HasExactText("Mehr!") {
		t.Errorf("made %d times: %q", made, tt.Texts())
	}
}

// A body that reads the window's language once (Context.Locale) has the
// view made anew as it changes, in an app with no catalogs too.
func TestLanguageRemakesWhatABodyRead(t *testing.T) {
	made := 0
	tt := NewTester(func() {
		made++
		Text("in " + Current().Locale())
	}, 300, 100)
	defer tt.SetLocale("")
	tt.SetLocale("de")
	if made != 2 || !tt.HasExactText("in de") {
		t.Errorf("made %d times: %q", made, tt.Texts())
	}
	// One that reads it only in bindings is not made anew.
	made = 0
	tt2 := NewTester(func() {
		made++
		c := Current()
		Text(func() string { return "in " + c.Locale() })
	}, 300, 100)
	defer tt2.SetLocale("")
	tt2.SetLocale("fr")
	if made != 1 || !tt2.HasExactText("in fr") {
		t.Errorf("made %d times: %q", made, tt2.Texts())
	}
}

// Messages said on other goroutines as the view is made and the
// language changes, as a worker formats a notification, are no message
// of the view's: it shows its own in the new language.
func TestLanguageSaidOnOtherGoroutines(t *testing.T) {
	say, _, setLang := translatedApp(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 2000 {
			say("hello")
		}
	}()
	tt := NewTester(func() { Text(say("more")) }, 300, 100)
	setLang(tt, "de")
	<-done
	setLang(tt, "en")
	setLang(tt, "de")
	if !tt.HasExactText("Mehr") || tt.HasExactText("More") {
		t.Errorf("%q", tt.Texts())
	}
}

// A Tester's language is the one the app's catalogs say their messages in,
// as a window's is, without the app's changing: tests of an app with
// catalogs check its views in another language with SetLocale alone. The
// next Tester shows the app's language again.
func TestTesterLocaleSaysCatalogs(t *testing.T) {
	say, _, _ := translatedApp(t) // the app shows English
	view := func() {
		Column().Children(func() {
			Text(say("hello"))
			Text(func() string { return say("items", 3) })
		})
	}
	tt := NewTester(view, 300, 200)
	tt.SetLocale("de")
	if !tt.HasExactText("Hallo") || !tt.HasExactText("3 Dinge") {
		t.Errorf("in German: %q", tt.Texts())
	}
	if l := i18n.Locale(); l != "de" {
		t.Errorf("i18n.Locale() = %q in a Tester showing German", l)
	}
	tt.SetLocale("")
	if !tt.HasExactText("Hello") || !tt.HasExactText("3 items") {
		t.Errorf("back in the app's language: %q", tt.Texts())
	}
	tt.SetLocale("de")
	tt = NewTester(view, 300, 200)
	if !tt.HasExactText("Hello") || i18n.Locale() != "en" {
		t.Errorf("the next Tester: %q in %q", tt.Texts(), i18n.Locale())
	}
	// It shows the language the one before was left in, as it sets it (#4096).
	tt.SetLocale("de")
	if !tt.HasExactText("Hallo") || !tt.HasExactText("3 Dinge") {
		t.Errorf("the next Tester in German: %q", tt.Texts())
	}
}

// Replacing messages of the active language in a catalog refreshes both
// in-place bindings / i18n.Say texts (without remaking the view) and views
// whose body read the language directly (remaking the view), even though
// the locale tag itself did not change.
func TestCatalogUpdateRefreshesSameLanguage(t *testing.T) {
	cat, err := i18n.NewCatalog(fstest.MapFS{
		"en.json":      {Data: []byte(`{"hello": "Hello", "more": "More"}`)},
		"zh-Hans.json": {Data: []byte(`{"hello": "你好 v1", "more": "更多 v1"}`)},
	}, "en")
	if err != nil {
		t.Fatal(err)
	}
	var lang atomic.Value
	lang.Store("zh-Hans")
	i18n.SetLocaleFunc(func() string { return lang.Load().(string) })
	translated = func() bool { return true }
	t.Cleanup(func() {
		i18n.SetLocaleFunc(nil)
		translated = i18nlink.Translated.Load
		languageChanged, views, lastLanguage, lastCatalog = nil, nil, "", 0
		i18nlink.Said.Store(nil)
		sayAgain, said, saidNext = nil, [len(said)]saidMessage{}, 0
		reactive.Outside(nil, nil)
	})

	// 1. In-place bindings and i18n.Say update without remaking the view.
	made := 0
	var count *Signal[int]
	tt := NewTester(func() {
		made++
		count = NewSignal(0)
		Column().Children(func() {
			Text(cat.Say("hello", nil))
			Text(func() string { return cat.Say("more", nil) })
		})
	}, 300, 200)
	count.Set(7)
	tt.SetLocale("zh-Hans")
	if !tt.HasExactText("你好 v1") || !tt.HasExactText("更多 v1") {
		t.Fatalf("before update: %q", tt.Texts())
	}
	if err := cat.Set(fstest.MapFS{
		"zh-Hans.json": {Data: []byte(`{"hello": "你好 v2", "more": "更多 v2"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	tt.SetLocale("zh-Hans")
	if !tt.HasExactText("你好 v2") || !tt.HasExactText("更多 v2") || tt.HasExactText("你好 v1") {
		t.Errorf("after in-place update: %q", tt.Texts())
	}
	if made != 1 || count.Peek() != 7 {
		t.Errorf("view remade %d times (count=%d), want 1 (count=7)", made, count.Peek())
	}

	// 2. A view whose body formatted the message directly remakes when the catalog changes,
	// and does not remake again when SetLocale is called with the same language and no change.
	remade := 0
	tt2 := NewTester(func() {
		remade++
		Text(cat.Format(i18n.Locale(), "hello", nil) + "!")
	}, 300, 100)
	tt2.SetLocale("zh-Hans")
	if !tt2.HasExactText("你好 v2!") {
		t.Fatalf("before remake: %q", tt2.Texts())
	}
	before := remade
	if err := cat.Set(fstest.MapFS{
		"zh-Hans.json": {Data: []byte(`{"hello": "你好 v3", "more": "更多 v3"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	tt2.SetLocale("zh-Hans")
	if remade != before+1 || !tt2.HasExactText("你好 v3!") {
		t.Errorf("after catalog update: remade=%d (was %d), texts=%q", remade, before, tt2.Texts())
	}
	tt2.SetLocale("zh-Hans")
	if remade != before+1 {
		t.Errorf("same language without catalog change remade view: %d -> %d", before+1, remade)
	}
}

// A field's last Placeholder call says what it shows, in every language:
// an earlier one's binding, as a search field's own Search, writes
// nothing as the language changes (#4146).
func TestLanguageKeepsALaterPlaceholder(t *testing.T) {
	say, _, setLang := translatedApp(t)
	labels := strings_(nil)
	tt := NewTester(func() {
		Column().Children(func() {
			SearchField(NewSignal("")).Label("Settings").Placeholder("Find a setting")
			SearchField(NewSignal("")).Label("Mail").Placeholder(say("type"))
			TextInput(NewSignal("")).Label("Name").
				Placeholder(func() string { return say("more") }).
				Placeholder(func() string { return "Your name" })
			TextArea(NewSignal("")).Label("Notes").Placeholder(l10n.Search).Placeholder("Your notes")
			TokenField(labels, []string(nil)).Label("Labels").Placeholder(l10n.Search).Placeholder("Add a label")
			city := TextInput(NewSignal("")).Placeholder(l10n.Search)
			city.Label("City").Placeholder("Your city")
			code := OneTimeCodeInput(NewSignal(""))
			code.Label("Code").Placeholder("Your code")
			code.Length(4)
		})
	}, 600, 400)
	check := func(lang, typeHere string) {
		t.Helper()
		tree := accessOn(tt)
		want := map[string]string{"Settings": "Find a setting", "Mail": typeHere, "Name": "Your name", "Notes": "Your notes", "Labels": "Add a label", "City": "Your city", "Code": "Your code"}
		for name, want := range want {
			if n := accessNode(t, tree, RoleTextField, name); n.Placeholder != want {
				t.Errorf("in %s, %s shows %q, want %q", lang, name, n.Placeholder, want)
			}
		}
	}
	check("en", "Type here")
	setLang(tt, "zh-Hans")
	tt.Frame()
	check("zh-Hans", "Type here")
	setLang(tt, "de")
	tt.Frame()
	check("de", "Hier tippen")
	setLang(tt, "en")
	tt.Frame()
	check("en again", "Type here")
}
