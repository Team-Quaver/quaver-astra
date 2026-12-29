package updater

import (
	"bytes"
	"image"
	"image/png"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater/internal/frontend"
	"github.com/egoist/mygo/plugins/updater/internal/markdown"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fakeSession is a frontend.Session that records what the window does.
type fakeSession struct {
	texts frontend.Texts
	icon  []byte

	mu        sync.Mutex
	view      frontend.View
	changed   chan struct{}
	responses []fakeResponse
	automatic []bool
	fits      chan [2]int
	// onSet tells the window of a view set.
	onSet func(frontend.View)
}

type fakeResponse struct {
	prompt    int
	action    frontend.Action
	automatic bool
}

func newFakeSession(v frontend.View) *fakeSession {
	return &fakeSession{
		texts: frontend.Texts{
			Title: "Software Update", ReleaseNotes: "Release Notes:",
			AutomaticDownloads: "Automatically download and install updates in the future", Lang: "en",
		},
		view: v, changed: make(chan struct{}), fits: make(chan [2]int, 100),
	}
}

func (s *fakeSession) NewWindow(mygo.Content) *mygo.Window { panic("no windows in tests") }
func (s *fakeSession) Done() <-chan struct{}               { return nil }
func (s *fakeSession) Texts() frontend.Texts               { return s.texts }
func (s *fakeSession) Icon() []byte                        { return s.icon }
func (s *fakeSession) ImageBase() string                   { return "" }
func (s *fakeSession) User() bool                          { return true }
func (s *fakeSession) Fit(width, height int)               { s.fits <- [2]int{width, height} }

func (s *fakeSession) Current() (frontend.View, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.view, s.changed
}

func (s *fakeSession) set(v frontend.View) {
	s.mu.Lock()
	s.view = v
	close(s.changed)
	s.changed = make(chan struct{})
	s.mu.Unlock()
	if s.onSet != nil {
		s.onSet(v)
	}
}

func (s *fakeSession) Respond(prompt int, a frontend.Action, automatic bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses = append(s.responses, fakeResponse{prompt, a, automatic})
}

func (s *fakeSession) SetAutomaticDownloads(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.automatic = append(s.automatic, on)
}

func (s *fakeSession) automaticChanges() []bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.automatic)
}

func (s *fakeSession) answers() []fakeResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.responses)
}

// fit returns the last size the window asked for.
func (s *fakeSession) fit(t *testing.T) [2]int {
	t.Helper()
	var size [2]int
	asked := false
	for {
		select {
		case size = <-s.fits:
			asked = true
		default:
			if !asked {
				t.Fatal("the window did not ask for a size")
			}
			return size
		}
	}
}

// show makes the window of s in a Tester of width×height, which tells the
// window of the views that s.set sets, and asks for sizes at once.
func show(s *fakeSession, width, height float32) (*window, *ui.Tester) {
	w := newWindow(s)
	w.fitter = s.Fit
	s.onSet = w.set
	tt := ui.NewTester(w.view, width, height)
	tt.Frame()
	return w, tt
}

func available(prompt int, notes string) frontend.View {
	return frontend.View{
		Prompt:   prompt,
		Release:  true,
		Title:    "A new version of App is available!",
		Message:  "App 2.0 is now available—you have 1.0. Would you like to install it now?",
		Notes:    markdown.Parse(notes),
		Checkbox: true,
		Buttons: []frontend.Button{
			{Action: frontend.Skip, Label: "Skip This Version", Aside: true},
			{Action: frontend.Later, Label: "Remind Me Later", Cancel: true},
			{Action: frontend.Install, Label: "Install Update", Default: true},
		},
	}
}

func status(prompt int, title, message string) frontend.View {
	return frontend.View{Prompt: prompt, Title: title, Message: message, Buttons: []frontend.Button{
		{Action: frontend.OK, Label: "OK", Default: true, Cancel: true},
	}}
}

// GitHub uploads images in release notes as raw HTML <img> tags. The
// notes parser turns those into Image inlines, but the netimage element
// had no size of its own inside the 220-DIP box, so its placeholder and
// picture were never drawn and the area stayed blank. The picture box
// must paint over the background.
func TestRawHTMLImageNotes(t *testing.T) {
	blocks := markdown.Parse(`<img width="3840" height="2160" alt="shot" src="http://127.0.0.1:1/a.png" />`)
	const bg = "#ff00ff"
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Background(style.Hex(bg)), style.Width(400), style.Height(300)).Children(func() {
			notes(ui.Current(), blocks, "")
		})
	}, 400, 300)
	tt.Frame()
	p := tt.Image().RGBAAt(200, 110)
	if p.R == 0xff && p.G == 0x00 && p.B == 0xff {
		t.Errorf("the raw HTML image box is blank: pixel %v is still the background", p)
	}
}

func TestAvailable(t *testing.T) {
	s := newFakeSession(available(1, "### Fixed\n\n- [The editor](https://example.com/editor) lost a **bug**\n  - nested\n\n```\ncode\n```"))
	_, tt := show(s, frontend.ReleaseWidth, frontend.ReleaseHeight)
	for _, want := range []string{"A new version of App is available!", "Release Notes:", "Fixed", "The editor lost a bug", "nested", "code", "•", "◦", s.texts.AutomaticDownloads} {
		if !tt.HasText(want) {
			t.Errorf("the window lacks %q: %q", want, tt.Texts())
		}
	}
	// The link of the notes opens in the browser.
	r, _ := tt.Find("The editor lost a bug")
	tt.ClickAt(ui.Point{X: r.X + 10, Y: r.Y + r.H/2})
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{"https://example.com/editor"}) {
		t.Errorf("opened %v", got)
	}
	// Enter with a button focused presses it, not the default one.
	if err := tt.Focus("Skip This Version"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if got := s.answers(); !slices.Equal(got, []fakeResponse{{1, frontend.Skip, false}}) {
		t.Fatalf("Enter on Skip answered %v", got)
	}
	s.set(available(4, "Notes"))
	tt.Frame()
	s.responses = nil

	if err := tt.Click(s.texts.AutomaticDownloads); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Install Update"); err != nil {
		t.Fatal(err)
	}
	// The answer disables the buttons until the next prompt.
	tt.Click("Remind Me Later")
	tt.Key(0, ui.KeyEscape)
	if got := s.answers(); !slices.Equal(got, []fakeResponse{{4, frontend.Install, true}}) {
		t.Fatalf("responses %v", got)
	}

	// A new prompt resets the checkbox, and takes an answer again.
	s.set(available(2, "Notes"))
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if got := s.answers(); !slices.Equal(got[1:], []fakeResponse{{2, frontend.Later, false}}) {
		t.Fatalf("responses %v", got)
	}
	if got := s.automaticChanges(); !slices.Equal(got, []bool{true}) {
		t.Fatalf("automatic changes %v, want [true]", got)
	}
}

func TestCheckboxSavesOnToggle(t *testing.T) {
	s := newFakeSession(available(1, "Notes"))
	_, tt := show(s, frontend.ReleaseWidth, frontend.ReleaseHeight)
	if err := tt.Click(s.texts.AutomaticDownloads); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(s.texts.AutomaticDownloads); err != nil {
		t.Fatal(err)
	}
	if got := s.automaticChanges(); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("automatic changes %v, want [true false]", got)
	}
	// Programmatic view changes reset the checkbox without calling SetAutomaticDownloads.
	v := available(2, "Notes")
	v.Checked = true
	s.set(v)
	tt.Frame()
	if got := s.automaticChanges(); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("programmatic update called SetAutomaticDownloads: %v", got)
	}
	// After answering a prompt, clicking the checkbox does not save again.
	if err := tt.Click("Remind Me Later"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(s.texts.AutomaticDownloads); err != nil {
		t.Fatal(err)
	}
	if got := s.automaticChanges(); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("toggle after answer called SetAutomaticDownloads: %v", got)
	}
}

func TestKeys(t *testing.T) {
	s := newFakeSession(available(1, ""))
	_, tt := show(s, frontend.StatusWidth, 200)
	tt.Key(0, ui.KeyEnter)
	if got := s.answers(); !slices.Equal(got, []fakeResponse{{1, frontend.Install, false}}) {
		t.Fatalf("Enter answered %v", got)
	}
	s.set(available(2, ""))
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if got := s.answers()[1:]; !slices.Equal(got, []fakeResponse{{2, frontend.Later, false}}) {
		t.Fatalf("Escape answered %v", got)
	}
	// Disabled buttons do not answer.
	v := status(3, "Installing update…", "")
	v.Buttons = []frontend.Button{{Action: frontend.Cancel, Label: "Cancel", Cancel: true, Disabled: true}}
	s.set(v)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Click("Cancel")
	if got := s.answers(); len(got) != 2 {
		t.Fatalf("a disabled button answered %v", got[2:])
	}
}

func TestProgress(t *testing.T) {
	s := newFakeSession(frontend.View{
		Prompt: 1, Title: "Downloading update…", Message: "5.0 MB of 20.0 MB", Bar: true, Progress: 0.25,
		Buttons: []frontend.Button{{Action: frontend.Cancel, Label: "Cancel", Cancel: true}},
	})
	_, tt := show(s, frontend.StatusWidth, frontend.StatusHeight)
	if !tt.HasText("5.0 MB of 20.0 MB") {
		t.Errorf("texts %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if got := s.answers(); !slices.Equal(got, []fakeResponse{{1, frontend.Cancel, false}}) {
		t.Fatalf("responses %v", got)
	}
}

func TestFit(t *testing.T) {
	s := newFakeSession(status(1, "You’re up to date!", "App 1.0 is currently the newest version available."))
	_, tt := show(s, frontend.StatusWidth, frontend.StatusHeight)
	short := s.fit(t)
	if short[0] > frontend.StatusWidth || short[1] < 60 || short[1] > frontend.StatusHeight+40 {
		t.Errorf("a short status asks for %v", short)
	}
	// A longer text asks for more height, at the window's width.
	v := status(2, "Update Error!", "An error occurred while checking for updates. Please try again later.")
	v.Detail = strings.Repeat("dial tcp: lookup updates.example.com: no such host ", 4)
	s.set(v)
	tt.Frame()
	long := s.fit(t)
	if long[1] <= short[1] {
		t.Errorf("an error asks for %v, a short status for %v", long, short)
	}
	// The session widens the window to the usual width at least.
	tt.Resize(float32(max(long[0], frontend.StatusWidth)), float32(long[1]))
	tt.Frame()
	select {
	case got := <-s.fits:
		t.Errorf("the window asks for %v once it has the size it asked for, %v", got, long)
	default:
	}

	// Long labels widen the window.
	v = available(3, "Notes")
	for i := range v.Buttons {
		v.Buttons[i].Label = strings.Repeat(v.Buttons[i].Label+" ", 3)
	}
	s.set(v)
	tt.Resize(frontend.ReleaseWidth, frontend.ReleaseHeight)
	tt.Frame()
	if wide := s.fit(t); wide[0] <= frontend.ReleaseWidth {
		t.Errorf("long labels ask for %v", wide)
	}
}

// A long error shows in full, in a window that grows to fit it, and no
// tooltip covers the title.
func TestLongDetail(t *testing.T) {
	var icon bytes.Buffer
	png.Encode(&icon, image.NewRGBA(image.Rect(0, 0, 128, 128)))
	v := status(1, "Update Error!", "An error occurred while checking for updates. Please try again later.")
	v.Detail = "i/o timeout"
	s := newFakeSession(v)
	s.icon = icon.Bytes()
	_, tt := show(s, frontend.StatusWidth, frontend.StatusHeight)
	line, _ := tt.Find(v.Detail)
	// Three lines at the window's width.
	v.Detail = `mygo: checking for updates: Get "https://example.com/releases/latest/download/update-darwin-arm64.json": dial tcp 20.205.243.166:443: i/o timeout`
	s.set(v)
	tt.Frame()
	size := s.fit(t)
	tt.Resize(float32(max(size[0], frontend.StatusWidth)), float32(size[1]))
	tt.Frame()
	r, ok := tt.Find(v.Detail)
	if !ok || r.H < 2.5*line.H {
		t.Fatalf("the detail takes %v, a line of it %v", r, line)
	}
	if r.Y+r.H > float32(size[1]) {
		t.Errorf("the detail ends at %v in a window %v high", r.Y+r.H, size[1])
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(2 * time.Second)
	tt.Frame()
	if n := len(slices.DeleteFunc(tt.Texts(), func(s string) bool { return s != v.Detail })); n != 1 {
		t.Errorf("hovering the detail shows it %d times: %q", n, tt.Texts())
	}
}

func TestLayout(t *testing.T) {
	var icon bytes.Buffer
	png.Encode(&icon, image.NewRGBA(image.Rect(0, 0, 128, 128)))
	s := newFakeSession(available(1, "- An English item"))
	s.icon = icon.Bytes()
	_, tt := show(s, frontend.ReleaseWidth, frontend.ReleaseHeight)
	find := func(text string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("no %q", text)
		}
		return r
	}
	// The title, stretched across the column of texts, which the icon
	// leaves.
	body := find("A new version of App is available!")
	skip, later, install := find("Skip This Version"), find("Remind Me Later"), find("Install Update")
	if body.X < padSide+iconSize+iconGap || skip.X > later.X || later.X > install.X {
		t.Errorf("texts at %v, Skip at %v, Later at %v, Install at %v", body, skip, later, install)
	}
	// The checkbox starts where the texts' column does, within it.
	box := find(s.texts.AutomaticDownloads)
	if box.X != body.X || box.X+box.W > body.X+body.W {
		t.Errorf("the checkbox at %v in %v", box, body)
	}
	if bullet, item := find("•"), find("An English item"); bullet.X > item.X {
		t.Errorf("the bullet of English notes at %v, the item at %v", bullet, item)
	}
}

// The window follows the system's appearance in its own colors.
func TestAppearance(t *testing.T) {
	s := newFakeSession(status(1, "You’re up to date!", ""))
	_, tt := show(s, frontend.StatusWidth, frontend.StatusHeight)
	bg := func() (uint8, uint8, uint8) {
		img := tt.Image()
		p := img.RGBAAt(2, 2)
		return p.R, p.G, p.B
	}
	light, dark := frontend.Background()
	for _, c := range []struct {
		dark bool
		want style.Color
	}{{false, style.Hex(light)}, {true, style.Hex(dark)}, {false, style.Hex(light)}} {
		tt.SetDark(c.dark)
		if r, g, b := bg(); r != c.want.R || g != c.want.G || b != c.want.B {
			t.Errorf("dark %v: background %d,%d,%d, want %v", c.dark, r, g, b, c.want)
		}
	}
}

// A download's progress moving makes nothing again: the bar paints.
func TestProgressBudget(t *testing.T) {
	v := frontend.View{
		Prompt: 1, Title: "Downloading update…", Message: "5.0 MB of 20.0 MB", Bar: true, Progress: 0.25,
		Buttons: []frontend.Button{{Action: frontend.Cancel, Label: "Cancel", Cancel: true}},
	}
	s := newFakeSession(v)
	_, tt := show(s, frontend.StatusWidth, frontend.StatusHeight)
	before := tt.Stats()
	v.Progress = 0.5
	s.set(v)
	tt.Frame()
	after := tt.Stats()
	if after.Made != before.Made || after.Measured != before.Measured {
		t.Errorf("the progress moving made %d elements and measured %d", after.Made-before.Made, after.Measured-before.Measured)
	}
}

// Release notes share one selection scope across headings, list items and code
// blocks, while list markers stay unselectable.
func TestSelectAcrossNotes(t *testing.T) {
	const src = "### Highlights\n\n- First item\n  - Nested item\n- Second item\n\n```\ncode line\n```"
	s := newFakeSession(available(1, src))
	_, tt := show(s, frontend.ReleaseWidth, frontend.ReleaseHeight)

	head, ok := tt.Find("Highlights")
	if !ok {
		t.Fatalf("missing heading: %q", tt.Texts())
	}
	second, ok := tt.Find("Second item")
	if !ok {
		t.Fatalf("missing second item: %q", tt.Texts())
	}

	// Dragging across the heading and list items selects across blocks.
	from := ui.Point{X: head.X, Y: head.Y + head.H/2}
	to := ui.Point{X: second.X + second.W - 1, Y: second.Y + second.H/2}
	tt.Press(from, 0)
	tt.MoveTo(to)
	tt.Release(to)
	if !tt.Command("copy") {
		t.Fatal("copy command failed after cross-block drag")
	}
	dragged := tt.Clipboard()
	for _, want := range []string{"Highlights", "First item", "Nested item", "Second item"} {
		if !strings.Contains(dragged, want) {
			t.Errorf("cross-block drag copy missing %q: %q", want, dragged)
		}
	}
	if strings.Contains(dragged, "•") || strings.Contains(dragged, "◦") {
		t.Errorf("cross-block drag copy included list markers: %q", dragged)
	}

	// Select All spans every block in the release notes, including code blocks.
	tt.ClickAt(from)
	if !tt.Command("selectAll") {
		t.Fatal("selectAll command failed on release notes")
	}
	if !tt.Command("copy") {
		t.Fatal("copy command failed after selectAll")
	}
	all := tt.Clipboard()
	for _, want := range []string{"Highlights", "First item", "Nested item", "Second item", "code line"} {
		if !strings.Contains(all, want) {
			t.Errorf("selectAll copy missing %q: %q", want, all)
		}
	}
	if strings.Contains(all, "•") || strings.Contains(all, "◦") {
		t.Errorf("selectAll copy included list markers: %q", all)
	}
}
