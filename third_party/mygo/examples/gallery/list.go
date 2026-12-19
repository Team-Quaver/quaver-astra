package main

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tableFile is a file of the table on the List page.
type tableFile struct {
	id   int
	name *ui.Signal[string] // renamed in place
	kind string
	size int
}

func tableFiles() []tableFile {
	var files []tableFile
	for i, name := range []string{"report.pdf", "photo.jpg", "notes.md", "budget.xlsx", "slides.key", "song.mp3", "archive.zip", "logo.svg"} {
		kind := map[string]string{"pdf": "PDF document", "jpg": "JPEG image", "md": "Markdown", "xlsx": "Spreadsheet", "key": "Presentation", "mp3": "MP3 audio", "zip": "ZIP archive", "svg": "SVG image"}[name[strings.LastIndexByte(name, '.')+1:]]
		files = append(files, tableFile{id: i, name: ui.NewSignal(name), kind: kind, size: (i*37%11 + 1) * 173})
	}
	return files
}

// sortFiles returns files in order.
func sortFiles(files []tableFile, order ui.SortOrder) []tableFile {
	rows := slices.Clone(files)
	slices.SortStableFunc(rows, func(a, b tableFile) int {
		var d int
		switch order.Column {
		case "Name":
			d = strings.Compare(strings.ToLower(a.name.Peek()), strings.ToLower(b.name.Peek()))
		case "Kind":
			d = strings.Compare(a.kind, b.kind)
		case "Size":
			d = a.size - b.size
		}
		if order.Descending {
			d = -d
		}
		return d
	})
	return rows
}

var (
	rowsBox  = s.Of(s.Height(420), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Padding(4))
	listRow  = s.Of(s.Direction(s.Horizontal), s.Height(32), s.Padding(0, 12), s.Gap(10), s.Align(s.Center), s.Grow(1))
	small12  = s.Of(s.Font("monospace"), s.FontSize(12))
	twoCards = s.Of(s.Direction(s.Horizontal), s.Gap(18), s.Align(s.Stretch), s.Height(260))
	treeCard = s.Width(220)
	growCard = s.Of(s.Grow(1), s.MinWidth(0))
	fillList = s.Of(s.Grow(1), s.Height(0))
)

func (g *gallery) list() {
	c := ui.Current()
	filter := ui.NewSignal("")
	picked := ui.NewSignal(-1)
	rows := ui.NewMemoFunc(func() []int {
		f := filter.Get()
		var rows []int
		for i := range 10000 {
			if f == "" || strings.Contains(strconv.Itoa(i), f) {
				rows = append(rows, i)
			}
		}
		return rows
	}, slices.Equal)
	open := func(n int) { g.router.Push(fmt.Sprintf("/list/%d", n)) }
	ui.TextInput(filter).Placeholder("Filter 10,000 rows").Label("Filter")
	var list *ui.ListElement[int, int]
	ui.Row().Style(row, s.Gap(12)).Children(func() {
		ui.Text(func() string {
			return fmt.Sprintf("%d rows; only those in view are made. Pick one with a click or the arrows, open it with a double click or Enter; right-click one for its menu.", len(rows.Get()))
		}).Style(muted, grow)
		ui.Button("Show picked").Disabled(func() bool { return !slices.Contains(rows.Get(), picked.Get()) }).OnClick(func() {
			// The row may not be made: the list scrolls to it all the same.
			list.ScrollTo(slices.Index(rows.Peek(), picked.Peek()), s.Center)
		})
	})
	// A row opens in a page of its own; back, the list is as it was.
	list = ui.List(rows, func(n int) int { return n }, func(n int, _ ui.ListRow) {
		ui.Row().Style(listRow).ContextMenu(func(m *ui.Menu) {
			m.Item("Open").OnClick(func() { open(n) })
			m.Item("Pick").OnClick(func() { picked.Set(n) })
			m.Item("Starred").Checked(g.starred.PeekHas(n)).OnClick(func() { g.starred.Toggle(n) })
			m.Separator()
			m.Item("Copy Square").OnClick(func() { mygo.Clipboard.WriteText(fmt.Sprint(n * n)) })
		}).Children(func() {
			ui.Text(func() string {
				if g.starred.Has(n) {
					return fmt.Sprintf("Row %d  ★", n)
				}
				return fmt.Sprintf("Row %d", n)
			}).Style(grow)
			ui.Textf("%d²  =  %d", n, n*n).Style(small12)
		})
	}).RowHeight(32).Select(picked).RowLabel(func(n int) string { return fmt.Sprintf("Row %d", n) }).
		OnActivate(open).Label("Rows").Style(rowsBox)
	g.chatCard()
	ui.Row().Style(twoCards).Children(func() {
		card("Tree", func() {
			type node struct {
				path string
				kids []node
			}
			roots := []node{
				{"ui", []node{{"ui/widgets.go", nil}, {"ui/text", []node{{"ui/text/layout.go", nil}}}}},
				{"go.mod", nil},
			}
			leaf := ui.NewSignal("")
			ui.Tree(roots, func(n node) string { return n.path }, func(n node) []node { return n.kids },
				func(n node, _ ui.TreeRow) {
					ui.Text(n.path[strings.LastIndexByte(n.path, '/')+1:]).Style(oneLine)
				}).Select(leaf).Expanded(ui.NewSet("ui")).Label("Files").Style(fillList)
		}).Style(treeCard)
		card("Table", func() {
			cols := []ui.TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind", Width: 120, Sortable: true}, {Title: "Size", Width: 90, Align: s.End, Sortable: true}}
			files := tableFiles()
			order := ui.NewSignal(ui.SortOrder{Column: "Name"})
			chosen := ui.NewSet[int]()
			sorted := ui.NewMemoFunc(func() []tableFile { return sortFiles(files, order.Get()) }, nil)
			ui.Table(sorted, func(f tableFile) int { return f.id }, cols, func(f tableFile, col int) {
				switch col {
				case 0:
					ui.EditableText(f.name)
				case 1:
					ui.Text(f.kind).Style(oneLine)
				case 2:
					ui.Textf("%d KB", f.size)
				}
			}).Sort(order).SelectMany(chosen).RowLabel(func(f tableFile) string { return f.name.Peek() }).
				OnActivate(func(f tableFile) { c.Toast("Opened " + f.name.Peek()) }).Label("Files").Style(fillList)
			cmd, rename := "Ctrl", "F2"
			if runtime.GOOS == "darwin" {
				cmd, rename = "Cmd", "Return"
			}
			ui.Text(func() string {
				return fmt.Sprintf("%d chosen. Shift-click or %s-click to choose several; type a name to go to it; %s renames. Click a header to sort, and drag its edge to resize it.", chosen.Len(), cmd, rename)
			}).Style(small)
		}).Style(growCard)
	})
	card("Outline", func() {
		// 100 folders of 100 files, made only as they show, in a table's
		// columns, which sort by name.
		order := ui.NewSignal(ui.SortOrder{Column: "Name"})
		names := func(prefix string, n int) []string {
			items := make([]string, n)
			for i := range items {
				j := i + 1
				if order.Get().Descending {
					j = n - i
				}
				items[i] = fmt.Sprintf("%s %03d", prefix, j)
			}
			return items
		}
		folder := func(item string) bool { return strings.HasPrefix(item, "Folder") && !strings.Contains(item, "/") }
		children := func(item string) []string {
			if !folder(item) {
				return nil
			}
			return names(item+"/File", 100)
		}
		cols := []ui.TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind", Width: 110}}
		ui.OutlineTable(func() []string { return names("Folder", 100) }, func(item string) string { return item }, children, cols,
			func(item string, col int) {
				switch {
				case col == 0:
					ui.Text(item[strings.LastIndexByte(item, '/')+1:]).Style(oneLine)
				case folder(item):
					ui.Text("Folder").Style(small)
				default:
					ui.Text("Document").Style(small)
				}
			}).Sort(order).Select(ui.NewSignal("")).Label("Outline").Style(fillList)
		ui.Text("10,100 items, made only as they show. Right and Left open and close the item chosen, and Option-click or Option with them all inside.").Style(small)
	}).Style(s.Height(340))
	card("Grid view", func() {
		// 10,000 swatches, as many columns as fit, several chosen by their
		// numbers, in the order the user drags them to.
		order := make([]int, 10000)
		for i := range order {
			order[i] = i
		}
		swatches := ui.NewSignalFunc(order, nil)
		chosen := ui.NewSet[int]()
		ui.GridView(swatches, func(n int) int { return n }, func(n int, _ ui.ListRow) {
			ui.Box().Style(s.Grow(1), s.AlignSelf(s.Stretch), s.Radius(6), s.Background(hsl(float64(n%36)*10, 0.6, 0.65)))
			ui.Textf("%d", n).Style(s.FontSize(12), s.AlignSelf(s.Center), s.Padding(4, 0))
		}).CellSize(96, 96).SelectMany(chosen).ItemLabel(func(n int) string { return fmt.Sprintf("Swatch %d", n) }).
			Reorder(func(items []int, to int) { swatches.Set(ui.MoveItems(swatches.Peek(), items, to)) }).
			Label("Swatches").Style(s.Grow(1), s.Height(0), s.Gap(6), s.Padding(6))
		ui.Text(func() string {
			return fmt.Sprintf("%d chosen of 10,000, made only as they show. The arrows move in both directions; Shift and Cmd choose several, and dragging moves them.", chosen.Len())
		}).Style(small)
	}).Style(s.Height(380))
}

// chatItem is a row of the chat: a day's header, or a message.
type chatItem struct {
	header bool
	day    int
	msg    message
}

func (it chatItem) key() string {
	if it.header {
		return fmt.Sprint("day ", it.day)
	}
	return fmt.Sprint(it.msg.id)
}

var (
	chatBox   = s.Of(s.Height(380), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8), s.Padding(4, 0))
	dayRow    = s.Of(s.Direction(s.Horizontal), s.Justify(s.Center), s.Padding(6, 0), s.Grow(1))
	dayPill   = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.Padding(3, 10), s.Radius(999), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	msgRow    = s.Of(s.Direction(s.Horizontal), s.Padding(3, 12), s.Grow(1))
	mineRow   = s.Of(msgRow, s.Justify(s.End))
	bubble    = s.Of(s.MaxWidth(s.Percent(72)), s.Padding(7, 12), s.Radius(14), s.Background(s.Palette.Surface))
	mine      = s.Of(bubble, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	chatInput = s.Grow(1)
	chatRows  = s.Of(s.Padding(0), s.Background(s.Transparent), s.Hover(s.Background(s.Transparent)))
)

// chatCard shows a chat: messages of every height, which the list
// measures as they show, a header before each day, and older messages
// loading above.
func (g *gallery) chatCard() {
	var start []message
	for id := range 200 {
		start = append(start, makeMessage(id))
	}
	messages := ui.NewSignalFunc(start, nil)
	draft := ui.NewSignal("")
	items := ui.NewMemoFunc(func() []chatItem {
		ms := messages.Get()
		var items []chatItem
		for i, m := range ms {
			if i == 0 || m.day() != ms[i-1].day() {
				items = append(items, chatItem{header: true, day: m.day()})
			}
			items = append(items, chatItem{day: m.day(), msg: m})
		}
		return items
	}, nil)
	card("Chat", func() {
		var list *ui.ListElement[chatItem, string]
		send := func() {
			text := strings.TrimSpace(draft.Peek())
			if text == "" {
				return
			}
			ms := messages.Peek()
			messages.Set(append(slices.Clone(ms), message{id: ms[len(ms)-1].id + 1, text: text, mine: true}))
			draft.Set("")
			list.ScrollToEnd()
		}
		ui.Row().Style(row).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("%d messages of every height; older ones load above without moving those in view.", len(messages.Get()))
			}).Style(muted, grow)
			ui.Button("Load older").OnClick(func() {
				ms := messages.Peek()
				older := make([]message, 0, 24+len(ms))
				for id := ms[0].id - 24; id < ms[0].id; id++ {
					older = append(older, makeMessage(id))
				}
				messages.Set(append(older, ms...))
			})
		})
		list = ui.List(items, chatItem.key, func(it chatItem, _ ui.ListRow) {
			if it.header {
				label := "Today"
				if it.day < 0 {
					label = time.Now().AddDate(0, 0, it.day).Format("Monday, January 2")
				}
				ui.Row().Style(dayRow).Children(func() { ui.Text(label).Style(dayPill) })
				return
			}
			m := it.msg
			if m.mine {
				ui.Row().Style(mineRow).Children(func() { ui.Text(m.text).Style(mine) })
			} else {
				ui.Row().Style(msgRow).Children(func() { ui.Text(m.text).Style(bubble) })
			}
		}).EstimatedRowHeight(40).RowStyle(chatRows).Label("Messages").Style(chatBox).
			// The chat opens at its latest message and follows the new
			// ones, gliding up to them; each day's header stays at the top
			// while its messages scroll under it.
			FollowEnd().FollowAnimation(ui.Smooth).
			Header(func(it chatItem) bool { return it.header })
		ui.Row().Style(row).Children(func() {
			ui.TextInput(draft).Placeholder("Message").OnSubmit(send).Label("Message").Style(chatInput)
			ui.Button("Send").Disabled(func() bool { return strings.TrimSpace(draft.Get()) == "" }).OnClick(send)
			ui.Button("Jump to latest").Disabled(list.AtEnd).OnClick(list.ScrollToEnd)
		})
	})
}
