package terminal

import (
	"encoding/base64"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

func report7501(body string) string { return "\x1b]7501;" + body + "\a" }

func TestProgramStatusQuery(t *testing.T) {
	loadLib(t)
	const reply = "\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"
	for _, enabled := range []bool{false, true} {
		conn := newPipe()
		opts := Options{Conn: conn, ShellIntegration: true}
		if enabled {
			opts.OnProgramStatus = func([]ProgramStatus) { t.Error("unexpected status change") }
		}
		term, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		defer term.Close()
		term.Feed([]byte("\x1b[c"))
		da := conn.take(term)
		if da == "" {
			t.Fatal("no device attributes")
		}
		// Programs send DA right after the query to tell when to stop waiting.
		term.Feed([]byte("\x1b[c\x1b]7501;?\x1b"))
		term.Feed([]byte("\\\x1b[c" + report7501("?")))
		want := da + da
		if enabled {
			want = da + reply + da + reply
		}
		if got := conn.take(term); got != want {
			t.Fatalf("enabled=%v: replies = %q, want %q", enabled, got, want)
		}
		term.Feed([]byte(reply + "\x1bP" + report7501("?") + "\x1b\\\x1b]7501;?\x18\a"))
		if got := conn.take(term); got != "" {
			t.Fatalf("answered a reply, an opaque string or a canceled query: %q", got)
		}
		if !enabled {
			term.Feed([]byte(report7501("state=idle")))
			if term.ProgramStatuses() != nil {
				t.Fatal("tracked program reports without a callback")
			}
		}
	}
}

func TestProgramStatusFromFeed(t *testing.T) {
	loadLib(t)
	var calls int
	var last []ProgramStatus
	var term *Terminal
	term, err := New(Options{Conn: newPipe(), OnProgramStatus: func(s []ProgramStatus) {
		if !slices.Equal(term.ProgramStatuses(), s) {
			t.Error("callback and getter disagree")
		}
		calls++
		last = s
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("\x1b]75"))
	term.Feed([]byte("01;state=idle:app=deploy\x1b"))
	if calls != 0 {
		t.Fatal("reported an incomplete sequence")
	}
	term.Feed([]byte("\\" + report7501("id=b/test:state=blocked:kind=permission:msg=R28/:progress=0") +
		report7501("id=b:state=working:app=build:progress=50") + report7501("id=ba:state=done")))
	want := []ProgramStatus{
		{State: ProgramIdle, App: "deploy"},
		{ID: "b", State: ProgramWorking, App: "build", Progress: 50, HasProgress: true},
		{ID: "b/test", State: ProgramBlocked, App: "build", Kind: "permission", Message: "Go?", HasProgress: true},
		{ID: "ba", State: ProgramDone, App: "deploy"},
	}
	if calls != 1 || !slices.Equal(last, want) {
		t.Fatalf("got %d calls, last %+v, want one with %+v", calls, last, want)
	}
	last[0].App = "changed"
	term.ProgramStatuses()[1].App = "changed"
	term.Feed([]byte(report7501("state=working") + report7501("state=idle:app=deploy")))
	if calls != 1 || !slices.Equal(term.ProgramStatuses(), want) {
		t.Fatal("snapshot aliased terminal data or unchanged chunk was reported")
	}
	term.Feed([]byte(report7501("id=b:state=error")))
	want[1] = ProgramStatus{ID: "b", State: ProgramError, App: "deploy"}
	want[2].App = "deploy"
	if calls != 2 || !slices.Equal(last, want) {
		t.Fatalf("replacement and inheritance: %+v", last)
	}
	term.Feed([]byte(report7501("id=b:state=clear")))
	if calls != 3 || !slices.Equal(last, []ProgramStatus{want[0], want[3]}) {
		t.Fatalf("clearing a subtree: %+v", last)
	}
	term.Feed([]byte(report7501("id=ba:state=clear") + report7501("id=ba:state=done")))
	if calls != 3 {
		t.Fatal("clearing and restoring a record published an unchanged snapshot")
	}
	term.Feed([]byte(report7501("id=ba:state=clear") + report7501("id=a:state=done")))
	want[3].ID = "a"
	if calls != 4 || !slices.Equal(last, []ProgramStatus{want[0], want[3]}) {
		t.Fatalf("replacing a record with another ID: %+v", last)
	}
	term.Feed([]byte(report7501("state=clear")))
	if calls != 5 || len(last) != 0 {
		t.Fatal("missing empty snapshot")
	}
}

func TestProgramStatusLifetime(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	var changes [][]ProgramStatus
	term, err := New(Options{Conn: conn, OnProgramStatus: func(s []ProgramStatus) {
		changes = append(changes, s)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	active := report7501("state=working") + report7501("state=blocked:id=a")
	results := report7501("state=done:id=b") + report7501("state=error:id=c")
	term.Feed([]byte(active + results))
	term.Feed([]byte("\x1b[?1049h\x1b[!p\x1b[?1049l\x1b]133;D;0\a"))
	if len(changes) != 1 || len(changes[0]) != 4 {
		t.Fatalf("lost records before a prompt: %+v", changes)
	}
	term.Feed([]byte("\x1b]133;A\a"))
	want := []ProgramStatus{{ID: "b", State: ProgramDone}, {ID: "c", State: ProgramError}}
	if !slices.Equal(term.ProgramStatuses(), want) || term.ShellStatus() != (ShellStatus{}) {
		t.Fatal("prompt did not expire busy records independently of shell tracking")
	}
	term.Feed([]byte("\x1bc"))
	if len(changes) != 3 || len(changes[2]) != 0 {
		t.Fatal("full reset did not clear all records")
	}
	term.Feed([]byte(active + results))
	conn.Close()
	wait.For(t, "connection exit", term.Done())
	if !slices.Equal(term.ProgramStatuses(), want) {
		t.Fatal("wrong records after exit")
	}
}

func TestProgramStatusClaudeCode(t *testing.T) {
	loadLib(t)
	data, err := os.ReadFile("testdata/claude-code.vt")
	if err != nil {
		t.Fatal(err)
	}
	conn := newPipe()
	term, err := New(Options{Conn: conn, OnProgramStatus: func([]ProgramStatus) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	for i := range data {
		term.Feed(data[i : i+1])
	}
	want := []ProgramStatus{{App: "claude-code", State: ProgramIdle}}
	if !slices.Equal(term.ProgramStatuses(), want) || !strings.Contains(conn.take(term), "\x1b]7501;?") {
		t.Fatal("missed Claude Code's report or query")
	}
}

func TestProgramStatusCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	loadLib(t)
	var changes [][]ProgramStatus
	term, err := New(Options{
		Command:         []string{"sh", "-c", "printf '\\033]7501;state=working\\007\\033]7501;state=done:id=job\\007'"},
		OnProgramStatus: func(s []ProgramStatus) { changes = append(changes, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Resize(80, 24)
	wait.For(t, "program exit", term.Done())
	want := []ProgramStatus{{ID: "job", State: ProgramDone}}
	if len(changes) < 2 || !slices.Equal(changes[len(changes)-1], want) {
		t.Fatalf("program reports through exit: %+v", changes)
	}
}

func TestProgramStatusLimits(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe(), OnProgramStatus: func([]ProgramStatus) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	feed := func(body string) { term.Feed([]byte(report7501(body))) }
	encode := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	msg := strings.Repeat("m", 2048)
	feed("state=working:msg=" + encode(msg) + ":title=SGk")
	want := []ProgramStatus{{State: ProgramWorking, Title: "Hi", Message: msg}}
	if !slices.Equal(term.ProgramStatuses(), want) {
		t.Fatal("missed long report or unpadded title")
	}
	for _, body := range []string{
		"kind=auth", "state=unknown", "state=clear:id=", "state=clear:id=a//b", "state=clear:id=a,b",
		"state=idle:id=" + strings.Repeat("i", 33), "state=idle:id=a/b/c/d/e/f/g/h/i",
		"state=idle:app=" + strings.Repeat("a", 33), "state=idle:abcdefghijklmnopq=x",
		"state=idle:title=" + encode(strings.Repeat("t", 193)), "state=idle:msg=" + encode(msg+"m"),
		"state=clear:msg=Y", "state=clear:msg=" + encode("\x1b[1m"), "state=clear:title=" + encode("\u0085"),
		"state=idle:msg=/w==", "state=idle:x=" + strings.Repeat("a", 4096),
	} {
		feed(body)
		if !slices.Equal(term.ProgramStatuses(), want) {
			t.Fatalf("applied malformed report %.80q", body)
		}
	}
	feed("state=idle:bad:unknown=x:state=blocked:kind=other:progress=101")
	if !slices.Equal(term.ProgramStatuses(), []ProgramStatus{{State: ProgramBlocked}}) {
		t.Fatalf("optional fields or duplicate keys: %+v", term.ProgramStatuses())
	}
	for i := 1; i < 256; i++ {
		feed(fmt.Sprintf("state=idle:id=%03d", i))
	}
	feed("state=blocked") // Refresh the oldest, even with the same contents.
	feed("state=idle:id=new")
	if got := term.ProgramStatuses(); len(got) != 256 || got[0].ID != "" || got[1].ID != "002" {
		t.Fatal("did not evict the least recently updated record")
	}
}

func TestProgramStatusSequenceLength(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe(), OnProgramStatus: func([]ProgramStatus) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	for _, end := range []string{"\a", "\x1b\\"} {
		const start = "\x1b]7501;state=idle:extra="
		fill := strings.Repeat("x", 4096-len(start)-len(end))
		term.Feed([]byte(start + fill + "x" + end))
		if len(term.ProgramStatuses()) != 0 {
			t.Fatal("accepted a 4097 byte sequence")
		}
		term.Feed([]byte(start + fill + end))
		if !slices.Equal(term.ProgramStatuses(), []ProgramStatus{{State: ProgramIdle}}) {
			t.Fatal("dropped a 4096 byte sequence")
		}
		term.Feed([]byte(report7501("state=clear")))
	}
}

func TestProgramStatusWithShell(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	var calls int
	term, err := New(Options{Conn: conn, ShellIntegration: true, OnProgramStatus: func([]ProgramStatus) { calls++ }})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("\x1b]133;C\a" + report7501("state=working")))
	term.Feed([]byte("\x1b]133;A;" + strings.Repeat("x", 1024) + "\a"))
	if calls != 1 || term.ShellStatus().Phase != ShellRunning ||
		!slices.Equal(term.ProgramStatuses(), []ProgramStatus{{State: ProgramWorking}}) {
		t.Fatalf("oversized prompt: shell %+v, programs %+v, calls %d", term.ShellStatus(), term.ProgramStatuses(), calls)
	}
	term.Feed([]byte(report7501("?") + "\x1b]133;D;42\a\x1b]133;A\a" + report7501("state=done") + report7501("?")))
	if calls != 2 || !slices.Equal(term.ProgramStatuses(), []ProgramStatus{{State: ProgramDone}}) {
		t.Fatal("prompt cleared a later report in the same chunk")
	}
	if term.ShellStatus() != (ShellStatus{Phase: ShellIdle, ExitCode: 42, HasExitCode: true}) ||
		strings.Count(conn.take(term), "\x1b]7501;?") != 2 {
		t.Fatal("lost shell result or query reply at a prompt")
	}
}

func TestProgramStatusReentrantFeed(t *testing.T) {
	loadLib(t)
	var term *Terminal
	var changes [][]ProgramStatus
	term, err := New(Options{
		Conn: newPipe(),
		OnShellStatus: func(s ShellStatus) {
			if s.Phase == ShellRunning {
				term.Feed([]byte(report7501("state=done")))
			}
		},
		OnProgramStatus: func(s []ProgramStatus) { changes = append(changes, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("\x1b]133;C\a" + report7501("state=working")))
	want := []ProgramStatus{{State: ProgramDone}}
	if len(changes) != 1 || !slices.Equal(changes[0], want) || !slices.Equal(term.ProgramStatuses(), want) {
		t.Fatalf("callbacks %+v, current %+v", changes, term.ProgramStatuses())
	}
}
