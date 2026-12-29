//go:build windows && (amd64 || arm64)

package windows

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// TestCopyUTF16 checks NUL termination and truncation of fixed-size Win32
// UTF-16 buffers, ensuring truncation never leaves an unpaired surrogate.
func TestCopyUTF16(t *testing.T) {
	assertUTF16Z := func(t *testing.T, label string, dst []uint16, want string) {
		t.Helper()
		nul := -1
		for i, u := range dst {
			if u == 0 {
				nul = i
				break
			}
		}
		if nul < 0 {
			t.Fatalf("%s: missing NUL terminator in %v", label, dst)
		}
		units := dst[:nul]
		for i := 0; i < len(units); i++ {
			u := units[i]
			switch {
			case u >= 0xD800 && u <= 0xDBFF:
				if i+1 >= len(units) || units[i+1] < 0xDC00 || units[i+1] > 0xDFFF {
					t.Fatalf("%s: unpaired high surrogate %#04x at index %d", label, u, i)
				}
				i++
			case u >= 0xDC00 && u <= 0xDFFF:
				t.Fatalf("%s: unpaired low surrogate %#04x at index %d", label, u, i)
			}
		}
		got := string(utf16.Decode(units))
		if strings.ContainsRune(got, '\uFFFD') {
			t.Fatalf("%s: decoded string contains U+FFFD: %q", label, got)
		}
		if got != want {
			t.Fatalf("%s: got %q (%d units), want %q", label, got, len(units), want)
		}
	}

	runCase := func(t *testing.T, label string, size int, in, want string) {
		t.Helper()
		dst := make([]uint16, size)
		for i := range dst {
			dst[i] = 0xFFFF // prove copyUTF16 writes its own NUL terminator
		}
		copyUTF16(dst, in)
		assertUTF16Z(t, label, dst, want)
	}

	// Zero-length destination must not panic.
	copyUTF16(nil, "😀")
	copyUTF16([]uint16{}, "😀")

	// Tiny edge capacities: 1, 2, 3.
	for _, tc := range []struct {
		name string
		size int
		in   string
		want string
	}{
		{"cap=1 empty", 1, "", ""},
		{"cap=1 ascii", 1, "a", ""},
		{"cap=1 emoji", 1, "😀", ""},
		{"cap=2 empty", 2, "", ""},
		{"cap=2 ascii exact", 2, "a", "a"},
		{"cap=2 ascii over", 2, "ab", "a"},
		{"cap=2 cjk exact", 2, "中", "中"},
		{"cap=2 cjk over", 2, "中文", "中"},
		{"cap=2 emoji straddle", 2, "😀", ""},
		{"cap=2 emoji straddle with tail", 2, "😀a", ""},
		{"cap=3 emoji exact", 3, "😀", "😀"},
		{"cap=3 emoji exact with tail", 3, "😀a", "😀"},
		{"cap=3 emoji straddle", 3, "a😀", "a"},
	} {
		runCase(t, tc.name, tc.size, tc.in, tc.want)
	}

	// All three NOTIFYICONDATAW fixed-size string buffers: 64, 128, 256.
	var d notifyIconData
	for _, buf := range []struct {
		name string
		size int
	}{
		{"InfoTitle(64)", len(d.InfoTitle)},
		{"Tip(128)", len(d.Tip)},
		{"Info(256)", len(d.Info)},
	} {
		limit := buf.size - 1
		runCase(t, buf.name+"/empty", buf.size, "", "")
		runCase(t, buf.name+"/ascii-short", buf.size, "hello", "hello")
		runCase(t, buf.name+"/ascii-exact", buf.size, strings.Repeat("a", limit), strings.Repeat("a", limit))
		runCase(t, buf.name+"/ascii-over", buf.size, strings.Repeat("a", limit+10), strings.Repeat("a", limit))

		runCase(t, buf.name+"/cjk-short", buf.size, "中文通知", "中文通知")
		runCase(t, buf.name+"/cjk-exact", buf.size, strings.Repeat("中", limit), strings.Repeat("中", limit))
		runCase(t, buf.name+"/cjk-over", buf.size, strings.Repeat("中", limit+5), strings.Repeat("中", limit))

		// Emoji (2 UTF-16 units) fitting right up to cap-1 must not be dropped.
		exactEmoji := strings.Repeat("a", limit-2) + "😀"
		runCase(t, buf.name+"/emoji-exact", buf.size, exactEmoji, exactEmoji)
		runCase(t, buf.name+"/emoji-exact-tail", buf.size, exactEmoji+"z", exactEmoji)

		// Emoji straddling cap-1 must be dropped whole, leaving no high surrogate.
		prefix := strings.Repeat("a", limit-1)
		runCase(t, buf.name+"/emoji-straddle", buf.size, prefix+"😀", prefix)
		runCase(t, buf.name+"/emoji-straddle-tail", buf.size, prefix+"😀z", prefix)
		runCase(t, buf.name+"/emoji-repeat", buf.size, strings.Repeat("😀", buf.size), strings.Repeat("😀", limit/2))

		// Boundary values of the high-surrogate range (0xD800, 0xDBFF) and adjacent BMP runes.
		runCase(t, buf.name+"/u10000-straddle", buf.size, prefix+"\U00010000", prefix)
		runCase(t, buf.name+"/u10ffff-straddle", buf.size, prefix+"\U00010FFFF", prefix)
		runCase(t, buf.name+"/ud7ff-truncated-after", buf.size, prefix+"\uD7FFz", prefix+"\uD7FF")
		runCase(t, buf.name+"/ue000-truncated-after", buf.size, prefix+"\uE000z", prefix+"\uE000")
	}

	// Verify tray.data applies surrogate-safe truncation to NOTIFYICONDATAW.Tip.
	tipPrefix := strings.Repeat("a", len(d.Tip)-2)
	nd := (&tray{b: &Backend{}, tip: tipPrefix + "😀"}).data(0)
	assertUTF16Z(t, "tray.data.Tip", nd.Tip[:], tipPrefix)
}
