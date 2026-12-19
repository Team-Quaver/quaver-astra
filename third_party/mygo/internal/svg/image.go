package svg

import (
	"encoding/base64"
	"strings"
)

// embeddedSVGs compiles each distinct SVG data URL once. Each image is
// a separate document. Its own image references remain unsupported.
func embeddedSVGs(root *elem, ext *extras) map[*elem]*Doc {
	const maxImageURLBytes = 4 << 20
	bytesLeft, nodesLeft := maxImageURLBytes, maxCompiledNodes
	var images map[*elem]*Doc
	var cache map[string]*Doc
	walk(root, func(e *elem) {
		if e.name != "image" {
			return
		}
		href := strings.TrimSpace(e.attrs["href"])
		d, known := cache[href]
		if !known {
			if len(href) > bytesLeft || nodesLeft <= 0 {
				return
			}
			meta, payload, ok := strings.Cut(href, ",")
			media, params, _ := strings.Cut(meta, ";")
			if !ok || !strings.EqualFold(strings.TrimSpace(media), "data:image/svg+xml") {
				return
			}
			bytesLeft -= len(href)
			d = decodeSVGImage(params, payload, ext, nodesLeft)
			if cache == nil {
				cache = make(map[string]*Doc)
			}
			cache[href] = d
			if d != nil {
				nodesLeft -= d.cost
			}
		}
		if d != nil {
			if images == nil {
				images = make(map[*elem]*Doc)
			}
			images[e] = d
		}
	})
	return images
}

func decodeSVGImage(params, payload string, ext *extras, budget int) *Doc {
	data := percentDecode(payload)
	encoding := strings.TrimSpace(params[strings.LastIndexByte(params, ';')+1:])
	if strings.EqualFold(encoding, "base64") {
		var err error
		data, err = decodeBase64(data)
		if err != nil {
			return nil
		}
	}
	root, err := parseXML(data)
	if err != nil {
		return nil
	}
	// SVGs need an intrinsic ratio for this image fitting path.
	_, hasViewBox := parseViewBox(root.attrs["viewBox"])
	w, hasWidth := absLength(root.attrs["width"])
	h, hasHeight := absLength(root.attrs["height"])
	if (hasWidth && w <= 0) || (hasHeight && h <= 0) || (!hasViewBox && !(hasWidth && hasHeight)) {
		return nil
	}
	return compileStyled(root, ext, nil, budget, true)
}

// embedImage maps the referenced document's viewBox to its intrinsic
// rectangle, then fits that rectangle within the image element.
func (c *compiler) embedImage(n *node, e *elem, st *style) bool {
	d := c.images[e]
	if d == nil || d.cost > c.budget {
		if d != nil {
			c.rep.add("<image>")
		}
		return false
	}
	root := d.root
	if c.dark && d.dark != nil {
		root = d.dark
	}
	w, wok := parseLength(e.attrs["width"], c.vw)
	h, hok := parseLength(e.attrs["height"], c.vh)
	switch {
	case wok && hok:
	case wok:
		h = w * d.h / d.w
	case hok:
		w = h * d.w / d.h
	default:
		w, h = d.w, d.h
	}
	if root == nil || w <= 0 || h <= 0 {
		return false
	}
	c.budget -= d.cost
	x, y := c.length(e, "x", c.vw, 0), c.length(e, "y", c.vh, 0)
	intrinsic := box{w: d.w, h: d.h}
	source := &node{m: viewBoxTransform(d.view, aspect{none: true}, d.w, d.h), opacity: 1, kids: []*node{root}}
	image := &node{
		m:       viewBoxTransform(intrinsic, parseAspect(e.attrs["preserveAspectRatio"]), w, h),
		opacity: 1, clip: viewportClip(d.w, d.h), kids: []*node{source}, flat: true,
	}
	viewport := &node{
		m: translate(x, y), opacity: 1, kids: []*node{image}, flat: true, single: true,
		bbox: box{w: w, h: h}, hasBox: true,
	}
	if !st.overflow {
		viewport.clip = viewportClip(w, h)
	}
	n.kids = []*node{viewport}
	return true
}

// percentDecode decodes %XX hex sequences as data URLs do, keeping a
// bare % (such as in width="100%") intact.
func percentDecode(s string) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			hi, ok1 := unhex(s[i+1])
			lo, ok2 := unhex(s[i+2])
			if ok1 && ok2 {
				out = append(out, hi<<4|lo)
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return out
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// decodeBase64 decodes a data URL's base64 payload, ignoring ASCII
// whitespace and accepting optional '=' padding.
func decodeBase64(in []byte) ([]byte, error) {
	b := make([]byte, 0, len(in))
	for _, c := range in {
		switch c {
		case ' ', '\t', '\n', '\r', '\f':
			continue
		}
		b = append(b, c)
	}
	if len(b)%4 == 0 {
		for range 2 {
			if len(b) > 0 && b[len(b)-1] == '=' {
				b = b[:len(b)-1]
			}
		}
	}
	out := make([]byte, base64.RawStdEncoding.DecodedLen(len(b)))
	n, err := base64.RawStdEncoding.Decode(out, b)
	if err != nil {
		return nil, err
	}
	return out[:n], nil
}
