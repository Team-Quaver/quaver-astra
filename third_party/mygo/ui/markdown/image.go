package markdown

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// imageEntry is an image loading or loaded, and the views waiting for it.
type imageEntry struct {
	mu      sync.Mutex
	src     ui.ImageSource
	done    bool
	waiters []func(ui.ImageSource)
}

// imageRef is an image of a paragraph of images.
type imageRef struct {
	dest, alt, title string
	pending          bool
}

// FileImages returns a LoadImage for the files of directory dir, which
// paths without a scheme are relative to: PNG, JPEG, GIF and SVG. Other
// addresses do not load.
func FileImages(dir string) func(url string) (ui.ImageSource, error) {
	return func(url string) (ui.ImageSource, error) {
		if strings.Contains(url, "://") || strings.HasPrefix(url, "data:") {
			return nil, os.ErrNotExist
		}
		path := strings.TrimPrefix(url, "file:")
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, filepath.FromSlash(path))
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(filepath.Ext(path), ".svg") {
			return ui.ParseSVG(data)
		}
		return ui.DecodeBitmap(data)
	}
}

// syncImages makes the images of a paragraph of images alone follow it.
func (st *viewState) syncImages(r *blockRow, j int) {
	in := st.doc.Inlines(j)
	var refs []imageRef
	for k := 0; k < len(in); k = in[k].Next {
		n := &in[k]
		if n.Kind == parser.Image {
			refs = append(refs, imageRef{dest: n.Dest, alt: parser.PlainText(in[k+1 : n.Next]), title: n.Title, pending: n.Pending})
		}
	}
	if r.imgs == nil {
		r.imgs = ui.NewSignalFunc(refs, slices.Equal)
		return
	}
	r.imgs.Set(refs)
}

// image returns a signal of the image at url, nil until it loaded,
// loading it the first time.
func (st *viewState) image(c *ui.Context, url string) ui.Reader[ui.ImageSource] {
	o := st.o
	if o.LoadImage == nil || url == "" {
		return ui.NewSignal[ui.ImageSource](nil)
	}
	v, loaded := o.images.LoadOrStore(url, &imageEntry{})
	e := v.(*imageEntry)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.done {
		// Loaded already: made with it, as the view is made.
		return ui.NewSignal(e.src)
	}
	out := ui.NewSignal[ui.ImageSource](nil)
	alive := true
	ui.OnCleanup(func() { alive = false })
	e.waiters = append(e.waiters, func(src ui.ImageSource) {
		c.Post(func() {
			if alive {
				out.Set(src)
			}
		})
	})
	if !loaded {
		load := o.LoadImage
		go func() {
			src, _ := load(url)
			e.mu.Lock()
			e.src, e.done = src, true
			waiters := e.waiters
			e.waiters = nil
			e.mu.Unlock()
			for _, w := range waiters {
				w(src)
			}
		}()
	}
	return out
}

// images makes a paragraph of images alone: each as large as it is, at
// most as wide as the view, its description showing until it loads.
func (st *viewState) images(c *ui.Context, r *blockRow) {
	th := &st.th
	label := l10n.In(c.Locale()).Image()
	ui.Column().Style(style.Gap(th.em(0.5)), style.Align(style.Start)).Children(func() {
		ui.For(r.imgs, func(ref imageRef) imageRef { return ref }, func(ref imageRef) {
			var src ui.Reader[ui.ImageSource]
			if !ref.pending {
				src = st.image(c, ref.dest)
			}
			ui.Show(func() bool { return src != nil && src.Get() != nil }, func() {
				s := src.Peek()
				img := ui.Image(func() ui.ImageSource { return s }).Fit(ui.Contain)
				is := style.Of(style.MaxWidth(style.Percent(100)), style.Radius(th.em(0.3)))
				if w, h := imageSize(s); w > 0 && h > 0 {
					// Narrowed to the view, it keeps its shape: its height
					// follows its width, as CSS's height: auto.
					is = style.Of(is, style.Height(style.Auto), style.AspectRatio(w/h))
				}
				img.Style(is).Label(ref.alt)
				if ref.title != "" {
					img.Tooltip(ref.title)
				}
			}, func() {
				text := ref.alt
				if text == "" {
					text = label
				}
				ui.Row().Style(style.Padding(th.em(0.5), th.em(0.75)), style.Radius(th.em(0.3)), style.Background(th.CodeBackground)).
					Role(ui.RoleImage).Label(ref.alt).Children(func() {
					ui.Text(text).Style(style.TextColor(th.Muted), style.FontSize(th.em(0.875)))
				})
			})
		})
	})
}

// imageSize returns the size of an image's picture, 0 when not known.
func imageSize(src ui.ImageSource) (w, h float32) {
	switch s := src.(type) {
	case *ui.Bitmap:
		iw, ih := s.Size()
		return float32(iw), float32(ih)
	case *ui.SVG:
		return s.Size()
	}
	return 0, 0
}
