package mobile

import (
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	_ "github.com/egoist/mygo/locales/ja"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The wheels of a DatePicker and a TimePicker are named, for screen
// readers, in the window's language.
func TestPickerWheelsInTheLanguage(t *testing.T) {
	v := ui.NewSignal(time.Date(2024, time.March, 15, 21, 5, 0, 0, time.UTC))
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			DatePicker(v)
			TimePicker(v).Style(style.Width(style.Fill))
		})
	}, 400, 500)
	tt.SetRegion(i18n.Region{Locale: "ja", HourCycle: 12})
	tt.SetLocale("ja")
	t.Cleanup(func() { tt.SetLocale("") })
	tt.Frame()
	for _, name := range []string{"Month", "Day", "Year", "Hour", "Minute", "AM/PM"} {
		if _, ok := tt.AccessNamed(name); ok {
			t.Errorf("a wheel is named %q in Japanese", name)
		}
	}
	for _, name := range []string{"月", "日", "年", "時", "分", "午前/午後"} {
		if _, ok := tt.AccessNamed(name); !ok {
			t.Errorf("no wheel named %q in Japanese", name)
		}
	}
}
