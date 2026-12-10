//go:build windows && (amd64 || arm64)

package windows

import (
	"math"
	"unicode/utf16"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// Input methods ask for the text around the caret with WM_IME_REQUEST:
// IMR_DOCUMENTFEED to convert in context, and IMR_RECONVERTSTRING to
// convert again what was typed, whose range IMR_CONFIRMRECONVERTSTRING
// then settles. The composition that follows replaces that range.

const (
	wmImeRequest              = 0x0288
	imrReconvertString        = 0x0004
	imrConfirmReconvertString = 0x0005
	imrQueryCharPosition      = 0x0006
	imrDocumentFeed           = 0x0007
)

// imeCharPosition is IMECHARPOSITION. At and Document are in screen pixels.
type imeCharPosition struct {
	Size, CharPos uint32
	At            point
	LineHeight    uint32
	Document      rect
}

// reconvertString is RECONVERTSTRING, which the string follows in memory.
// Lengths count UTF-16 units; offsets, bytes from the string's start.
type reconvertString struct {
	Size, Version, StrLen, StrOffset, CompStrLen, CompStrOffset, TargetStrLen, TargetStrOffset uint32
}

// imeRequest answers WM_IME_REQUEST.
func (s *surface) imeRequest(wp, lp uintptr) uintptr {
	if !s.input.Active {
		return 0
	}
	if wp == imrQueryCharPosition {
		return s.imePosition((*imeCharPosition)(native(lp)))
	}
	units := utf16Units(s.input.Text)
	var context platform.TextContext
	start, end := unitOffset(s.input.Text, s.input.Start), unitOffset(s.input.Text, s.input.End)
	if c := s.input.Client; c != nil {
		context = platform.ClientTextContext(c)
		units = utf16Units(context.Text)
		start, end = context.Start, context.End
	}
	switch wp {
	case imrDocumentFeed, imrReconvertString:
		head := uint32(unsafe.Sizeof(reconvertString{}))
		size := head + uint32(len(units))*2
		if lp == 0 {
			return uintptr(size)
		}
		rs := (*reconvertString)(native(lp))
		if rs.Size < size {
			return 0
		}
		*rs = reconvertString{Size: size, StrLen: uint32(len(units)), StrOffset: head,
			CompStrLen: uint32(end - start), CompStrOffset: uint32(start) * 2,
			TargetStrLen: uint32(end - start), TargetStrOffset: uint32(start) * 2}
		copy(unsafe.Slice((*uint16)(unsafe.Add(native(lp), head)), len(units)), units)
		return uintptr(size)
	case imrConfirmReconvertString:
		rs := (*reconvertString)(native(lp))
		from := int(rs.CompStrOffset / 2)
		to := from + int(rs.CompStrLen)
		if from < 0 || to > len(units) {
			return 0
		}
		if s.input.Client != nil {
			r := context.Range(platform.TextRange{Start: from, End: to})
			s.reconvert = &[2]int{r.Start, r.End}
		} else {
			s.reconvert = &[2]int{runeOffset(units, from), runeOffset(units, to)}
		}
		return 1
	}
	return 0
}

func (s *surface) imePosition(p *imeCharPosition) uintptr {
	if p == nil || p.Size < uint32(unsafe.Sizeof(*p)) {
		return 0
	}
	bounds, ok := s.imeCharBounds(p.CharPos)
	if !ok {
		return 0
	}
	var origin point
	if ok, _, _ := procClientToScreen.Call(s.hwnd, uintptr(unsafe.Pointer(&origin))); ok == 0 {
		return 0
	}
	var client rect
	if ok, _, _ := procGetClientRect.Call(s.hwnd, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return 0
	}
	p.fill(bounds, s.dpi(), origin, client)
	return 1
}

func (s *surface) imeCharBounds(offset uint32) (platform.RectF, bool) {
	if c := s.input.Client; c != nil {
		if marked, ok := c.MarkedRange(); ok {
			at := marked.Start + min(int(offset), marked.End-marked.Start)
			if bounds, _, ok := c.BoundsForRange(platform.TextRange{Start: at, End: at}); ok {
				return bounds, true
			}
		}
	}
	return s.caret, s.caret != (platform.RectF{})
}

func (p *imeCharPosition) fill(bounds platform.RectF, dpi int, origin point, client rect) {
	at, height := imeCaretPixels(bounds, dpi)
	p.At = point{origin.X + at.X, origin.Y + at.Y}
	p.LineHeight = uint32(height)
	p.Document = rect{client.Left + origin.X, client.Top + origin.Y, client.Right + origin.X, client.Bottom + origin.Y}
}

func imeCaretPixels(caret platform.RectF, dpi int) (point, int32) {
	return point{imePixel(caret.X, dpi), imePixel(caret.Y, dpi)}, max(1, imePixel(caret.H, dpi))
}

func imePixel(dip float64, dpi int) int32 {
	return int32(math.Round(dip * float64(dpi) / 96))
}

// imeCandidateMask includes list 0 even before the IME opens a list.
func imeCandidateMask(open uint32) uint32 { return open&0xf | 1 }

// imeCursor clamps the IMM's signed LONG, whose error codes are negative.
func imeCursor(raw uintptr, length int) int { return max(0, min(int(int32(raw)), length)) }

// composed sends what an input method composed or committed, in place of
// the text it reconverts, if any.
func (s *surface) composed(ev platform.SurfaceEvent) {
	if r := s.reconvert; r != nil {
		ev.Replace, ev.From, ev.To = true, r[0], r[1]
		s.reconvert = nil
	}
	if c := s.input.Client; c != nil {
		var r *platform.TextRange
		if ev.Replace {
			rangeWanted := platform.TextRange{Start: ev.From, End: ev.To}
			r = &rangeWanted
		}
		if ev.Kind == platform.TextInput {
			s.clientComposition.Replace(c, r, ev.Text)
		} else {
			s.clientComposition.Reset()
			caret := platform.UTF16Len(string([]rune(ev.Text)[:min(ev.Caret, len([]rune(ev.Text)))]))
			c.SetMarkedText(r, ev.Text, platform.TextRange{Start: caret, End: caret})
		}
		return
	}
	s.send(ev)
}

// unitOffset returns the UTF-16 offset of rune i of s.
func unitOffset(s string, i int) int {
	n := 0
	for _, r := range s {
		if i == 0 {
			break
		}
		n += utf16.RuneLen(r)
		i--
	}
	return n
}

// runeOffset returns the rune offset of UTF-16 unit i.
func runeOffset(units []uint16, i int) int {
	return len(utf16.Decode(units[:i]))
}
