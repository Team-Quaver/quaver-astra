package style

import "testing"

func TestParseHex(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Color
		ok   bool
	}{
		{"#2563eb", RGB(0x25, 0x63, 0xeb), true},
		{"2563EB", RGB(0x25, 0x63, 0xeb), true},
		{" #00ff0080 ", Color{R: 0, G: 255, B: 0, A: 0x80, set: true}, true},
		{"#fA0", RGB(255, 0xaa, 0), true},
		{"#fa08", Color{R: 255, G: 0xaa, B: 0, A: 0x88, set: true}, true},
		{"#12345", Color{}, false},
		{"#1234567", Color{}, false},
		{"#123456789", Color{}, false},
		{"#12345g", Color{}, false},
		{"#+12345", Color{}, false},
		{"#é12", Color{}, false},
		{"", Color{}, false},
	} {
		got, err := ParseHex(tc.in)
		if got != tc.want || (err == nil) != tc.ok {
			t.Errorf("ParseHex(%q) = %v, %v; want %v, ok %v", tc.in, got, err, tc.want, tc.ok)
		}
	}
	if n := testing.AllocsPerRun(10, func() { Hex("#2563eb") }); n != 0 {
		t.Errorf("Hex allocates %v times", n)
	}
}
