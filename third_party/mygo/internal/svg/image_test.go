package svg

import (
	"encoding/base64"
	"image"
	"image/color"
	"net/url"
	"slices"
	"testing"
)

func TestEmbeddedSVGImageFitsViewport(t *testing.T) {
	const logo = `<svg viewBox="10 20 8 4"><rect x="10" y="20" width="8" height="4" fill="blue"/></svg>`
	href := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(logo))
	for _, tc := range []struct {
		aspect    string
		want      float64
		topOpaque bool
	}{
		{"xMidYMid meet", 72, false},
		{"xMidYMid slice", 144, true},
		{"none", 144, true},
	} {
		t.Run(tc.aspect, func(t *testing.T) {
			src := `<svg viewBox="0 0 24 20"><image x="4" y="3" width="12" height="12" preserveAspectRatio="` + tc.aspect + `" href="` + href + `"/></svg>`
			d, err := Parse([]byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if missing := d.Unsupported(); len(missing) != 0 {
				t.Fatalf("a supported image reports %v", missing)
			}
			img := image.NewRGBA(image.Rect(0, 0, 24, 20))
			d.Draw(img, Options{})
			if got := alphaSum(img); got != tc.want {
				t.Errorf("painted %g pixels, want %g", got, tc.want)
			}
			if got := at(img, 8, 8); got != (color.RGBA{B: 255, A: 255}) {
				t.Errorf("logo pixel = %v, want blue", got)
			}
			if top := at(img, 4, 3); (top.A == 255) != tc.topOpaque || at(img, 3, 8).A != 0 || at(img, 16, 8).A != 0 {
				t.Errorf("image edges incorrect, top pixel = %v", top)
			}
		})
	}
}

func TestEmbeddedSVGImageStyleIsolation(t *testing.T) {
	const logo = `<svg width="8" height="4" viewBox="0 0 4 4">
		<style>.dot { color: initial; } @media(prefers-color-scheme: dark) {.dot {color: yellow;}}</style>
		<rect class="dot" width="4" height="4" fill="currentColor"/>
	</svg>`
	href := "data:image/svg+xml;charset=utf-8," + url.PathEscape(logo)
	src := `<svg xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 12 12" color="red">
		<style>.dot {fill: blue;}</style>
		<image x="2" y="1" width="8" height="8" xlink:href="` + href + `"/>
	</svg>`
	d, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if !d.UsesColorScheme() || d.UsesCurrentColor() {
		t.Fatalf("UsesColorScheme = %v, UsesCurrentColor = %v", d.UsesColorScheme(), d.UsesCurrentColor())
	}
	for _, dark := range []bool{false, true} {
		img := image.NewRGBA(image.Rect(0, 0, 12, 12))
		d.Draw(img, Options{Current: red, Dark: dark})
		want := color.RGBA{A: 255}
		if dark {
			want.R, want.G = 255, 255
		}
		// Explicit intrinsic dimensions determine the aspect ratio.
		if got := img.RGBAAt(2, 3); got != want || alphaSum(img) != 32 {
			t.Errorf("dark=%v: left pixel = %v and coverage = %g, want %v and 32", dark, got, alphaSum(img), want)
		}
	}
}

func TestEmbeddedSVGImageUnsupported(t *testing.T) {
	for _, href := range []string{
		"https://example.com/logo.svg",
		"data:image/png;base64,AAAA",
		"data:image/svg+xml;base64,invalid!",
		"data:image/svg+xml,%3Csvg%2F%3E",
	} {
		src := `<svg viewBox="0 0 10 10"><image width="10" height="10" href="` + href + `"/></svg>`
		d, err := Parse([]byte(src))
		if err != nil {
			t.Fatalf("%q: Parse: %v", href, err)
		}
		if missing := d.Unsupported(); !slices.Equal(missing, []string{"<image>"}) {
			t.Errorf("%q: unsupported = %v, want <image>", href, missing)
		}
	}
	const logo = `<svg viewBox="0 0 1 1"><rect width="1" height="1"/></svg>`
	src := `<svg viewBox="0 0 10 10"><image width="10" height="10" href="data:image/svg+xml,` + url.PathEscape(logo) + `"/></svg>`
	d, err := ParseBasic([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	d.Draw(img, Options{})
	if missing := d.Unsupported(); !slices.Equal(missing, []string{"<image>"}) || alphaSum(img) != 0 {
		t.Errorf("ParseBasic reports %v and paints %g pixels", missing, alphaSum(img))
	}
}

func TestEmbeddedSVGImageDataURLVariants(t *testing.T) {
	// Bare '%' (as in width="100%") survives percent-decoding in utf8 data URLs.
	const pctLogo = `&lt;svg viewBox="0 0 4 4"&gt;&lt;rect width="100%" height="100%" fill="blue"/&gt;&lt;/svg&gt;`
	// Whitespace in params/payload and missing '=' padding in base64 data URLs.
	const b64Logo = `<svg viewBox="0 0 4 4"><rect width="4" height="4" fill="blue"/></svg>`
	rawB64 := base64.RawStdEncoding.EncodeToString([]byte(b64Logo))
	spacedB64 := rawB64[:8] + " \n\t" + rawB64[8:]

	for name, href := range map[string]string{
		"unescaped percent": "data:image/svg+xml;utf8," + pctLogo,
		"forgiving base64":  "data:image/svg+xml ; charset=utf-8 ; base64, " + spacedB64,
	} {
		t.Run(name, func(t *testing.T) {
			src := `<svg viewBox="0 0 8 8"><image width="8" height="8" href='` + href + `'/></svg>`
			d, err := Parse([]byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if missing := d.Unsupported(); len(missing) != 0 {
				t.Fatalf("unsupported = %v", missing)
			}
			img := image.NewRGBA(image.Rect(0, 0, 8, 8))
			d.Draw(img, Options{})
			if got := at(img, 4, 4); got != (color.RGBA{B: 255, A: 255}) || alphaSum(img) != 64 {
				t.Errorf("center = %v, coverage = %g, want blue and 64", got, alphaSum(img))
			}
		})
	}
}

func TestEmbeddedSVGImageAutoSizeAndNesting(t *testing.T) {
	const wide = `<svg viewBox="0 0 4 2"><rect width="4" height="2" fill="blue"/></svg>`
	href := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(wide))

	// Omitting height scales it from the embedded SVG's aspect ratio.
	img := draw(t, `<svg viewBox="0 0 12 12"><image x="2" y="1" width="8" href="`+href+`"/></svg>`, 12, 12)
	if got := alphaSum(img); got != 32 || at(img, 2, 1).B != 255 || at(img, 2, 5).A != 0 {
		t.Errorf("width-only image: coverage = %g, (2,1)=%v, (2,5)=%v", got, at(img, 2, 1), at(img, 2, 5))
	}

	// Group opacity applies to the embedded document as one layer.
	const overlap = `<svg viewBox="0 0 4 4"><rect width="4" height="4" fill="#00f"/><rect width="4" height="4" fill="#00f"/></svg>`
	opHref := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(overlap))
	opImg := draw(t, `<svg viewBox="0 0 4 4"><image width="4" height="4" opacity="0.5" overflow="visible" href="`+opHref+`"/></svg>`, 4, 4)
	if a := at(opImg, 2, 2).A; a < 126 || a > 129 {
		t.Errorf("group opacity alpha = %d, want ~128", a)
	}

	// Nested image references and unsupported elements inside embedded SVGs are reported.
	nested := `<svg viewBox="0 0 4 4"><image width="4" height="4" href="` + href + `"/><rect width="4" height="4" filter="url(#f)"/></svg>`
	nestedHref := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(nested))
	d, err := Parse([]byte(`<svg viewBox="0 0 4 4"><image width="4" height="4" href="` + nestedHref + `"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Unsupported(); !slices.Equal(got, []string{"<image>", "filter"}) {
		t.Errorf("nested unsupported = %v, want [<image> filter]", got)
	}
}
