package appui

import (
	"net/url"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	searchHintDelay = 180 * time.Millisecond
	searchHintLimit = 8
)

// searchHintState 是搜索框的补全建议。输入停顿一小会儿才请求，避免每个
// 按键都打一次上游；seq 让晚到的旧响应失效。
type searchHintState struct {
	kw      string
	items   []string
	seq     uint64
	loading bool
	done    bool
	due     time.Time
	active  int // 当前高亮项，-1 表示没有
}

func (a *App) syncSearchHints() {
	c := ui.Current()
	h := &a.searchHint
	kw := strings.TrimSpace(a.searchDraft.Get())
	if kw != h.kw {
		h.kw = kw
		h.items = nil
		h.loading = false
		h.done = false
		h.due = time.Time{}
		h.active = -1
		h.seq++
	}
	if kw == "" || h.loading || h.done {
		return
	}
	if h.due.IsZero() {
		h.due = c.Now().Add(searchHintDelay)
		// TODO(mygo 1.0): c.After(d, a.invalidate) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(searchHintDelay, a.invalidate)
		return
	}
	if c.Now().Before(h.due) {
		return
	}
	h.due = time.Time{}
	a.fetchSearchHints(kw)
}

func (a *App) fetchSearchHints(kw string) {
	h := &a.searchHint
	h.seq++
	seq := h.seq
	if a.API == nil {
		h.done = true
		return
	}
	h.loading = true
	go func() {
		var items []string
		var err error
		a.withAPILimit(func() { items, err = a.API.SearchComplete(kw) })
		a.update(func() {
			if seq != h.seq || h.kw != kw {
				return
			}
			h.loading = false
			h.done = true
			if err == nil {
				h.items = items
			}
			a.clampSearchHint()
		})
	}()
}

func (a *App) clampSearchHint() {
	h := &a.searchHint
	n := min(len(h.items), searchHintLimit)
	if h.active >= n {
		h.active = n - 1
	}
}

// visibleSearchHints 只返回与当前输入匹配的那一组建议，并把高亮收进
// 可见范围。输入框里的文字先于响应变化，旧建议不能挂在新关键词下面。
func (a *App) visibleSearchHints() []string {
	h := &a.searchHint
	if h.kw != strings.TrimSpace(a.searchDraft.Get()) {
		return nil
	}
	n := min(len(h.items), searchHintLimit)
	a.clampSearchHint()
	return h.items[:n]
}

// searchHintInput 处理输入框里的上下键与回车：上下移动建议高亮，回车搜索
// 高亮项，没有高亮时搜索输入框原文。
func (a *App) searchHintInput(sf *ui.TextInputElement, items []string) {
	n := len(items)
	sf.OnKey(func(ev ui.KeyEvent) bool {
		switch {
		case ev.Key == ui.KeyDown && n > 0:
			if a.searchHint.active < 0 {
				a.searchHint.active = 0
			} else {
				a.searchHint.active = min(a.searchHint.active+1, n-1)
			}
			a.invalidate()
			return true
		case ev.Key == ui.KeyUp && n > 0:
			if a.searchHint.active < 0 {
				a.searchHint.active = n - 1
			} else {
				a.searchHint.active = max(a.searchHint.active-1, 0)
			}
			a.invalidate()
			return true
		}
		return false
	})
	sf.OnSubmit(func() {
		kw := strings.TrimSpace(a.searchDraft.Get())
		if a.searchHint.active >= 0 && a.searchHint.active < n {
			kw = items[a.searchHint.active]
		}
		a.openSearch(kw)
	})
}

func (a *App) openSearch(raw string) {
	kw := strings.TrimSpace(raw)
	if kw == "" {
		return
	}
	a.searchDraft.Set(kw)
	a.searchOpen.Set(false)
	a.npOpen.Set(false)
	a.searchHint.active = -1
	a.Router.Push("/search?kw=" + url.QueryEscape(kw))
}

// searchHintList 在当前输入框下方列出一组建议。
func (a *App) searchHintList(items []string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(1), s.Padding(6, 0, 0, 0)).Children(func() {
		for i, hint := range items {
			active := i == a.searchHint.active
			row := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(32), s.Padding(2, 8), s.Radius(7), s.Align(s.Center), s.Justify(s.Start), s.Gap(8))
			row.Children(func() {
				col := s.Palette.TextMuted
				if active {
					col = s.Palette.Accent
				}
				ui.Icon(Icons["search"]).Style(s.FontSize(fz(12.5)), s.TextColor(col))
				ui.Text(hint).Style(s.FontSize(fz(13)), s.TextColor(col), s.SingleLine(true), s.Ellipsis("…"))
			})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case active:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(s.Background(s.Palette.Accent.Alpha(0.13)))
			case false:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Style(s.Background(s.Palette.SurfaceHover))
			}
			row.OnClick(func() {
				a.openSearch(hint)
			})
		}
	})
}
