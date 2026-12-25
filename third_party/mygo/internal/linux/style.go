//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"errors"
	"sync"

	"github.com/ebitengine/purego"
)

// The app's style sheet (Theme.SetGTKCSS) is a provider of its own, for
// the default display, at GTK_STYLE_PROVIDER_PRIORITY_USER: above the
// theme's and MyGo's own (styleOnce), and above the user's gtk.css, which
// has that priority too but was added first. Only apps that set a sheet
// reach SetStyleSheet: the core calls it through platform.StyleBackend.

const (
	priorityUser        = 800 // GTK_STYLE_PROVIDER_PRIORITY_USER
	priorityApplication = 600 // GTK_STYLE_PROVIDER_PRIORITY_APPLICATION
)

var (
	// styleProvider holds the sheet loaded last, 0 for none. Main thread
	// only.
	styleProvider ptr
	// cssError is the first error of the sheet being parsed, which GTK 4
	// reports through the provider's parsing-error signal alone.
	cssError     error
	cbCSSError   ptr
	cssErrorOnce sync.Once
	// styled are MyGo's own sheets, loaded once each.
	styled = map[string]bool{}
)

// styleOnce gives the display one of MyGo's own sheets, once, at the
// application's priority, under the app's (SetStyleSheet).
func styleOnce(css string) { styleOnceAt(css, priorityApplication) }

// styleOnceAt is styleOnce at another priority. At priorityUser a sheet
// beats the theme's and the user's gtk.css, which has that priority too but
// was added first, and still gives way to the app's (SetStyleSheet), which
// is added after it.
func styleOnceAt(css string, priority uint32) {
	if styled[css] {
		return
	}
	styled[css] = true
	provider := gtkCSSProviderNew()
	gtkCSSProviderLoadFromString(provider, cs(css))
	gtkStyleContextAddProviderForDisplay(gdkDisplayGetDefault(), provider, priority)
	gObjectUnref(provider)
}

// SetStyleSheet loads css into a new provider and puts it in place of the
// one before, which stays when css does not parse: GTK keeps the rules
// around an error, and tells the error only through a signal.
func (b *Backend) SetStyleSheet(css string) error {
	cssErrorOnce.Do(func() {
		// GError: domain, code, then the message.
		cbCSSError = purego.NewCallback(func(provider, section, gerr, data ptr) {
			if cssError == nil && gerr != 0 {
				cssError = errors.New(goStr(field[ptr](gerr, 8)))
			}
		})
	})
	display := gdkDisplayGetDefault()
	var provider ptr
	if css != "" {
		provider = gtkCSSProviderNew()
		connect(provider, "parsing-error", cbCSSError, 0)
		cssError = nil
		gtkCSSProviderLoadFromString(provider, cs(css))
		if err := cssError; err != nil {
			cssError = nil
			gObjectUnref(provider)
			return err
		}
		gtkStyleContextAddProviderForDisplay(display, provider, priorityUser)
	}
	if styleProvider != 0 {
		gtkStyleContextRemoveProviderForDisplay(display, styleProvider)
		gObjectUnref(styleProvider)
	}
	styleProvider = provider
	return nil
}
