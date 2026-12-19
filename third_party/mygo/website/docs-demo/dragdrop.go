package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dragFile is a file dropped on the drag-and-drop demo, as the app read it.
type dragFile struct {
	name, size, line string
}

// dragRead reads the files of a drop: in a browser, from the paths the
// backend keeps them at, as from a disk.
func dragRead(paths []string) []dragFile {
	files := make([]dragFile, 0, len(paths))
	for _, p := range paths {
		f := dragFile{name: filepath.Base(p)}
		b, err := os.ReadFile(p)
		switch {
		case err != nil:
			f.size = err.Error()
		default:
			f.size = dragSize(len(b))
			// The first line of a text: printable, as binary files are not.
			line, _, _ := bytes.Cut(b, []byte("\n"))
			line = bytes.TrimSpace(line)
			if utf8.Valid(line) && !bytes.ContainsFunc(line, func(r rune) bool { return !unicode.IsPrint(r) && r != '\t' }) {
				f.line = string(line)
			}
		}
		files = append(files, f)
	}
	return files
}

func dragSize(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d bytes", n)
	case n < 1000*1000:
		return fmt.Sprintf("%.1f KB", float64(n)/1000)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/1000/1000)
}

var (
	dropZone = s.Of(s.Width(440), s.Height(150), s.Padding(12, 16), s.Gap(8), s.Radius(10), s.Justify(s.Center),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	dropOver  = s.Of(dropZone, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
	dropEmpty = s.Of(s.AlignSelf(s.Stretch), s.Align(s.Center), s.Gap(6), s.TextColor(s.Palette.TextMuted))
	dropName  = s.Of(s.NoWrap(true), s.MaxWidth(160))
	dropLine  = s.Of(s.NoWrap(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
)

func init() {
	demo("drag-and-drop", func() {
		files := ui.NewSignalFunc[[]dragFile](nil, nil)
		over := ui.NewSignal(false)
		ui.Column().Style(s.Dynamic(func() s.Attr {
			if over.Get() {
				return dropOver
			}
			return dropZone
		})).Label("Drop zone").OnFileDragOver(over.Set).OnFileDrop(func(paths []string) { files.Set(dragRead(paths)) }).Children(func() {
			ui.Dynamic(func() {
				fs := files.Get()
				if len(fs) == 0 {
					ui.Column().Style(dropEmpty).Children(func() {
						ui.Icon(iconFile)
						ui.Text("Drop files here")
					})
					return
				}
				for i, f := range fs {
					if i == 3 {
						ui.Text(fmt.Sprintf("and %d more", len(fs)-i)).Style(small)
						break
					}
					ui.Row().Style(row).Children(func() {
						ui.Icon(iconFile)
						ui.Text(f.name).Style(dropName)
						ui.Text(f.size).Style(small, noWrap)
						if f.line != "" {
							ui.Text("“" + f.line + "”").Style(dropLine)
						}
					})
				}
			})
		})
		status("Read with os.ReadFile from the paths of the drop")
	})
}
