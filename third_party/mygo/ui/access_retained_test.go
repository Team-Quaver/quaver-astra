package ui

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestSameAccessNodeFields: a node differing from another in any one
// field is not the same: a field added to AccessNode must be compared, or
// a change of only it would never reach assistive technology.
func TestSameAccessNodeFields(t *testing.T) {
	typ := reflect.TypeFor[platform.AccessNode]()
	for i := range typ.NumField() {
		f := typ.Field(i)
		var a, b platform.AccessNode
		v := reflect.ValueOf(&b).Elem().Field(i)
		switch v.Kind() {
		case reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		case reflect.Interface:
			v.Set(reflect.ValueOf(&someWebView{}))
		case reflect.Struct:
			v.Field(0).Set(reflect.ValueOf(1.0).Convert(v.Field(0).Type()))
		case reflect.String:
			v.SetString("x")
		case reflect.Float32, reflect.Float64:
			v.SetFloat(1)
		case reflect.Bool:
			v.SetBool(true)
		default:
			v.Set(reflect.ValueOf(1).Convert(v.Type()))
		}
		if sameAccessNode(&a, &b) {
			t.Errorf("nodes differing in %s are the same", f.Name)
		}
	}
}

// TestAccessTreeRetained: frames that change nothing assistive technology
// reads, as a caret blinking or typing into a field none of whose own
// nodes changed, tell the platform no tree and make none in new memory,
// and a change tells the tree with it.
func TestAccessTreeRetained(t *testing.T) {
	query := NewSignal("")
	color := NewSignal(style.RGB(0, 0, 0))
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(query).Placeholder("Search")
			Text("Hello").Style(style.TextColor(func() style.Color { return color.Get() }))
			for range 50 {
				Button("Go")
			}
		})
	}, 400, 2000)
	tt.UseScreenReader()
	tt.Frame()
	told := tt.h.access
	if told == nil || len(told.Nodes) < 50 {
		t.Fatalf("told %v", told)
	}
	// A color changing paints, and tells nothing.
	color.Set(style.RGB(255, 0, 0))
	tt.Frame()
	if tt.h.access != told {
		t.Error("a color changing told the tree")
	}
	// Typing changes the field's value: told, in the memory of a tree
	// told before the last.
	tt.Focus("Search")
	trees := map[*platform.AccessTree]bool{told: true}
	for _, want := range []string{"a", "ab", "abc"} {
		tt.Type(want[len(want)-1:])
		trees[tt.h.access] = true
		if v := field(tt.h.access, "Search"); v != want {
			t.Errorf("the field's value told is %q, want %q", v, want)
		}
	}
	if len(trees) > 2 {
		t.Errorf("trees were made in %d memories, want 2", len(trees))
	}
	allocs := testing.AllocsPerRun(20, func() {
		tt.Type("c")
		tt.Key(0, KeyBackspace)
	})
	if allocs > 60 {
		t.Errorf("typing with a screen reader allocates %v times a key pair", allocs)
	}
}

// someWebView is a web view to tell apart from none.
type someWebView struct{ platform.WebView }

func field(t *platform.AccessTree, placeholder string) string {
	for _, n := range t.Nodes {
		if n.Role == platform.RoleTextField && n.Placeholder == placeholder {
			return n.Value
		}
	}
	return "<none>"
}
