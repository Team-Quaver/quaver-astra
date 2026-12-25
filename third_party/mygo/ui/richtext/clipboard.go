package richtext

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"iter"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/transfer"
)

// Format is the clipboard's format of attributed text copied from an
// Editor: its paragraphs, styles and runs as JSON, which other MyGo apps
// paste whole, as Lexical and Slate copy a format of their own first.
const Format transfer.Format = "application/x-mygo-rich-text"

// RTF is the format of Rich Text Format, which macOS apps (TextEdit,
// Notes, Pages) copy.
const RTF transfer.Format = "text/rtf"

// clipText is the JSON of the format, for paragraphs of a Text.
type clipText struct {
	// Copy names the copy within the process that made it, whose text,
	// attachments included, pastes as it was.
	Copy       string          `json:"copy,omitempty"`
	Paragraphs []clipParagraph `json:"paragraphs"`
}

type clipParagraph struct {
	Style ParagraphStyle `json:"style"`
	Runs  []clipRun      `json:"runs,omitempty"`
}

type clipRun struct {
	Text       string          `json:"text"`
	Attributes clipAttributes  `json:"attributes"`
	Attachment *clipAttachment `json:"attachment,omitempty"`
}

// clipAttributes are the Attributes of a run but its attachment, which
// clipAttachment describes.
type clipAttributes struct {
	Font          string  `json:"font,omitempty"`
	Size          float32 `json:"size,omitempty"`
	Weight        int     `json:"weight,omitempty"`
	Italic        bool    `json:"italic,omitempty"`
	Underline     bool    `json:"underline,omitempty"`
	Strikethrough bool    `json:"strikethrough,omitempty"`
	Color         string  `json:"color,omitempty"`
	Background    string  `json:"background,omitempty"`
	Code          bool    `json:"code,omitempty"`
	Link          string  `json:"link,omitempty"`
	Tag           string  `json:"tag,omitempty"`
}

type clipAttachment struct {
	Name   string  `json:"name,omitempty"`
	URL    string  `json:"url,omitempty"`
	Width  float32 `json:"width,omitempty"`
	Height float32 `json:"height,omitempty"`
}

// copies keeps the last text copied in this process, by the name its
// format carries, so that pasting it keeps its attachments. Names start
// with one random to the process, so that no other app's copy has one.
var (
	copies   sync.Map // string → Text
	copyName atomic.Uint64
	lastCopy atomic.Value // string
	process  = rand.Text()
)

// estimateClipSizes estimates the byte sizes of t's JSON and HTML encodings
// and reports whether t contains quotations or code blocks that require
// multi-paragraph lookahead when encoding HTML.
func estimateClipSizes(copyName string, t Text) (jsonEst, htmlEst int, complex bool) {
	sum := rope.Sum(t.text)
	jsonEst = 32 + len(copyName) + sum.Bytes
	htmlEst = len(`<meta charset="utf-8">`) + sum.Bytes
	seqEach(t.seq(), 0, func(_ int, p *richPara) bool {
		jsonEst += 36 + len(p.style.CodeInfo) + len(p.style.Columns) + len(p.style.ID)
		htmlEst += 16
		if p.style.Quote || p.style.CodeBlock {
			complex = true
		}
		rc := paraContentRuns(p)
		if rc > 0 {
			addAttr := func(a *Attributes) {
				jsonEst += 36 + len(a.Font) + len(a.Link) + len(a.Tag)
				htmlEst += 16
				if a.Weight != 0 {
					jsonEst += 16
				}
				if a.Italic {
					jsonEst += 16
				}
				if a.Link != "" {
					jsonEst += 16
					htmlEst += len(a.Link) + 16
				}
				if a.Attachment != nil {
					jsonEst += 64 + len(a.Attachment.Name) + len(a.Attachment.URL)
				}
			}
			if p.runs.left == nil {
				for j := range rc {
					addAttr(&p.runs.items[j].a)
				}
			} else {
				seen := 0
				seqEach(p.runs, 0, func(_ int, r *attrRun) bool {
					addAttr(&r.a)
					seen++
					return seen < rc
				})
			}
		}
		return true
	})
	return max(64, jsonEst), htmlEst, complex
}

func appendClipParagraphJSON(buf []byte, st ParagraphStyle, runs []Run, dropID bool) ([]byte, error) {
	if dropID {
		st.ID = ""
	}
	buf = append(buf, `{"style":`...)
	buf = appendParagraphStyleJSON(buf, st)
	if len(runs) > 0 {
		buf = append(buf, `,"runs":[`...)
		var err error
		for i, r := range runs {
			if i > 0 {
				buf = append(buf, ',')
			}
			buf, err = appendClipRunJSON(buf, r)
			if err != nil {
				return nil, err
			}
		}
		buf = append(buf, ']')
	}
	return append(buf, '}'), nil
}

// MarshalJSON writes t as JSON, as the clipboard's Format holds it, to
// save it: paragraphs of a style each, of runs of text and attributes.
// Attachments keep their names, URLs and sizes; images and drawings are
// the app's to save.
func (t Text) MarshalJSON() ([]byte, error) {
	jsonEst, _, _ := estimateClipSizes("", t)
	return marshalTextClipJSONSized("", t, jsonEst, false)
}

func marshalTextClipJSONSized(copyName string, t Text, capHint int, dropID bool) ([]byte, error) {
	buf := make([]byte, 0, max(64, capHint))
	buf = append(buf, '{')
	if copyName != "" {
		buf = append(buf, `"copy":`...)
		buf = appendJSONString(buf, copyName, false)
		buf = append(buf, ',')
	}
	buf = append(buf, `"paragraphs":[`...)
	var cur seqCursor[richPara]
	cur.init(t.seq(), 0)
	var runsBuf [16]Run
	var err error
	rope.TextOf(t.text).EachLine(0, t.ParagraphCount(), func(idx int, _ int, line string) bool {
		p := cur.next()
		if p == nil {
			return false
		}
		if idx > 0 {
			buf = append(buf, ',')
		}
		var runs []Run
		if p.n > 0 && len(line) > 0 {
			runs = appendParaRuns(runsBuf[:0], p, line)
		}
		buf, err = appendClipParagraphJSON(buf, p.style, runs, dropID)
		return err == nil
	})
	if err != nil {
		return nil, err
	}
	return append(buf, "]}"...), nil
}

// UnmarshalJSON reads what MarshalJSON wrote.
func (t *Text) UnmarshalJSON(b []byte) error {
	var c clipText
	if err := json.Unmarshal(b, &c); err != nil {
		return err
	}
	*t = c.text()
	return nil
}

// marshalClipJSON writes paragraphs directly in the JSON wire format of
// clipText without allocating intermediate clip structs or invoking
// reflection-based json.Marshal.
func marshalClipJSON(copyName string, paras iter.Seq2[int, Paragraph], n int, dropID bool) ([]byte, error) {
	buf := make([]byte, 0, max(64, n*96))
	buf = append(buf, '{')
	if copyName != "" {
		buf = append(buf, `"copy":`...)
		buf = appendJSONString(buf, copyName, false)
		buf = append(buf, ',')
	}
	buf = append(buf, `"paragraphs":[`...)
	firstPara := true
	var err error
	for _, p := range paras {
		if !firstPara {
			buf = append(buf, ',')
		}
		firstPara = false
		buf, err = appendClipParagraphJSON(buf, p.Style, p.Runs, dropID)
		if err != nil {
			return nil, err
		}
	}
	return append(buf, "]}"...), nil
}

func appendParagraphStyleJSON(buf []byte, s ParagraphStyle) []byte {
	buf = append(buf, '{')
	sep := false
	if s.Heading != 0 {
		buf = append(buf, `"heading":`...)
		buf = strconv.AppendInt(buf, int64(s.Heading), 10)
		sep = true
	}
	if s.List != 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"list":`...)
		buf = strconv.AppendUint(buf, uint64(s.List), 10)
		sep = true
	}
	if s.Checked {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"checked":true`...)
		sep = true
	}
	if s.Indent != 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"indent":`...)
		buf = strconv.AppendInt(buf, int64(s.Indent), 10)
		sep = true
	}
	if s.Align != 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"align":`...)
		buf = strconv.AppendUint(buf, uint64(s.Align), 10)
		sep = true
	}
	if s.Quote {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"quote":true`...)
		sep = true
	}
	if s.QuoteDepth != 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"quoteDepth":`...)
		buf = strconv.AppendInt(buf, int64(s.QuoteDepth), 10)
		sep = true
	}
	if s.CodeBlock {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"codeBlock":true`...)
		sep = true
	}
	if s.CodeInfo != "" {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"codeInfo":`...)
		buf = appendJSONString(buf, s.CodeInfo, false)
		sep = true
	}
	if s.Row != 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"row":`...)
		buf = strconv.AppendUint(buf, uint64(s.Row), 10)
		sep = true
	}
	if s.Columns != "" {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"columns":`...)
		buf = appendJSONString(buf, s.Columns, false)
		sep = true
	}
	if s.ID != "" {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"id":`...)
		buf = appendJSONString(buf, s.ID, false)
	}
	return append(buf, '}')
}

func appendClipRunJSON(buf []byte, r Run) ([]byte, error) {
	buf = append(buf, `{"text":`...)
	buf = appendJSONString(buf, r.Text, true)
	buf = append(buf, `,"attributes":{`...)
	a := r.Attributes
	sep := false
	if a.Font != "" {
		buf = append(buf, `"font":`...)
		buf = appendJSONString(buf, a.Font, false)
		sep = true
	}
	if a.Size != 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"size":`...)
		var err error
		buf, err = appendJSONFloat32(buf, a.Size)
		if err != nil {
			return nil, err
		}
		sep = true
	}
	if a.Weight != 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"weight":`...)
		buf = strconv.AppendInt(buf, int64(a.Weight), 10)
		sep = true
	}
	if a.Italic {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"italic":true`...)
		sep = true
	}
	if a.Underline {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"underline":true`...)
		sep = true
	}
	if a.Strikethrough {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"strikethrough":true`...)
		sep = true
	}
	if a.Color.A > 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"color":"`...)
		buf = appendCSSColor(buf, a.Color)
		buf = append(buf, '"')
		sep = true
	}
	if a.Background.A > 0 {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"background":"`...)
		buf = appendCSSColor(buf, a.Background)
		buf = append(buf, '"')
		sep = true
	}
	if a.Code {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"code":true`...)
		sep = true
	}
	if a.Link != "" {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"link":`...)
		buf = appendJSONString(buf, a.Link, false)
		sep = true
	}
	if a.Tag != "" {
		if sep {
			buf = append(buf, ',')
		}
		buf = append(buf, `"tag":`...)
		buf = appendJSONString(buf, a.Tag, false)
	}
	buf = append(buf, '}')
	if at := a.Attachment; at != nil {
		w, h := at.size()
		buf = append(buf, `,"attachment":{`...)
		asep := false
		if at.Name != "" {
			buf = append(buf, `"name":`...)
			buf = appendJSONString(buf, at.Name, false)
			asep = true
		}
		if at.URL != "" {
			if asep {
				buf = append(buf, ',')
			}
			buf = append(buf, `"url":`...)
			buf = appendJSONString(buf, at.URL, false)
			asep = true
		}
		if w != 0 {
			if asep {
				buf = append(buf, ',')
			}
			buf = append(buf, `"width":`...)
			var err error
			buf, err = appendJSONFloat32(buf, w)
			if err != nil {
				return nil, err
			}
			asep = true
		}
		if h != 0 {
			if asep {
				buf = append(buf, ',')
			}
			buf = append(buf, `"height":`...)
			var err error
			buf, err = appendJSONFloat32(buf, h)
			if err != nil {
				return nil, err
			}
		}
		buf = append(buf, '}')
	}
	return append(buf, '}'), nil
}

var errUnsupportedFloat = errors.New("richtext: unsupported float value in JSON")

func appendJSONFloat32(buf []byte, v float32) ([]byte, error) {
	f := float64(v)
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, errUnsupportedFloat
	}
	abs := float32(math.Abs(f))
	fmtByte := byte('f')
	if abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		fmtByte = 'e'
	}
	start := len(buf)
	buf = strconv.AppendFloat(buf, f, fmtByte, -1, 32)
	if fmtByte == 'e' {
		// Match encoding/json: drop the leading zero in 2-digit exponents (e-07 -> e-7).
		if n := len(buf); n-start >= 4 && buf[n-4] == 'e' && (buf[n-3] == '+' || buf[n-3] == '-') && buf[n-2] == '0' {
			buf[n-2] = buf[n-1]
			buf = buf[:n-1]
		}
	}
	return buf, nil
}

// jsonSpecial marks ASCII bytes that require escaping in HTML-safe JSON strings.
var jsonSpecial = [128]bool{
	0x00: true, 0x01: true, 0x02: true, 0x03: true, 0x04: true, 0x05: true, 0x06: true, 0x07: true,
	0x08: true, 0x09: true, 0x0a: true, 0x0b: true, 0x0c: true, 0x0d: true, 0x0e: true, 0x0f: true,
	0x10: true, 0x11: true, 0x12: true, 0x13: true, 0x14: true, 0x15: true, 0x16: true, 0x17: true,
	0x18: true, 0x19: true, 0x1a: true, 0x1b: true, 0x1c: true, 0x1d: true, 0x1e: true, 0x1f: true,
	'"': true, '&': true, '<': true, '>': true, '\\': true,
}

// appendJSONString appends s as a JSON string matching encoding/json's
// escaping (including HTML-safe <, >, & and U+2028/U+2029). When
// lineSepToLF is true, U+2028 (LineSeparator) is written as \n.
func appendJSONString(buf []byte, s string, lineSepToLF bool) []byte {
	const hex = "0123456789abcdef"
	buf = append(buf, '"')
	start := 0
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if !jsonSpecial[b] {
				i++
				continue
			}
			buf = append(buf, s[start:i]...)
			switch b {
			case '\\', '"':
				buf = append(buf, '\\', b)
			case '\b':
				buf = append(buf, '\\', 'b')
			case '\f':
				buf = append(buf, '\\', 'f')
			case '\n':
				buf = append(buf, '\\', 'n')
			case '\r':
				buf = append(buf, '\\', 'r')
			case '\t':
				buf = append(buf, '\\', 't')
			default:
				buf = append(buf, '\\', 'u', '0', '0', hex[b>>4], hex[b&0xF])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			buf = append(buf, s[start:i]...)
			buf = append(buf, "\uFFFD"...)
			i++
			start = i
			continue
		}
		if r == LineSeparator {
			buf = append(buf, s[start:i]...)
			if lineSepToLF {
				buf = append(buf, '\\', 'n')
			} else {
				buf = append(buf, `\u2028`...)
			}
			i += size
			start = i
			continue
		}
		if r == '\u2029' {
			buf = append(buf, s[start:i]...)
			buf = append(buf, `\u2029`...)
			i += size
			start = i
			continue
		}
		i += size
	}
	buf = append(buf, s[start:]...)
	return append(buf, '"')
}

// decodeClip returns the text of the clipboard's format.
func decodeClip(b []byte) (Text, bool) {
	var c clipText
	if json.Unmarshal(b, &c) != nil {
		return Text{}, false
	}
	if c.Copy != "" {
		if t, ok := copies.Load(c.Copy); ok {
			return t.(Text), true
		}
	}
	if len(c.Paragraphs) == 0 {
		return Text{}, false
	}
	return c.text(), true
}

// text returns the text of the JSON form.
func (c clipText) text() Text {
	var paras []Paragraph
	for _, cp := range c.Paragraphs {
		p := Paragraph{Style: cp.Style}
		for _, cr := range cp.Runs {
			a := Attributes{
				Font: cr.Attributes.Font, Size: cr.Attributes.Size, Weight: cr.Attributes.Weight, Italic: cr.Attributes.Italic,
				Underline: cr.Attributes.Underline, Strikethrough: cr.Attributes.Strikethrough, Code: cr.Attributes.Code,
				Link: safeLink(cr.Attributes.Link), Tag: cr.Attributes.Tag,
			}
			a.Color, _ = parseCSSColor(cr.Attributes.Color)
			a.Background, _ = parseCSSColor(cr.Attributes.Background)
			if at := cr.Attachment; at != nil {
				a.Attachment = &Attachment{Name: at.Name, URL: at.URL, Width: side(at.Width), Height: side(at.Height)}
			}
			p.Runs = append(p.Runs, Run{Text: lineBreaks(cr.Text), Attributes: a})
		}
		paras = append(paras, p)
	}
	if len(paras) == 0 {
		return Text{}
	}
	return TextOf(paras...)
}

const (
	objReplUTF8 = string(ObjectReplacement) // EF BF BC
	lineSepUTF8 = string(LineSeparator)     // E2 80 A8
)

// PlainText returns t as plain text, its attachments left out.
func (t Text) PlainText() string {
	sum := rope.Sum(t.text)
	if sum.Bytes == 0 {
		return ""
	}
	if sum.Bytes == sum.Runes {
		return rope.TextOf(t.text).String()
	}
	var b strings.Builder
	b.Grow(sum.Bytes)
	rope.Chunks(t.text, 0, sum.Bytes, func(chunk string) bool {
		writePlainChunk(&b, chunk)
		return true
	})
	return b.String()
}

func (t Text) plainTextBytes() []byte {
	sum := rope.Sum(t.text)
	if sum.Bytes == 0 {
		return nil
	}
	buf := make([]byte, 0, sum.Bytes)
	if sum.Bytes == sum.Runes {
		rope.Chunks(t.text, 0, sum.Bytes, func(chunk string) bool {
			buf = append(buf, chunk...)
			return true
		})
		return buf
	}
	rope.Chunks(t.text, 0, sum.Bytes, func(chunk string) bool {
		buf = appendPlainChunk(buf, chunk)
		return true
	})
	return buf
}

func writePlainChunk(b *strings.Builder, s string) {
	hasObj := strings.Contains(s, objReplUTF8)
	hasSep := strings.Contains(s, lineSepUTF8)
	if !hasObj && !hasSep {
		b.WriteString(s)
		return
	}
	// U+FFFC is EF BF BC; U+2028 is E2 80 A8.
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if hasObj && c == 0xef && i+2 < len(s) && s[i+1] == 0xbf && s[i+2] == 0xbc {
			b.WriteString(s[start:i])
			i += 2
			start = i + 1
		} else if hasSep && c == 0xe2 && i+2 < len(s) && s[i+1] == 0x80 && s[i+2] == 0xa8 {
			b.WriteString(s[start:i])
			b.WriteByte('\n')
			i += 2
			start = i + 1
		}
	}
	b.WriteString(s[start:])
}

func appendPlainChunk(buf []byte, s string) []byte {
	hasObj := strings.Contains(s, objReplUTF8)
	hasSep := strings.Contains(s, lineSepUTF8)
	if !hasObj && !hasSep {
		return append(buf, s...)
	}
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if hasObj && c == 0xef && i+2 < len(s) && s[i+1] == 0xbf && s[i+2] == 0xbc {
			buf = append(buf, s[start:i]...)
			i += 2
			start = i + 1
		} else if hasSep && c == 0xe2 && i+2 < len(s) && s[i+1] == 0x80 && s[i+2] == 0xa8 {
			buf = append(buf, s[start:i]...)
			buf = append(buf, '\n')
			i += 2
			start = i + 1
		}
	}
	return append(buf, s[start:]...)
}

// newlines writes the line breaks within paragraphs (LineSeparator) of s
// as newlines.
func newlines(s string) string {
	return strings.ReplaceAll(s, string(LineSeparator), "\n")
}

var lineBreaksReplacer = strings.NewReplacer(
	"\r\n", string(LineSeparator),
	"\r", string(LineSeparator),
	"\n", string(LineSeparator),
)

// lineBreaks reads the newlines of a run of the clipboard's JSON as the
// line breaks within its paragraph (LineSeparator).
func lineBreaks(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return lineBreaksReplacer.Replace(s)
}

// registerCopy stores t in copies under a fresh process-unique name and
// removes the previous copy from this process.
func registerCopy(t Text) string {
	name := process + "-" + strconv.FormatUint(copyName.Add(1), 36)
	if old, ok := lastCopy.Load().(string); ok {
		copies.Delete(old)
	}
	copies.Store(name, t)
	lastCopy.Store(name)
	return name
}

// clipboardData returns t as the clipboard takes it: in the format of
// the editor, as HTML and as plain text.
func clipboardData(t Text) transfer.Data {
	name := registerCopy(t)
	jsonEst, htmlEst, complex := estimateClipSizes(name, t)
	if complex {
		clipJSON, _ := marshalTextClipJSONSized(name, t, jsonEst, true)
		return transfer.New(transfer.NewItem(
			transfer.Bytes(Format, clipJSON),
			transfer.Bytes(transfer.HTML, paragraphsHTMLBytesSized(t.collectParagraphs(), htmlEst)),
			transfer.Bytes(transfer.Text, t.plainTextBytes()),
		))
	}
	// Stream JSON, HTML and plain text in a single pass over the rope so no
	// intermediate []Paragraph/[]Run is allocated and cross-leaf lines are
	// assembled at most once.
	sum := rope.Sum(t.text)
	jsonBuf := make([]byte, 0, jsonEst)
	jsonBuf = append(jsonBuf, `{"copy":`...)
	jsonBuf = appendJSONString(jsonBuf, name, false)
	jsonBuf = append(jsonBuf, `,"paragraphs":[`...)
	var htmlEnc simpleHTMLEncoder
	htmlEnc.init(htmlEst)
	var plainBuf []byte
	ascii := sum.Bytes == sum.Runes
	if sum.Bytes > 0 {
		plainBuf = make([]byte, 0, sum.Bytes)
	}
	var cur seqCursor[richPara]
	cur.init(t.seq(), 0)
	var runsBuf [16]Run
	var jsonErr error
	rope.TextOf(t.text).EachLine(0, t.ParagraphCount(), func(idx int, _ int, line string) bool {
		p := cur.next()
		if p == nil {
			return false
		}
		var runs []Run
		if p.n > 0 && len(line) > 0 {
			runs = appendParaRuns(runsBuf[:0], p, line)
		}
		if jsonErr == nil {
			if idx > 0 {
				jsonBuf = append(jsonBuf, ',')
			}
			jsonBuf, jsonErr = appendClipParagraphJSON(jsonBuf, p.style, runs, true)
		}
		htmlEnc.writePara(p.style, runs)
		if sum.Bytes > 0 {
			if idx > 0 {
				plainBuf = append(plainBuf, '\n')
			}
			if ascii {
				plainBuf = append(plainBuf, line...)
			} else {
				plainBuf = appendPlainChunk(plainBuf, line)
			}
		}
		return true
	})
	if jsonErr != nil {
		jsonBuf = nil
	} else {
		jsonBuf = append(jsonBuf, "]}"...)
	}
	return transfer.New(transfer.NewItem(
		transfer.Bytes(Format, jsonBuf),
		transfer.Bytes(transfer.HTML, htmlEnc.finish()),
		transfer.Bytes(transfer.Text, plainBuf),
	))
}
