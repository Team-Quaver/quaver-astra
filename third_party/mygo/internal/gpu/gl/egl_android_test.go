package gl

import "testing"

func TestAndroidWantPreserved(t *testing.T) {
	defer func(prev bool) { noPartial = prev }(noPartial)
	noPartial = false

	t.Setenv("MYGO_PARTIAL", "")
	if wantPreserved() {
		t.Fatal("wantPreserved() = true with MYGO_PARTIAL unset; expected false by default (#4426)")
	}

	t.Setenv("MYGO_PARTIAL", "0")
	if wantPreserved() {
		t.Fatal("wantPreserved() = true with MYGO_PARTIAL=0; expected false")
	}

	t.Setenv("MYGO_PARTIAL", "1")
	if !wantPreserved() {
		t.Fatal("wantPreserved() = false with MYGO_PARTIAL=1; expected true")
	}

	noPartial = true
	if wantPreserved() {
		t.Fatal("wantPreserved() = true when noPartial is set; expected false")
	}
}
