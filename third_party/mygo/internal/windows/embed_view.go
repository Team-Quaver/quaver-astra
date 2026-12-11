//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"

	"github.com/egoist/mygo/internal/platform"
)

// EmbedView shows content the app gives (a COM object IDCompositionVisual
// takes: typically an IDXGISwapChain1 made with CreateSwapChainForComposition)
// under the surface as it shows a web view: a visual of the layer shows it,
// and the content's frames place it where its element shows, scaled to the
// element. The app keeps the content and draws it; closing the view takes it
// out of the window.
func (s *surface) EmbedView(view uintptr) (platform.WebView, error) {
	if view == 0 || s.w.closed {
		return nil, errors.New("no window to embed")
	}
	if err := s.ensureWebLayer(); err != nil {
		return nil, err
	}
	v := &window{b: s.w.b, h: s.w.h, opts: &platform.WindowOptions{}, host: s.w, zoom: 1, foreign: true, content: view}
	addRef(view)
	v.clipVis, v.webVis = s.layer.visual(), s.layer.visual()
	comCall(v.clipVis, dcompVisualAddVisual, v.webVis, 1, 0)
	if hr := comCall(v.webVis, dcompVisualSetContent, view); failed(hr) {
		release(v.webVis)
		release(v.clipVis)
		release(v.content)
		return nil, hresultError("IDCompositionVisual::SetContent", hr)
	}
	s.w.webViews = append(s.w.webViews, v)
	return v, nil
}
