package ui

import (
	"slices"
	"sync"
	"unsafe"
	"weak"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/i18nlink"
	"github.com/egoist/mygo/internal/reactive"
)

// The language the app shows, as its catalogs' messages and MyGo's own
// strings say themselves in it (i18n.Locale): what reads it in a binding,
// a memo or an effect runs again as it changes, in place, keeping the
// state of the view and the focus. A message a view's body says once
// (i18n.Say) and shows as it was said, as Text(locales.Title()), is shown
// in a binding saying it again (bindString), in place too. A body that
// reads the language otherwise, as Context.Locale, or makes something
// else of a message, has its window make the view anew as it changes
// (mount). Apps that registered no catalog show one language, and follow
// none.

// languageChanged tells what read the app's language that it changed,
// once a window of an app with catalogs mounted; lastLanguage and
// lastCatalog are the language and catalog version it last told of.
var (
	languageChanged func()
	lastLanguage    string
	lastCatalog     uint64
	// views are the windows following the language. They hold them
	// weakly: a Tester, which no one closes, goes once unreachable
	// (#2979).
	views []weak.Pointer[engine]
	// translated reports whether the app registered catalogs, whose
	// language may change.
	translated = i18nlink.Translated.Load
)

// followLanguage has e's view follow the app's language, where the app
// registered catalogs.
func followLanguage(e *engine) {
	if languageChanged == nil {
		if !translated() {
			return
		}
		languageChanged = reactive.Outside(&i18nlink.LocaleReads, bodyReadLanguage)
		said := func(s string, at uint64, say func(string) string) { remember(s, at, say) }
		i18nlink.Said.Store(&said)
		sayAgain = again
		lastCatalog = i18nlink.CatalogVersion.Load()
	}
	views = append(slices.DeleteFunc(views, viewGone), weak.Make(e))
}

// viewGone reports whether the window v pointed to was collected.
func viewGone(v weak.Pointer[engine]) bool { return v.Value() == nil }

// saidMessage is a message said in the language the app shows (i18n.Say):
// the string, by where its bytes are, and the function saying it again,
// after the read of the language that counted reads at least at. bound
// says a body bound that read (reactive.BindOutside).
type saidMessage struct {
	p     *byte
	n     int
	at    uint64
	say   func(string) string
	bound bool
}

// The messages said last, newest at saidNext-1, which a body showing one
// as it was said shows in a binding saying it again: a body shows what it
// says soon after, and one that keeps more before showing them is made
// anew as the language changes. Messages are said on any goroutine.
var (
	saidMu   sync.Mutex
	said     [64]saidMessage
	saidNext int
)

// sayAgain, set once the app's language may change, returns a function
// saying s again in the app's language, where s is a message said there
// (i18n.Say), as it was said: what shows s shows it in a binding of that
// function. nil where s is none.
var sayAgain func(s string) func() string

// remember keeps s, a message said by say, for again.
func remember(s string, at uint64, say func(string) string) {
	if s == "" {
		return
	}
	saidMu.Lock()
	said[saidNext%len(said)] = saidMessage{p: unsafe.StringData(s), n: len(s), at: at, say: say}
	saidNext++
	saidMu.Unlock()
}

// again returns the function saying s again, where s is a message said
// in the app's language as it was said, not a copy or a part of one: the
// same bytes. In a body, the read of the language that said it is bound,
// and is no reason to make the body anew (reactive.BindOutside).
func again(s string) func() string {
	if s == "" {
		return nil
	}
	p := unsafe.StringData(s)
	saidMu.Lock()
	var m *saidMessage
	for i := 1; i <= len(said) && i <= saidNext; i++ {
		if x := &said[(saidNext-i)%len(said)]; x.p == p && x.n == len(s) {
			m = x
			break
		}
	}
	if m == nil {
		saidMu.Unlock()
		return nil
	}
	if !m.bound {
		m.bound = reactive.BindOutside(m.at)
	}
	say := m.say
	saidMu.Unlock()
	return func() string { return say(i18n.Locale()) }
}

// bodyReadLanguage marks the window whose view ran body o, which read the
// app's language: it makes the view anew as the language changes. What a
// layer opened from a handler made, as a menu's items, says the language
// it opens in.
func bodyReadLanguage(o *reactive.Owner) {
	top := o.Root()
	for _, v := range views {
		if e := v.Value(); e != nil && e.owner == top {
			e.langInBody = true
		}
	}
}

// tellLanguage tells what read the app's language that it changed, as a
// window hears its language is tag: the app's, which every window hears
// of in turn.
func (e *engine) tellLanguage(tag string) {
	ver := i18nlink.CatalogVersion.Load()
	if languageChanged != nil && (tag != lastLanguage || ver != lastCatalog) {
		lastLanguage, lastCatalog = tag, ver
		e.handle(languageChanged)
	}
}

// stopLanguage stops e's view following the language, as it closes.
//
//go:noinline
func (e *engine) stopLanguage() {
	views = slices.DeleteFunc(views, func(v weak.Pointer[engine]) bool {
		w := v.Value()
		return w == nil || w == e
	})
}

// focusPath is where an element is in a window's tree: the layer it is
// in (-1 for the view's root) and its index among its parent's children
// at each level from there, to find the element in the same place of a
// view made anew.
type focusPath struct {
	layer int
	steps []int
}

// pathOf returns where id is in the tree, false where it is in none.
func (e *engine) pathOf(id nodeID) (focusPath, bool) {
	var steps []int
	k := id
	for p := e.n(k).parent; p != 0; k, p = p, e.n(p).parent {
		i := 0
		for s := e.n(p).first; s != k && s != 0; s = e.n(s).next {
			if e.n(s).flags&(flagRemoved|flagExiting) == 0 {
				i++
			}
		}
		steps = append(steps, i)
	}
	layer := -1
	if k != e.root {
		layer = -2
		for i, l := range e.layers {
			if l.root == k {
				layer = i
			}
		}
		if layer == -2 {
			return focusPath{}, false
		}
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}
	return focusPath{layer, steps}, true
}

// at returns the element at path, 0 where there is none.
func (e *engine) at(path focusPath) nodeID {
	k := e.root
	if path.layer >= 0 {
		if path.layer >= len(e.layers) {
			return 0
		}
		k = e.layers[path.layer].root
	}
	for _, i := range path.steps {
		s := e.n(k).first
		for ; s != 0; s = e.n(s).next {
			if e.n(s).flags&(flagRemoved|flagExiting) != 0 {
				continue
			}
			if i == 0 {
				break
			}
			i--
		}
		if s == 0 {
			return 0
		}
		k = s
	}
	return k
}
