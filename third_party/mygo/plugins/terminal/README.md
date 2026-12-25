# terminal

A terminal for [MyGo](https://github.com/egoist/mygo) apps of native UI: a
view that runs the user's shell, or any program, in a pseudo-terminal, with
[Ghostty](https://ghostty.org)'s terminal emulator, libghostty-vt, loaded
at run time with no cgo.

```go
import (
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

term, err := terminal.New(terminal.Options{})
// ...
mygo.NewWindow(mygo.WindowOptions{Title: "Terminal", Content: ui.View(func() {
	terminal.View(term).Style(s.Width(s.Fill), s.Height(s.Fill)).Focus()
})})
```

## Links an app supplies

`Options.LinkAt` asks an app for links the built-in detection misses,
including a path a program hard-wrapped onto an indented row, which is not
a soft wrap. It is asked first, on hover and on Command+click, and returns a
`Link` whose `Text` is what opens, `Path` whether it is a file path, and
`Spans` the cells of each row to underline. Returning `ok=false` falls back
to the built-in detection: hyperlinks, URLs and printed paths.

```go
term, err := terminal.New(terminal.Options{
	LinkAt: func(screen terminal.LinkScreen, col, row int) (terminal.Link, bool) {
		first, firstCols := screen.RowText(0)
		second, secondCols := screen.RowText(1)
		first = strings.TrimRight(first, " ")
		second = strings.TrimRight(second, " ")
		if first == "" || second == "" || row > 1 {
			return terminal.Link{}, false
		}
		path := first + strings.TrimSpace(second)
		if !strings.HasPrefix(path, "/home/user/project/docs/") {
			return terminal.Link{}, false
		}
		indent := len(second) - len(strings.TrimLeft(second, " "))
		n1, n2 := len([]rune(first)), len([]rune(second))
		spans := []terminal.LinkSpan{
			{Row: 0, Col0: firstCols[0], Col1: firstCols[n1-1] + 1},
			{Row: 1, Col0: secondCols[indent], Col1: secondCols[n2-1] + 1},
		}
		inside := false
		for _, s := range spans {
			inside = inside || s.Row == row && col >= s.Col0 && col < s.Col1
		}
		if !inside {
			return terminal.Link{}, false
		}
		return terminal.Link{Text: path, Path: true, Spans: spans}, true
	},
})
```

`LinkScreen` reads the viewport size, each row's text with its runes' cell
columns (`RowText`) and whether a row soft-wraps (`Wraps`). It is valid only
during the call: the callback runs on the main thread with the terminal's
lock held, so it reads through `LinkScreen` rather than the terminal's
locking methods and does not keep the screen after returning.

See [the documentation](../../docs/plugins/terminal.md), and
`examples/terminal` for an app.

On Android and iOS, there is no local PTY: pass `Options.Conn` to attach the
terminal to a remote stream (such as SSH or a remote PTY). `mygo build` and
`mygo dev` bundle `libghostty-vt` into `jniLibs/<abi>/` on Android and
`Frameworks/libghostty-vt.framework/` on iOS.

`go generate` here builds libghostty-vt for every platform with Zig, from
the commit of Ghostty in `internal/libbuild`, into `build/`, and writes
`mygo-plugin.json`, which names the files and their SHA-256 for the CLI and
this package: publish them as the assets of the release that file points
at. It writes `ghostty_themes.go` too, the themes that Ghostty ships, which
`go run ./internal/libbuild -themes` writes alone, without Zig.
