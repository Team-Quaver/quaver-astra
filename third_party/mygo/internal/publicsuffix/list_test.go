package publicsuffix

import (
	"testing"

	xnet "golang.org/x/net/publicsuffix"
)

// TestMatchesXNet checks that the copy agrees with the x/net that go.mod
// requires, which an update of x/net may change: copy it again then.
func TestMatchesXNet(t *testing.T) {
	if got, want := version, xnet.List.String(); got != want {
		t.Fatalf("the list is %s, x/net's is %s: copy x/net's publicsuffix again", got, want)
	}
	for _, host := range []string{
		"", ".", "com", "example.com", "www.example.com", "a.b.example.co.uk",
		"books.amazon.co.uk", "foo.github.io", "github.io", "x.s3.amazonaws.com",
		"localhost", "127.0.0.1", "[::1]", "xn--85x722f.xn--55qx5d.cn",
		"a.b.c.kawasaki.jp", "city.kawasaki.jp", "example.test", "example.",
		"EXAMPLE.COM", "foo.blogspot.com", "a.b.c.d.e.f.g.example.org",
	} {
		ps, icann := PublicSuffix(host)
		wps, wicann := xnet.PublicSuffix(host)
		if ps != wps || icann != wicann {
			t.Errorf("PublicSuffix(%q) = %q, %v; x/net: %q, %v", host, ps, icann, wps, wicann)
		}
		d, err := EffectiveTLDPlusOne(host)
		wd, werr := xnet.EffectiveTLDPlusOne(host)
		if d != wd || (err == nil) != (werr == nil) {
			t.Errorf("EffectiveTLDPlusOne(%q) = %q, %v; x/net: %q, %v", host, d, err, wd, werr)
		}
	}
}
