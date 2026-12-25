package permissionflow

import (
	"embed"
	"io/fs"
	"sync"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/i18nlink"
)

func macOS273OrLater(major, minor int) bool {
	return major > 27 || major == 27 && minor >= 3
}

// Keep the instructions out of the catalog every MyGo app links.
//
//go:embed guide/*.json
var guideFiles embed.FS

var (
	guideOnce    sync.Once
	guideCatalog *i18n.Catalog
)

func guideMessages() *i18n.Catalog {
	guideOnce.Do(func() {
		files, err := fs.Sub(guideFiles, "guide")
		if err != nil {
			panic(err)
		}
		c, err := i18nlink.NewLibraryCatalog(files, "en", "permissionflow")
		if err != nil {
			panic(err)
		}
		guideCatalog = c.(*i18n.Catalog)
	})
	return guideCatalog
}

// A step names its message. The same step can have a different number
// depending on whether Settings asked for authentication or opened a picker.
type guideStep string

const (
	clickPlus    guideStep = "plus"
	chooseRecent guideStep = "recent"
	override     guideStep = "override"
	review       guideStep = "review"
	authenticate guideStep = "authenticate"
	dragApp      guideStep = "drag"
	clickAdd     guideStep = "add"
	clickLater   guideStep = "later"
	reviewDisk   guideStep = "disk"
	enableApp    guideStep = "switch"
)

func (s guideStep) text(p Permission, app, lang string) string {
	key := string(s)
	switch {
	case s == clickPlus && p == ScreenRecording:
		key = "screenPlus"
	case s == clickPlus && p == FullDiskAccess:
		// Opening the row doesn't create a new window for the guide
		// to detect. Keep it and the + button in the same step.
		key = "diskPlus"
	case s == clickLater && p == FullDiskAccess:
		key = "diskLater"
	}
	return guideMessages().Format(lang, key, map[string]any{"app": app})
}

type progress struct {
	current guideStep
	picker  bool // Choose App… in place of Recently Requested
	auth    bool // Settings asked before opening the picker
}

// Moving or resizing a window should not undo a drop or a manual choice.
func (g *progress) follow(old, next settingsView) {
	if old.id != next.id || old.step != next.step || old.sheetID != next.sheetID {
		g.selectStep(next.step)
	}
}

// The drag source gets the operation and the final point in AppKit
// coordinates. A cancelled drag or a drop in another app changes nothing.
func (g *progress) drop(accepted bool, picker rect, x, y float64) {
	if !accepted || g.current != dragApp {
		return
	}
	if picker.W != 0 && (x < picker.X || x >= picker.maxX() || y < picker.Y || y >= picker.maxY()) {
		return
	}
	g.selectStep(clickAdd)
}

func (g *progress) selectStep(s guideStep) {
	switch s {
	case clickPlus, chooseRecent:
		*g = progress{}
	case dragApp, clickAdd:
		g.picker = true
	case authenticate:
		g.auth = true
	}
	g.current = s
}

func (g progress) steps(p Permission) []guideStep {
	steps := []guideStep{clickPlus}
	if p == Accessibility {
		if g.picker {
			steps = append(steps, dragApp, clickAdd)
		} else {
			steps = append(steps, chooseRecent)
		}
		return append(steps, override, review, authenticate)
	}
	if p != FullDiskAccess && (!g.picker || g.auth) {
		steps = append(steps, authenticate)
	}
	steps = append(steps, dragApp, clickAdd)
	switch p {
	case FullDiskAccess:
		return append(steps, reviewDisk, authenticate, clickLater)
	case ScreenRecording, InputMonitoring:
		return append(steps, clickLater)
	}
	return append(steps, enableApp)
}

// The panel follows the right edge, including a picker wider than the
// window. Prefer a narrower panel to covering the picker or its Add button.
const (
	stepsWidth = 296
	stepsGap   = 8
)

func stepsFrame(settings, screen rect, height float64) rect {
	left := settings.X - stepsGap - screen.X - screenInset
	right := screen.maxX() - screenInset - settings.maxX() - stepsGap
	w := min(stepsWidth, max(panelMinWidth, right), screen.W-2*screenInset)
	x := settings.maxX() + stepsGap
	if right < panelMinWidth && left > right {
		w = min(stepsWidth, max(panelMinWidth, left), screen.W-2*screenInset)
		x = settings.X - stepsGap - w
	}
	y := settings.Y + (settings.H-height)/2
	x = max(screen.X+screenInset, min(x, screen.maxX()-screenInset-w))
	y = max(screen.Y+screenInset, min(y, screen.maxY()-screenInset-height))
	return rect{x, y, w, height}
}

// settingsView describes the window and the frontmost menu or sheet the
// guide follows. Only the hint depends on the shape of a sheet. It must
// never decide whether the user granted a permission.
type settingsView struct {
	id      int
	frame   rect
	sheetID int
	sheet   rect
	step    guideStep
}

// Windows come front to back. On 27.3 both protection sheets are about
// 540 points wide, the choice about 300 high and the warnings much taller.
// The file picker is usually wider than either and the restart alert is
// narrow. These are hints only: the controls aren't available to read.
func settingsViewOf(p Permission, windows []settingsWindow, previous int) settingsView {
	const popupMenuLayer = 101 // kCGPopUpMenuWindowLevel
	i := mainSettingsWindow(windows, previous)
	if i < 0 {
		return settingsView{}
	}
	v := settingsView{id: windows[i].id, frame: windows[i].bounds, step: clickPlus}
	for _, w := range windows[:i] {
		b := w.bounds
		if w.alpha <= 0 || b.W < 80 || b.H < 24 {
			continue
		}
		if p == Accessibility && w.layer == popupMenuLayer && (w.owner == settingsApp || w.owner == privacyExtension) {
			v.step = chooseRecent
			break
		}
		if !v.frame.intersects(b) || b.W < 200 || b.H < 100 || b == v.frame {
			continue
		}
		switch {
		case w.owner == authPanel:
			v.step = authenticate
		case w.owner == filePanel:
			v.step = dragApp
		case w.layer != 0:
			continue
		case b.W >= 600 && b.H >= 300:
			v.step = dragApp
		case p == Accessibility:
			switch {
			case b.W < 400:
				v.step = authenticate
			case b.H > b.W*0.8:
				v.step = review
			default:
				v.step = override
			}
		case p == FullDiskAccess && b.W >= 400:
			v.step = reviewDisk
		case p != FullDiskAccess && b.W >= 460 && b.H >= 280:
			v.step = dragApp
		case b.W < 400 && (p == ScreenRecording || p == InputMonitoring || p == FullDiskAccess):
			v.step = clickLater
		default:
			v.step = authenticate
		}
		v.sheetID, v.sheet = w.id, b
		break
	}
	return v
}

// Keep a wide file picker clear, even if it extends beyond Settings.
func (v settingsView) anchor() rect {
	r := v.frame
	if v.sheet.W > 0 {
		x := min(r.X, v.sheet.X)
		r.W = max(r.maxX(), v.sheet.maxX()) - x
		r.X = x
	}
	return r
}
