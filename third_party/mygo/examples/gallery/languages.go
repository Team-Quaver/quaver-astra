package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	// MyGo's own strings in the languages of the gallery that MyGo is
	// translated to; its others show them in English.
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
)

// galleryLanguages are the languages the gallery declares, its own first:
// those MyGo's controls are translated to, and others whose formats show.
// Its own text is English in every one.
var galleryLanguages = []string{"en", "zh-Hans", "zh-Hant", "de", "fr", "ja", "ar", "he", "hi"}

// languageName names a language of the menu, "" the system's.
func languageName(tag string) string {
	switch tag {
	case "":
		return "System"
	case i18n.PseudoAccents:
		return "Pseudo accents (en-XA)"
	case i18n.PseudoBidi:
		return "Pseudo right to left (ar-XB)"
	}
	return i18n.Autonym(tag) + " (" + tag + ")"
}

var (
	langRow   = s.Of(s.Direction(s.Horizontal), s.Gap(12))
	langLabel = s.Of(s.Width(150), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
	tagLabel  = s.Of(s.Width(90), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
	number    = s.Of(s.Width(150), s.NoShrink(true))
	detail    = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
)

// languages is the Languages page: a menu of languages, as an app's
// settings would have one, and numbers and dates in the language chosen.
func (g *gallery) languages() {
	c := ui.Current()
	ui.Text("The window shows one language: MyGo's controls, its menus and the formats of numbers and dates follow it. The gallery's own text stays English.").Style(muted)
	// The language the page formats in: the one chosen, else the window's.
	locale := func() string {
		if l := g.language.Get(); l != "" {
			return l
		}
		if l := c.Locale(); l != "" {
			return l
		}
		return "en"
	}
	card("Language", func() {
		options := append([]string{""}, galleryLanguages...)
		options = append(options, i18n.PseudoAccents, i18n.PseudoBidi)
		var names []string
		tags := map[string]string{}
		for _, tag := range options {
			names = append(names, languageName(tag))
			tags[languageName(tag)] = tag
		}
		chosen := ui.NewSignal(languageName(g.language.Peek()))
		ui.Watch(chosen.Get, func(name, _ string) {
			tag := tags[name]
			g.language.Set(tag)
			if g.win != nil {
				mygo.App.SetLocale(tag)
			}
		})
		ui.Row().Style(row, s.Gap(10)).Children(func() {
			ui.Text("Language")
			ui.Select(chosen, names).Label("Language")
		})
		ui.Text(func() string {
			l := locale()
			return fmt.Sprintf("Shows %s, %s; weeks start on %s, %d hours.", l, i18n.Direction(l), i18n.FirstWeekday(l), i18n.HourCycle(l))
		}).Style(detail)
	})
	card("Numbers and dates", func() {
		for _, r := range []struct {
			label  string
			format func(l string, now time.Time) string
		}{
			{"Number", func(l string, _ time.Time) string { return i18n.FormatNumber(l, 1234567.891, i18n.NumberOptions{}) }},
			{"Percent", func(l string, _ time.Time) string {
				return i18n.FormatNumber(l, 0.256, i18n.NumberOptions{Percent: true})
			}},
			{"Negative", func(l string, _ time.Time) string {
				return i18n.FormatNumber(l, -42.5, i18n.NumberOptions{MinFractionDigits: 2})
			}},
			{"Full date", func(l string, now time.Time) string {
				return i18n.FormatDate(l, now, i18n.DateOptions{Date: i18n.FullStyle})
			}},
			{"Short date and time", func(l string, now time.Time) string {
				return i18n.FormatDate(l, now, i18n.DateOptions{Date: i18n.ShortStyle, Time: i18n.ShortStyle})
			}},
			{"Month and year", func(l string, now time.Time) string {
				return i18n.FormatDate(l, now, i18n.DateOptions{Skeleton: "yMMMM"})
			}},
			{"Time", func(l string, now time.Time) string { return i18n.FormatDate(l, now, i18n.DateOptions{Skeleton: "jm"}) }},
			{"Months", func(l string, _ time.Time) string {
				months := i18n.Months(l, i18n.Abbreviated, true)
				return strings.Join(months[:], " ")
			}},
		} {
			ui.Row().Style(langRow).Children(func() {
				ui.Text(r.label).Style(langLabel)
				ui.Text(func() string { return r.format(locale(), g.now.Get()) }).Selectable()
			})
		}
	})
	card("The same, in other locales", func() {
		for _, l := range []string{"en-US", "en-GB", "de-DE", "fr-FR", "hi-IN", "ar-EG", "fa-IR", "ja-JP", "zh-Hans-CN"} {
			ui.Row().Style(langRow).Children(func() {
				ui.Text(l).Style(tagLabel)
				ui.Text(i18n.FormatNumber(l, 1234567.891, i18n.NumberOptions{})).Style(number)
				ui.Text(func() string {
					return i18n.FormatDate(l, g.now.Get(), i18n.DateOptions{Date: i18n.MediumStyle, Time: i18n.ShortStyle})
				}).Style(grow)
			})
		}
	})
	card("Controls", func() {
		search := ui.NewSignal("")
		ui.SearchField(search).Label("Search").Style(s.Width(220))
		meeting := ui.NewSignal(time.Date(2026, 10, 15, 14, 30, 0, 0, time.Local))
		ui.Row().Style(s.Direction(s.Horizontal), s.Gap(24), s.Align(s.Start)).Children(func() {
			ui.Calendar(meeting)
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Field("Day", func() { ui.DateInput(meeting) })
				ui.Field("Time", func() { ui.TimeInput(meeting) })
			})
		})
		// The toolbar's Right to left too: the controls mirror, as in
		// Arabic or Hebrew.
		ui.Switch(g.rtl, "Lay the gallery out right to left")
	})
}
