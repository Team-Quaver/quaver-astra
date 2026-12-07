package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// textinputFruits are what the search field searches.
var textinputFruits = []string{"Apple", "Apricot", "Banana", "Blueberry", "Cherry", "Grape", "Lemon", "Mango", "Orange", "Peach", "Pear", "Plum"}

// textinputCities are the autocomplete's suggestions.
var textinputCities = []string{"Amsterdam", "Berlin", "Lisbon", "London", "Madrid", "Paris", "Prague", "Rome", "Vienna"}

// textinputTags are the token field's suggestions.
var textinputTags = []string{"design", "docs", "go", "native", "performance", "release", "typescript"}

// textinputFonts are the combobox's options.
var textinputFonts = []string{"Arial", "Courier New", "Georgia", "Helvetica", "Times New Roman", "Trebuchet MS", "Verdana"}

var (
	field320   = s.Width(320)
	fruitChips = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Justify(s.Center), s.Width(320))
	notesArea  = s.Of(s.Width(320), s.MaxHeight(96))
	scrubLabel = s.Of(s.Width(16), s.TextAlign(s.Center), s.TextColor(s.Palette.TextMuted))
)

func init() {
	demo("text-input", func() {
		name, password, notes, greeted := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
		ui.TextInput(name).Placeholder("Name").OnSubmit(func() { greeted.Set(name.Peek()) }).Label("Name").Style(field320)
		ui.TextInput(password).Password(true).Placeholder("Password").Label("Password").Style(field320)
		ui.TextArea(notes).Placeholder("Notes, on as many lines as you like").Label("Notes").Style(notesArea)
		status(func() string {
			n := utf8.RuneCountInString(notes.Get())
			if g := greeted.Get(); g != "" {
				return fmt.Sprintf("Hello, %s! Notes: %d characters", g, n)
			}
			return fmt.Sprintf("Enter in the name submits it. Notes: %d characters", n)
		})
	})

	// The code editor keeps its text and gives it to the system's input
	// methods through TextInputClient.
	demo("text-input-client", func() {
		doc := ui.NewTextBuffer("func main() {\n\tfmt.Println(\"Hello, world\")\n}\n")
		ui.TextAreaBuffer(doc).Label("Document").Style(s.Font("monospace"), s.Width(400), s.Height(120))
		status(func() string {
			v := doc.Edits()
			return fmt.Sprintf("%d lines, %d characters, version %d", doc.LineCount(), doc.Len(), v)
		})
	})

	demo("number-input", func() {
		copies, opacity := ui.NewSignal(2.0), ui.NewSignal(0.5)
		ui.Form(func() {
			ui.Field("Copies", func() { ui.NumberInput(copies, 1, 99, 1).Label("Copies").Style(s.Width(140)) })
			ui.Field("Opacity", func() { ui.NumberInput(opacity, 0, 1, 0.05).Label("Opacity").Style(s.Width(140)) })
		})
		status(func() string {
			return fmt.Sprintf("%d copies at %d%% opacity", int(copies.Get()), int(math.Round(opacity.Get()*100)))
		})
	})

	// Dragging the labels across changes the numbers beside them: Shift
	// by ten steps, Alt finer.
	demo("scrub-area", func() {
		width, height, scrubbing := ui.NewSignal(320.0), ui.NewSignal(240.0), ui.NewSignal(false)
		ui.Row().Style(s.Gap(16)).Children(func() {
			for _, d := range []struct {
				label, name string
				v           *ui.Signal[float64]
			}{{"W", "Width", width}, {"H", "Height", height}} {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(d.label).Style(scrubLabel).Scrub(d.v, 0, 4000, 1, ui.ScrubOptions{Scrubbing: scrubbing})
					ui.NumberInput(d.v, 0, 4000, 1).Label(d.name).Style(s.Width(140))
				})
			}
		})
		status(func() string {
			if scrubbing.Get() {
				return fmt.Sprintf("Scrubbing: %.0f × %.0f", width.Get(), height.Get())
			}
			return fmt.Sprintf("%.0f × %.0f. Drag W or H sideways; Shift moves by ten", width.Get(), height.Get())
		})
	})

	demo("decimal-input", func() {
		price, discount := ui.NewSignal("1234.50"), ui.NewSignal("0.00")
		ui.Form(func() {
			ui.Field("Price", func() { ui.DecimalInput(price, "0", "", "0.01").Label("Price").Style(s.Width(180)) })
			ui.Field("Discount", func() { ui.DecimalInput(discount, "0", "100", "0.25").Label("Discount").Style(s.Width(180)) })
		})
		status(func() string { return "Price " + price.Get() + ", " + discount.Get() + "% off" })
	})

	demo("shortcut-recorder", func() {
		launcher := ui.NewSignal(ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeySpace})
		screenshot := ui.NewSignal(ui.KeyShortcut{})
		ui.Form(func() {
			ui.Field("Show launcher", func() { ui.ShortcutRecorder(launcher).Label("Show launcher").Style(s.Width(180)) })
			ui.Field("Screenshot", func() { ui.ShortcutRecorder(screenshot).Label("Screenshot").Style(s.Width(180)) })
		})
		status(func() string {
			if k := launcher.Get(); !k.IsZero() {
				return "Show launcher: " + k.String()
			}
			return "Click a field and press a shortcut"
		})
	})

	demo("one-time-code-input", func() {
		code := ui.NewSignal("")
		wrong := func() bool { c := code.Get(); return len(c) == 6 && c != "123456" }
		ui.OneTimeCodeInput(code).Label("Verification code").Invalid(wrong)
		status(func() string {
			switch c := code.Get(); {
			case c == "123456":
				return "Verified"
			case wrong():
				return "That code is wrong: try 123456"
			}
			return "Type or paste 123456"
		})
	})

	demo("search-field", func() {
		query := ui.NewSignal("")
		ui.SearchField(query).Label("Search fruits").Style(field320)
		found := ui.NewMemoFunc(func() []string {
			var found []string
			for _, f := range textinputFruits {
				if strings.Contains(strings.ToLower(f), strings.ToLower(query.Get())) {
					found = append(found, f)
				}
			}
			return found
		}, slices.Equal[[]string])
		ui.Show(func() bool { return len(found.Get()) > 0 }, func() {
			ui.Row().Style(fruitChips).Children(func() {
				ui.For(found, func(f string) string { return f }, func(f string) { ui.Badge(f) })
			})
		})
		status(func() string { return fmt.Sprintf("%d of %d fruits", len(found.Get()), len(textinputFruits)) })
	})

	demo("combobox", func() {
		font := ui.NewSignal("Georgia")
		ui.Combobox(font, textinputFonts).Label("Font").Style(s.Width(240))
		ui.Text("The quick brown fox").Style(s.Dynamic(func() s.Attr { return s.Of(s.Font(font.Get()), s.FontSize(20)) }))
		ui.Spacer() // room below for the options
	})

	demo("autocomplete", func() {
		city := ui.NewSignal("")
		ui.Autocomplete(city, textinputCities).Placeholder("City").Label("City").Style(s.Width(240))
		status(func() string {
			if c := strings.TrimSpace(city.Get()); c != "" {
				return "Shipping to " + c
			}
			return "Type a city, or any place"
		})
		ui.Spacer() // room below for the suggestions
	})

	demo("token-field", func() {
		tags := ui.NewSignalFunc([]string{"go", "native"}, slices.Equal[[]string])
		ui.TokenField(tags, textinputTags).Label("Tags").Style(s.Width(360))
		status(func() string {
			if t := tags.Get(); len(t) > 0 {
				return fmt.Sprintf("%d tags: %s", len(t), strings.Join(t, ", "))
			}
			return "No tags: type one and press Enter"
		})
		ui.Spacer() // room below for the suggestions
	})

	demo("editable-text", func() {
		file, renamed := ui.NewSignal("Quarterly report.pdf"), ui.NewSignal(0)
		ui.Watch(file.Get, func(_, prev string) {
			if prev != "" {
				renamed.Update(inc)
			}
		})
		ui.Row().Style(row).Children(func() {
			ui.Icon(iconFile).Style(icon16)
			ui.EditableText(file)
		})
		status(func() string {
			if n := renamed.Get(); n > 0 {
				return fmt.Sprintf("Renamed %d times", n)
			}
			return "Double-click the name to rename it"
		})
	})
	textinputFindBar()
}

const textinputText = "The quick brown fox jumps over the lazy dog. The dog sleeps in the sun; the fox runs on into the woods."

// textinputFindBar finds in a text, its matches highlighted.
func textinputFindBar() {
	demo("find-bar", func() {
		finding, query, match := ui.NewSignal(true), ui.NewSignal("fox"), ui.NewSignal(0)
		// The app finds: the matches of the query, by their byte offsets.
		matches := ui.NewMemoFunc(func() []int {
			var at []int
			if q := strings.ToLower(query.Get()); q != "" {
				lower := strings.ToLower(textinputText)
				for i := 0; ; {
					j := strings.Index(lower[i:], q)
					if j < 0 {
						break
					}
					at = append(at, i+j)
					i += j + len(q)
				}
			}
			return at
		}, nil)
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { finding.Set(true) })
		ui.Column().Style(s.Width(480), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Overflow(s.Clip)).Children(func() {
			ui.FindBar(finding, query, func() int { return len(matches.Get()) }, match)
			ui.Column().Style(s.Padding(12), s.Gap(10)).Children(func() {
				// The text, its matches highlighted, the current one in the
				// accent color.
				ui.Spans(func() []ui.Span {
					var spans []ui.Span
					at, n := 0, len(query.Get())
					for i, m := range matches.Get() {
						spans = append(spans, ui.Span{Text: textinputText[at:m]})
						sp := ui.Span{Text: textinputText[m : m+n]}
						switch {
						case finding.Get() && i == match.Get():
							sp.Style = s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
						case finding.Get():
							sp.Style = s.Background(s.Palette.Selection)
						}
						spans = append(spans, sp)
						at = m + n
					}
					return append(spans, ui.Span{Text: textinputText[at:]})
				})
				ui.Show(func() bool { return !finding.Get() }, func() {
					ui.Button("Find…").Style(s.AlignSelf(s.Start)).OnClick(func() { finding.Set(true) })
				})
			})
		})
	})
}
