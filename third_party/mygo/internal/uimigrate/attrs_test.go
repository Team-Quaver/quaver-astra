package uimigrate

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/style"
)

// Every field whose reads the codemod rewrites has its method in what
// style.Resolve returns.
func TestReadableFields(t *testing.T) {
	r := reflect.TypeFor[*style.Resolved]()
	for f := range readable {
		name := f
		if n, ok := attrNames[f]; ok {
			name = n
		}
		if _, ok := r.MethodByName(name); !ok {
			t.Errorf("the field %s is read as s.Resolve(st).%s(), which style.Resolved has not", f, name)
		}
	}
}

// The examples of comments are rewritten, and those that do not parse
// stay as they are.
func TestAttrsComments(t *testing.T) {
	src := "package ui\n\n// Tooltip shows.\n//\n//\tui.Text(file.Name).Style(ui.Style{MaxLines: 1})\n//\tui.Button(title).Style(ui.Style{MaxWidth: 160, NoWrap: true})\n//\n// More.\nfunc X() {\n\t// Not Go:\n\t//\tui.Box().Style(ui.Style{Width: …})\n}\n"
	want := "package ui\n\n// Tooltip shows.\n//\n//\tui.Text(file.Name).Style(s.MaxLines(1))\n//\tui.Button(title).Style(s.MaxWidth(160), s.NoWrap(true))\n//\n// More.\nfunc X() {\n\t// Not Go:\n\t//\tui.Box().Style(ui.Style{Width: …})\n}\n"
	out, changed := AttrsComments([]byte(src))
	if !changed || string(out) != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	if again, changed := AttrsComments(out); changed || string(again) != want {
		t.Errorf("a second run changed it:\n%s", again)
	}
}
