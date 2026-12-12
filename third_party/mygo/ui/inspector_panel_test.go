//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// The Properties say whether assistive technology reads the element: not
// inside an element hidden from it.
func TestInspectorAccessHidden(t *testing.T) {
	hide := NewSignal(false)
	var inner Element
	tt, in := inspected(func() {
		Column().AccessHidden(hide).Children(func() {
			Box().Children(func() { inner = Button("Open") })
		})
	})
	openInspector(tt, in)
	handle(func() { in.choose(inner.id) })
	tt.Frame()
	const ignored = "hidden from assistive technology"
	if slices.Contains(in.details.props, ignored) {
		t.Errorf("the button shown to assistive technology is hidden: %q", in.details.props)
	}
	handle(func() { hide.Set(true) })
	tt.Frame()
	handle(func() { in.choose(tt.e.root); in.choose(inner.id) })
	tt.Frame()
	if !slices.Contains(in.details.props, ignored) || !tt.HasText(ignored) {
		t.Errorf("the button inside one hidden from assistive technology is not: %q", in.details.props)
	}
}

// Colors are written as Go makes them: hex, or s.Oklch for one outside the
// sRGB gamut, whose hex would be its nearest sRGB color and not the wide
// color a window drawing a wide gamut shows.
func TestInspectorColorText(t *testing.T) {
	for _, tc := range []struct {
		c    style.Color
		want string
	}{
		{style.RGB(0xfa, 0xfa, 0xfa), `s.Hex("#fafafa")`},
		{style.RGBA(0x11, 0x22, 0x33, 0.5), `s.Hex("#11223380")`},
		{style.Oklch(0.985, 0, 0), `s.Hex("#fafafa")`},
		{style.Oklch(0.7, 0.25, 145), "s.Oklch(0.7, 0.25, 145)"},
		{style.Oklch(0.623, 0.214, 259.815), "s.Oklch(0.623, 0.214, 259.8)"},
		{style.Oklch(0.7, 0.25, 145).Alpha(0.5), "s.Oklch(0.7, 0.25, 145).Alpha(0.5)"},
	} {
		got := fmtColor(tc.c)
		if got != tc.want {
			t.Errorf("fmtColor(%+v) = %q, want %q", tc.c, got, tc.want)
		}
		// It reads back as the same.
		i := fieldIndex("Background")
		s, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: got}})
		if back, _ := styleFields[i].get(&s); bad[0] || back != got {
			t.Errorf("%s reads back as %s", got, back)
		}
	}
}

// The panel follows the window's dark appearance.
func TestInspectorDarkPalette(t *testing.T) {
	tt, in := inspected(func() { Text("Hi") })
	tt.SetDark(true)
	openInspector(tt, in)
	if p := tt.Image().RGBAAt(990, 300); p.R > 60 || p.G > 60 || p.B > 60 {
		t.Errorf("the panel is %v in the dark", p)
	}
}

// A shadow, outer or inset, shows as its Go literal.
func TestInspectorInsetShadow(t *testing.T) {
	s := style.Shadow(style.BoxShadow{Y: 2, Blur: 4, Color: style.RGB(0, 0, 0)}, style.BoxShadow{Blur: 1, Color: style.RGB(255, 255, 255), Inset: true})
	var got []string
	for _, d := range declarations(ptr(resolved(s))) {
		got = append(got, d.name+": "+d.value)
	}
	want := []string{`Shadow: s.BoxShadow{Y: 2, Blur: 4, Color: s.Hex("#000000")}`,
		`Shadows: s.BoxShadow{Blur: 1, Color: s.Hex("#ffffff"), Inset: true}`}
	if !slices.Equal(got, want) {
		t.Errorf("the shadows show as %q", got)
	}
	// An inset shadow, typed as it shows, reads back.
	i := fieldIndex("Shadow")
	inset := `s.BoxShadow{Blur: 1, Color: s.Hex("#ffffff"), Inset: true}`
	s2, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: inset}})
	if v, _ := styleFields[i].get(&s2); bad[0] || v != inset || !s2.Shadow.Inset {
		t.Errorf("%s reads back as %s (%v)", inset, v, bad[0])
	}
}

// Opening the inspector, choosing, switching tabs, hovering the tree and
// picking each settle: no frame asks for another.
func TestInspectorSettles(t *testing.T) {
	tt, in := inspected(func() {
		Column().Style(style.Padding(20), style.Gap(8)).Children(func() {
			Text("Title").Style(style.FontWeight(style.Bold))
			for i := range 3 {
				Row().Key(i).Style(Animate(&Transition{})).Children(func() { Button(fmt.Sprint("Item ", i)) })
			}
		})
	})
	openInspector(tt, in)
	check := func(what string) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		if tt.FrameRequested() {
			t.Errorf("%s: frames keep coming", what)
		}
	}
	check("open")
	tt.Click("<Text>Title</Text>")
	check("chosen")
	for _, tab := range []string{"Performance", "Issues", "Elements"} {
		tt.Click(tab)
		check(tab)
	}
	r, _ := tt.Find("<Text>Title</Text>")
	tt.MoveTo(Point{r.X + 5, r.Y + 5})
	check("hovering the tree")
	tt.Click(pickLabel)
	tt.MoveTo(Point{100, 30})
	check("picking")
}

// The tree shows both elements given one key.
func TestInspectorShowsADuplicateKey(t *testing.T) {
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	tt, in := inspected(func() {
		Row().Key("twice")
		Row().Key("twice")
	})
	openInspector(tt, in)
	n := 0
	for _, s := range tt.Texts() {
		if s == `<Row key="twice" />` {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("the tree shows the key of %d rows, not 2: %q", n, tt.Texts())
	}
}

// The toolbar counts the issues, whose tab lists them; dragging the
// panel's edge resizes it.
func TestInspectorTabs(t *testing.T) {
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	tt, in := inspected(func() {
		Row().Key("twice")
		Row().Key("twice")
	})
	openInspector(tt, in)
	if !tt.HasText("1 ⚠") {
		t.Fatalf("the toolbar does not count the issue: %q", tt.Texts())
	}
	if err := tt.Click("Issues"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("the key twice") {
		t.Errorf("the Issues tab does not list the issue: %q", tt.Texts())
	}
	if err := tt.Click("Performance"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Bindings run") {
		t.Errorf("the Performance tab: %q", tt.Texts())
	}
	// Dragging the panel's edge resizes it.
	x := float32(1000 - inspectorWidth + 2)
	tt.Drag(Point{x, 300}, Point{x - 100, 300})
	tt.Frame()
	if w := contentWidth(tt); w != 1000-inspectorWidth-100 {
		t.Errorf("after dragging the edge, the content is %v wide", w)
	}
}

// The toolbar's buttons show their tooltips.
func TestInspectorTooltipShows(t *testing.T) {
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() { Text("Hello") })
	})
	openInspector(tt, in)
	r, ok := tt.Find("RTL")
	if !ok {
		t.Fatal("inspector RTL button not found")
	}
	tt.MoveTo(r.Center())
	tt.Advance(time.Second)
	if !tt.HasText("Lay the window out right to left") {
		t.Fatalf("inspector tooltip did not show; texts %q", tt.Texts())
	}
}

// A Transition shows what of the element animates.
func TestInspectorTransition(t *testing.T) {
	for _, tc := range []struct {
		tr   *Transition
		want string
	}{
		{&Transition{}, "&ui.Transition{}"},
		{&Transition{Size: true}, "&ui.Transition{Size: true}"},
		{&Transition{Width: true, Height: true}, "&ui.Transition{Width: true, Height: true}"},
		{&Transition{Position: true, Height: true}, "&ui.Transition{Position: true, Height: true}"},
		{&Transition{Width: true, Colors: true}, "&ui.Transition{Colors: true, Width: true}"},
	} {
		s := Animate(tc.tr)
		var got string
		for _, d := range declarations(ptr(resolved(s))) {
			if d.name == "Transition" {
				got = d.value
			}
		}
		if got != tc.want {
			t.Errorf("%+v: Transition %q, want %q", *tc.tr, got, tc.want)
		}
	}
}

// The tree's chosen row shows in the accent while the tree has the focus,
// and in gray once the find bar takes it.
func TestInspectorTreeChosenRow(t *testing.T) {
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() { Text("Inside") })
	})
	openInspector(tt, in)
	if err := tt.Click("<Column>Inside</Column>"); err != nil {
		t.Fatal(err)
	}
	row := slices.IndexFunc(in.rows.Peek(), func(r inspRow) bool { return r.key == in.sel.Peek() })
	if row < 0 {
		t.Fatal("no row chosen")
	}
	tt.MoveTo(Point{5, 5}) // off the tree, whose hover would show over the row
	if !sbAccent(tt, in.tree, row) {
		t.Errorf("the tree with the focus: its chosen row %v", tt.e.style(nodeOfRow(in.tree, row)).Background)
	}
	tt.Key(Cmd, KeyF)
	tt.Frame()
	if !sbGray(tt, in.tree, row) {
		t.Errorf("the tree without the focus: its chosen row %v", tt.e.style(nodeOfRow(in.tree, row)).Background)
	}
}

// Every role has a name in the tree and the Properties, landmarks and
// the roles of deleted and inserted content included.
func TestInspectorRoleNames(t *testing.T) {
	for r := platform.RoleText; r <= platform.RoleForm; r++ {
		if roleName(r) == "" {
			t.Errorf("role %d has no name", r)
		}
	}
	names := map[string]AccessRole{}
	for r := platform.RoleText; r <= platform.RoleForm; r++ {
		if o, ok := names[roleName(r)]; ok {
			t.Errorf("roles %d and %d are both %s", o, r, roleName(r))
		}
		names[roleName(r)] = r
	}
	tt, in := inspected(func() {
		Column().Role(RoleMain).Children(func() { Text("Body") })
	})
	openInspector(tt, in)
	if !tt.HasText("<Main>Body</Main>") || !strings.Contains(in.elementText(tt.e.n(tt.e.root).first), "Main") {
		t.Errorf("the landmark shows as %q", tt.Texts())
	}
}
