package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// TestGuessViewWritesNoSignalInBody 守 mygo 的告警：
// 「views.go:593 writes a signal while a component's body, a memo or an
// effect runs, which should only read」。
//
// 电台页进场会自动开台，而开台要写 queueOpen（startRadioFromUI）。写在
// 视图体里会让正在建的那个视图自己再醒一次；开台必须发生在事件处理器
// 口径的回调里（这里是排到下一拍的定时器）。
func TestGuessViewWritesNoSignalInBody(t *testing.T) {
	app := &App{
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		API:           backend.NewClient("http://127.0.0.1:1"),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/guess"),
		Covers:        NewCoverCache(),
		singers:       map[string]*singerState{},
		albums:        map[string]*albumState{},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Frame()
	if writes := tester.OwnedWrites(); len(writes) > 0 {
		t.Fatalf("视图体里写了信号：%v", writes)
	}
}
