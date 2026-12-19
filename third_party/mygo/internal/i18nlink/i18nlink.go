// Package i18nlink hands MyGo's own strings (internal/l10n) what package
// i18n does not export: a library's catalog that does not link the
// formatting of the dates of messages, which i18n.NewLibraryCatalog does
// for the catalogs of libraries and apps. MyGo's own strings have no
// dates, and every app formats them, so the patterns and names of dates
// of CLDR's locales are linked only into apps that format dates.
package i18nlink

import (
	"io/fs"
	"sync/atomic"
)

// NewLibraryCatalog is i18n.NewLibraryCatalog, which returns an
// *i18n.Catalog, without linking the formatting of dates. Package i18n,
// which imports this one, sets it as it initializes.
var NewLibraryCatalog func(fsys fs.FS, source, namespace string) (any, error)

// LocaleReads counts the reads of the language the app shows
// (i18n.Locale), which the functions of catalogs make as they say their
// messages, from any goroutine: native UI follows the language through
// it, running again what read it as the language changes.
var LocaleReads atomic.Uint64

// Translated is set once the app registered a catalog, whose language may
// change: until then, nothing says messages in another.
var Translated atomic.Bool

// Said, once set, hears of each message a catalog's function said in the
// language the app shows (i18n.Say), s, with the function saying it in
// another language, after the read of the language that counted reads at
// least at: native UI shows what a view's body said this way in a
// binding, which says it again as the language changes. It is called on
// whatever goroutine said the message.
var Said atomic.Pointer[func(s string, at uint64, say func(locale string) string)]

// TesterLocale, while set, is the language a ui.Tester shows
// (Tester.SetLocale), which i18n.Locale reports over the app's, so that
// the functions of an app's catalogs say their messages in it as a
// window's do in the language the app shows.
var TesterLocale atomic.Pointer[string]

// CatalogVersion counts changes to catalogs (Register, Add, Set, Remove),
// so caches and native UI know when a catalog's languages or messages
// changed even if the resolved locale tag did not.
var CatalogVersion atomic.Uint64

// OnCatalogChanged, set by package mygo, is called when a registered or
// library catalog changes (Register, Add, Set, Remove), so the app updates
// its resolved language and refreshes windows, menus, and listeners.
var OnCatalogChanged atomic.Pointer[func()]
