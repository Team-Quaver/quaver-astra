package markdown

import (
	"html"
	"slices"
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// sharing are the views with Options.ShareSelection made outside any
// other view, whose text the selection of a Selectable container around
// them holds: CopyData finds the view of a selected part among them (or
// among the views within them). Elements are made on the main thread
// alone, as ui's contexts are.
var sharing []*viewState

// shareSelection notes st, a view sharing the selection of a container
// that is no view, until it goes.
func shareSelection(st *viewState) {
	sharing = append(sharing, st)
	ui.OnCleanup(func() {
		if i := slices.Index(sharing, st); i >= 0 {
			sharing = slices.Delete(sharing, i, i+1)
		}
	})
}

// holds reports whether the view, or a view sharing its selection within
// it, built el: the element itself, as views of other windows have
// elements of the same IDs.
func (st *viewState) holds(el ui.Element) bool {
	if n, ok := st.elems[el.ID()]; ok && n.el == el {
		_, ok := st.elem(el.ID())
		return ok
	}
	for _, n := range st.nested {
		if n.st.holds(el) {
			return true
		}
	}
	return false
}

// shareRun is a run of selected parts that one view copies, or, with st
// nil, parts of no view, copied as their text.
type shareRun struct {
	st    *viewState
	parts []ui.SelectedText
}

// shareRuns splits parts into runs of the views sharing the selection
// that know them, and of the parts no view knows.
func shareRuns(parts []ui.SelectedText) []shareRun {
	var runs []shareRun
	for _, p := range parts {
		var owner *viewState
		for _, st := range sharing {
			if st.holds(p.Element) {
				owner = st
				break
			}
		}
		if n := len(runs); n > 0 && runs[n-1].st == owner {
			runs[n-1].parts = append(runs[n-1].parts, p)
			continue
		}
		runs = append(runs, shareRun{st: owner, parts: []ui.SelectedText{p}})
	}
	return runs
}

// plainText returns the text of parts no view knows, a line each, as a
// Selectable container copies them.
func plainText(parts []ui.SelectedText) string {
	lines := make([]string, len(parts))
	for k, p := range parts {
		lines[k] = runeSlice(p.Text, p.Start, p.End)
	}
	return strings.Join(lines, "\n")
}

// CopyData returns the selection of a Selectable container around views
// with Options.ShareSelection as Copy puts a view's own on the clipboard:
// as text, HTML and Markdown. The parts of each view copy as that view
// copies them, with its blocks apart and its math as its source, and the
// parts of other elements between them as their text, a block of its
// own. It is for the container's CopyData, as a chat's message that
// holds a reply's view and the app's own rows:
//
//	ui.Column().Selectable().CopyData(markdown.CopyData).Children(func() {
//		markdown.View(reply, &markdown.Options{ShareSelection: true})
//	})
func CopyData(parts []ui.SelectedText) transfer.Data {
	runs := shareRuns(parts)
	if len(runs) == 1 && runs[0].st != nil {
		return runs[0].st.copyData(parts)
	}
	var text, body, md []string
	for _, r := range runs {
		if r.st == nil {
			t := plainText(r.parts)
			text, md = append(text, t), append(md, t)
			body = append(body, "<p>"+strings.ReplaceAll(html.EscapeString(t), "\n", "<br>")+"</p>\n")
			continue
		}
		m, t := r.st.copyMarkdown(r.parts), r.st.copyText(r.parts)
		text, md = append(text, t), append(md, m)
		body = append(body, r.st.copyHTML(r.parts, m, t))
	}
	return clipboardData(strings.Join(text, "\n\n"), strings.Join(body, ""), strings.Join(md, "\n\n"))
}

// CopyMarkdown returns the Markdown of the selection of a Selectable
// container around views with Options.ShareSelection, as a view's Copy
// as Markdown copies its own: the parts of each view as the Markdown of
// its source, and those of other elements as their text. It is for the
// container's own Copy as Markdown, as in its ContextMenu.
func CopyMarkdown(parts []ui.SelectedText) string {
	var md []string
	for _, r := range shareRuns(parts) {
		if r.st == nil {
			md = append(md, plainText(r.parts))
		} else {
			md = append(md, r.st.copyMarkdown(r.parts))
		}
	}
	return strings.Join(md, "\n\n")
}
