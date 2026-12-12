package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	display   = s.Of(s.FontSize(28), s.FontWeight(s.Bold))
	decorated = s.Of(s.Italic(true), s.Underline(true), s.Strikethrough(true))
	spaced    = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.LetterSpacing(2), s.TextColor(s.Palette.TextMuted))
	// keyCap is a key in a sentence: its padded background hugs its
	// glyph.
	keyCap = s.Of(s.Font("monospace"), s.FontSize(12), s.Padding(1, 5), s.Radius(4), s.Background(s.Palette.Surface))
)

func (g *gallery) text() {
	card("Form", func() {
		name, email, bio := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
		username := ui.NewSignal("")
		news := ui.NewSignal(false)
		birthday := ui.NewSignal(time.Date(1990, 4, 12, 0, 0, 0, 0, time.Local))
		ui.Form(func() {
			ui.Field("Name", func() { ui.TextInput(name).Placeholder("Ada Lovelace") })
			ui.Field("Username", func() { ui.TextInput(username).Keyboard(ui.KeyboardASCII).Placeholder("ada") })
			ui.Field("Email", func() {
				ui.TextInput(email).Keyboard(ui.KeyboardEmail).Placeholder("ada@example.com").OnSubmit(func() { g.dialog.Set(true) })
			}).Description("Enter opens a dialog.").Error(func() string {
				if e := email.Get(); e != "" && !strings.Contains(e, "@") {
					return "Enter an email address, such as ada@example.com."
				}
				return ""
			})
			ui.Field("About you", func() {
				ui.TextArea(bio).Placeholder("Multiple lines, with undo, selection and input methods.").Style(s.Height(110))
			}).Description(func() string { return fmt.Sprintf("%d characters", utf8.RuneCountInString(bio.Get())) })
			ui.Fieldset("Optional", func() {
				ui.Field("Birthday", func() { ui.DateInput(birthday) })
				ui.Field("Updates", func() { ui.Checkbox(news, "Send me the newsletter") })
			})
		})
	})
	card("Find", func() {
		const text = "The quick brown fox jumps over the lazy dog. The dog sleeps; the fox runs on."
		finding, query, at := ui.NewSignal(false), ui.NewSignal(""), ui.NewSignal(0)
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { finding.Set(true) })
		ui.Show(func() bool { return !finding.Get() }, func() {
			ui.Button("Find…").Style(s.AlignSelf(s.Start)).OnClick(func() { finding.Set(true) })
		})
		ui.FindBar(finding, query, func() int {
			if q := query.Get(); q != "" {
				return strings.Count(strings.ToLower(text), strings.ToLower(q))
			}
			return 0
		}, at)
		ui.Text(text)
	})
	card("Typography", func() {
		ui.Text("Display 28").Style(display)
		ui.Text("Italic, underlined and struck through").Style(decorated)
		ui.RichText(func() {
			ui.Text("Rich text mixes ")
			ui.Text("bold").Style(bold)
			ui.Text(", ")
			ui.Text("colored").Style(s.TextColor(s.Palette.Accent))
			ui.Text(", ")
			ui.Text("large").Style(s.FontSize(20))
			ui.Text(" and ")
			ui.Text("underlined").Style(s.Underline(true))
			ui.Text(" runs in one paragraph.")
		})
		ui.Text("Monospace: func main() {}").Style(mono)
		ui.Text("SPACED CAPITALS").Style(spaced)
		ui.Text("Mixed scripts: English, Ελληνικά, Русский, 日本語, 한국어, العربية, עברית, हिन्दी 🎉").Selectable()
		ui.Text(strings.Repeat("Long text wraps to the width it gets. ", 6)).Style(muted)
		ui.Text(strings.Repeat("A single line that ends with an ellipsis when it does not fit. ", 4)).Style(oneLine)
	})
	card("Rich text", func() {
		saved := ui.NewSignal(0)
		// A paragraph made of the elements inside it: texts and links are
		// runs of its words, anything else a box among them.
		ui.RichText(func() {
			ui.Text("A paragraph is made of ")
			ui.Text("runs").Style(bold)
			ui.Text(" that wrap together, with ")
			ui.Link("links", "https://github.com/egoist/mygo/blob/main/docs/ui/text.md")
			ui.Text(" Tab reaches, an ")
			ui.Text("abbr.").Style(s.DottedUnderline(true)).Tooltip("An abbreviation, with a tooltip of its own")
			ui.Text(" and keys such as ")
			ui.Text("⌘").Style(keyCap)
			ui.Text(" ")
			ui.Text("F").Style(keyCap)
			ui.Text(".")
		})
		ui.RichText(func() {
			ui.Text("Superscripts rise and subscripts drop: E = mc")
			ui.Text("2").Style(s.FontSize(9), s.BaselineShift(6))
			ui.Text(", and water is H")
			ui.Text("2").Style(s.FontSize(9), s.BaselineShift(-3))
			ui.Text("O.")
		})
		ui.RichText(func() {
			ui.Text("Any other element stands among the words: press ")
			ui.Button("Save").OnClick(func() { saved.Set(saved.Peek() + 1) })
			ui.Text(" to save. ")
			ui.Text(func() string {
				switch n := saved.Get(); n {
				case 0:
					return "Not saved yet."
				case 1:
					return "Saved once."
				default:
					return fmt.Sprintf("Saved %d times.", n)
				}
			}).Style(bold)
		})
	})
	card("Text selection", func() {
		ui.Text("Drag across this paragraph, double-click a word or triple-click the paragraph, then copy it.").Selectable()
		ui.RichText(func() {
			ui.Text("Each text keeps its own selection. ")
			ui.Text("Bold runs are selected with it.").Style(bold)
		}).Selectable()
		// A selection shared by the texts of a container, from a heading
		// to the end of a list, as a web page's.
		ui.Column().Style(s.Gap(4), s.Padding(10), s.Radius(8), s.Background(s.Palette.Surface)).Selectable().Children(func() {
			ui.Text("One selection across texts").Style(s.FontWeight(s.Bold))
			ui.Text("Drag from this heading down to the last line: the texts of the box are selected as one, and copy as one.")
			ui.Text("— the last line")
		})
	})
}
