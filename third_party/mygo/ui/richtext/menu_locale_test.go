package richtext_test

import (
	"testing"

	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestContextMenuLocale(t *testing.T) {
	doc := richtext.NewDocument(richtext.NewText("Example"))
	w := ui.NewTester(func() {
		ui.Current().SetMenuPresentation(ui.PopoverMenus)
		richtext.Editor(doc).Style(style.Width(420), style.Height(290))
	}, 460, 350)
	defer w.Close()
	defer w.SetLocale("")

	w.SetLocale("zh-Hans")
	w.Frame()
	w.RightClickAt(ui.Point{X: 20, Y: 12})
	w.Frame()
	for _, label := range []string{"剪切", "复制", "粘贴", "全选"} {
		if !w.HasText(label) {
			t.Errorf("zh-Hans context menu missing %q; got %v", label, w.Texts())
		}
	}

	w.Key(0, ui.KeyEscape)
	w.Frame()

	w.SetLocale("en")
	w.Frame()
	w.RightClickAt(ui.Point{X: 20, Y: 12})
	w.Frame()
	for _, label := range []string{"Cut", "Copy", "Paste", "Select All"} {
		if !w.HasText(label) {
			t.Errorf("en context menu missing %q; got %v", label, w.Texts())
		}
	}
}
