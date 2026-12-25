package permissionflow

import (
	"slices"
	"strings"
	"testing"
)

func TestMacOS273OrLater(t *testing.T) {
	for _, tc := range []struct {
		major, minor int
		want         bool
	}{
		{26, 6, false}, {27, 0, false}, {27, 2, false},
		{27, 3, true}, {27, 4, true}, {28, 0, true},
	} {
		if macOS273OrLater(tc.major, tc.minor) != tc.want {
			t.Errorf("wrong guide for macOS %d.%d", tc.major, tc.minor)
		}
	}
}

func TestGuideForeground(t *testing.T) {
	if !settingsApp.track(true, false, false) || otherApp.track(true, true, false) {
		t.Fatal("the guide should follow Settings and hide when switching apps")
	}
	for _, helper := range []settingsOwner{privacyExtension, filePanel, authPanel} {
		if !helper.track(true, true, false) || helper.track(true, false, false) || helper.track(false, true, false) {
			t.Errorf("helper %d should keep only an existing step panel visible", helper)
		}
	}
	if !otherApp.track(true, true, true) {
		t.Error("lost the source during a drag")
	}
}

func TestStepsFrame(t *testing.T) {
	screen := rect{0, 0, 1512, 944}
	settings := rect{300, 282, 740, 522}
	if got, want := stepsFrame(settings, screen, 350), (rect{1048, 368, 296, 350}); got != want {
		t.Errorf("panel = %v, want %v", got, want)
	}
	// The picker extends beyond the page. Use the space to its right,
	// even if the left would fit the full width.
	picker := rect{385, 320, 855, 440}
	v := settingsView{frame: settings, sheet: picker}
	if got := stepsFrame(v.anchor(), screen, 360); got.X != picker.maxX()+stepsGap || got.maxX() != screen.maxX()-screenInset {
		t.Errorf("panel = %v beside picker %v", got, picker)
	}
	right := rect{730, 660, 740, 500}
	if got := stepsFrame(right, screen, 400); got.maxX() != right.X-stepsGap || got.maxY() != screen.maxY()-screenInset {
		t.Errorf("panel = %v, want to the left, inside the screen", got)
	}
	small := rect{-1024, -400, 1024, 700}
	if got := stepsFrame(rect{-950, -550, 870, 540}, small, 440); got.Y != small.Y+screenInset || got.maxX() > small.maxX()-screenInset {
		t.Errorf("panel %v outside secondary screen %v", got, small)
	}
}

func TestProtectionSteps(t *testing.T) {
	main := settingsWindow{id: 1, bounds: rect{300, 100, 740, 522}, alpha: 1}
	menu := settingsWindow{id: 2, bounds: rect{550, 622, 110, 122}, alpha: 1, layer: 101}
	choice := settingsWindow{id: 3, bounds: rect{400, 210, 540, 300}, alpha: 1}
	warnings := settingsWindow{id: 4, bounds: rect{400, 150, 540, 690}, alpha: 1}
	auth := settingsWindow{id: 5, owner: authPanel, bounds: rect{500, 300, 340, 200}, layer: 8, alpha: 1}
	var old settingsView
	var g progress
	for _, tc := range []struct {
		above []settingsWindow
		want  guideStep
	}{
		{nil, clickPlus},
		{[]settingsWindow{menu}, chooseRecent},
		{nil, clickPlus}, // dismissed menu
		{[]settingsWindow{choice}, override},
		{[]settingsWindow{warnings, choice}, review},
		{[]settingsWindow{auth, warnings}, authenticate},
		{[]settingsWindow{warnings}, review}, // cancelled authentication
		{nil, clickPlus},
	} {
		v := settingsViewOf(Accessibility, append(tc.above, main), old.id)
		g.follow(old, v)
		old = v
		if v.frame != main.bounds || g.current != tc.want {
			t.Errorf("above %v: got %v, want %s on main window", tc.above, v, tc.want)
		}
		if got, want := g.steps(Accessibility), []guideStep{clickPlus, chooseRecent, override, review, authenticate}; !slices.Equal(got, want) {
			t.Errorf("steps = %v, want %v", got, want)
		}
	}
}

func TestPickerSteps(t *testing.T) {
	main := settingsWindow{id: 1, bounds: rect{350, 110, 740, 522}, alpha: 1}
	picker := settingsWindow{id: 2, bounds: rect{290, 170, 860, 460}, alpha: 1}
	start := settingsViewOf(ScreenRecording, []settingsWindow{main}, 0)
	v := settingsViewOf(ScreenRecording, []settingsWindow{picker, main}, start.id)
	if v.frame != main.bounds || v.step != dragApp || v.sheet != picker.bounds {
		t.Fatalf("picker larger than its parent: %v", v)
	}
	var g progress
	g.follow(settingsView{}, start)
	if got, want := g.steps(ScreenRecording), []guideStep{clickPlus, authenticate, dragApp, clickAdd, clickLater}; !slices.Equal(got, want) {
		t.Errorf("before +: got %v, want %v", got, want)
	}
	g.follow(start, v)
	if got, want := g.steps(ScreenRecording), []guideStep{clickPlus, dragApp, clickAdd, clickLater}; !slices.Equal(got, want) {
		t.Errorf("when Settings skipped authentication: got %v, want %v", got, want)
	}
	b := flipRect(v.sheet, 982)
	g.drop(false, b, 440, 440)
	g.drop(true, b, 15, 70)
	if g.current != dragApp {
		t.Errorf("cancelled or unrelated drop advanced to %s", g.current)
	}
	g.drop(true, b, 440, 440)
	moved := v
	moved.sheet.X += 10
	g.follow(v, moved)
	if g.current != clickAdd {
		t.Errorf("after dropping in picker: %v, want Add", g)
	}
	alert := settingsWindow{id: 3, bounds: rect{585, 276, 260, 190}, alpha: 1}
	later := settingsViewOf(ScreenRecording, []settingsWindow{alert, main}, main.id)
	g.follow(moved, later)
	if g.current != clickLater {
		t.Errorf("after Add: %v, want Later", g)
	}
	g.follow(later, start)
	if g != (progress{current: clickPlus}) {
		t.Errorf("after dismissing the sheet: %v", g)
	}

	// On another attempt the system asks first.
	g.selectStep(authenticate)
	g.selectStep(dragApp)
	if got := g.steps(ScreenRecording); len(got) != 5 || got[1] != authenticate {
		t.Errorf("lost authentication: %v", got)
	}
}

func TestFullDiskAccessSteps(t *testing.T) {
	// Privacy & Security and Full Disk Access share the same window.
	// On 27.3 only clicking + adds a window, wider than its parent.
	main := settingsWindow{id: 1, bounds: rect{376, 54, 740, 522}, alpha: 1}
	picker := settingsWindow{id: 2, bounds: rect{316, 136, 880, 448}, alpha: 1}
	start := settingsViewOf(FullDiskAccess, []settingsWindow{main}, 0)
	open := settingsViewOf(FullDiskAccess, []settingsWindow{picker, main}, start.id)
	var g progress
	g.follow(settingsView{}, start)
	if g.current != clickPlus {
		t.Fatalf("on Privacy & Security: %v", g)
	}
	g.follow(start, open)
	if g.current != dragApp || open.sheet != picker.bounds {
		t.Fatalf("after +: %v, view %v", g, open)
	}
	g.follow(open, start)
	if g != (progress{current: clickPlus}) {
		t.Errorf("after cancelling the picker: %v", g)
	}
}

func TestChooseAppFallback(t *testing.T) {
	main := settingsWindow{id: 1, bounds: rect{300, 100, 740, 522}, alpha: 1}
	dialog := settingsWindow{id: 2, bounds: rect{385, 128, 570, 410}, owner: filePanel, alpha: 1}
	v := settingsViewOf(Accessibility, []settingsWindow{dialog, main}, main.id)
	var g progress
	g.selectStep(chooseRecent)
	g.selectStep(v.step)
	if got, want := g.steps(Accessibility), []guideStep{clickPlus, dragApp, clickAdd, override, review, authenticate}; !slices.Equal(got, want) {
		t.Errorf("Choose App: got %v, want %v", got, want)
	}
	g.selectStep(review)
	g.follow(v, v)
	if g.current != review {
		t.Error("overrode a manual step")
	}
	g.selectStep(clickPlus)
	if got := g.steps(Accessibility); got[1] != chooseRecent {
		t.Errorf("reopening the menu didn't restore Recently Requested: %v", got)
	}
}

func TestGuideMessages(t *testing.T) {
	app := "My {Test} App"
	for _, lang := range []string{"en", "ja", "zh-Hans", "zh-Hant"} {
		for _, key := range []string{"protection", "plus", "screenPlus", "diskPlus", "recent", "override", "review", "authenticate", "drag", "add", "later", "diskLater", "disk", "switch"} {
			if _, got, ok := guideMessages().Message(lang, key); !ok || got != lang {
				t.Errorf("%s: missing %s", lang, key)
			}
		}
		for _, step := range []guideStep{chooseRecent, dragApp, enableApp} {
			if s := step.text(Accessibility, app, lang); !strings.Contains(s, app) {
				t.Errorf("%s: lost app name in %q", lang, s)
			}
		}
	}
	if got := clickPlus.text(ScreenRecording, app, "zh-CN"); !strings.Contains(got, "录屏与系统录音") {
		t.Errorf("wrong list: %s", got)
	}
	if got := clickPlus.text(FullDiskAccess, app, "zh-CN"); !strings.Contains(got, "完全磁盘访问权限") || !strings.Contains(got, "「+」") {
		t.Errorf("missing navigation to Full Disk Access or +: %s", got)
	}
	if got := clickLater.text(FullDiskAccess, app, "en"); !strings.Contains(got, "Quit Later") {
		t.Errorf("wrong Full Disk Access restart button: %s", got)
	}
	if got := review.text(Accessibility, app, "zh-Hans"); !strings.Contains(got, "「好」") || !strings.Contains(got, "允许系统与 App 保护覆盖") {
		t.Errorf("incomplete warnings step: %s", got)
	}
}
