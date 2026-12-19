package main

import (
	"bytes"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIOSIconAppearances(t *testing.T) {
	dark, tinted := color.NRGBA{80, 120, 160, 128}, color.NRGBA{150, 150, 150, 192}
	for _, tc := range []struct {
		name, ios string
		variants  []string
	}{
		{"default", `{}`, nil},
		{"dark", `{"darkIcon":"art/dark.png"}`, []string{"dark"}},
		{"tinted", `{"tintedIcon":"art/tinted.png"}`, []string{"tinted"}},
		{"both", `{"darkIcon":"art/dark.png","tintedIcon":"art/tinted.png"}`, []string{"dark", "tinted"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"ios":`+tc.ios+`}`))
			// The default icon is discovered even with no explicit icon key.
			writeBytes(t, filepath.Join(dir, "resources", "icon.png"), solidPNG(t, 4, color.Transparent))
			writeBytes(t, filepath.Join(dir, "art", "dark.png"), solidPNG(t, 4, dark))
			writeBytes(t, filepath.Join(dir, "art", "tinted.png"), solidPNG(t, 4, tinted))
			c, err := loadConfig(dir)
			if err != nil {
				t.Fatal(err)
			}
			catalog := filepath.Join(dir, "Assets.xcassets")
			if err := writeIconSet(c, catalog); err != nil {
				t.Fatal(err)
			}
			setDir := filepath.Join(catalog, "AppIcon.appiconset")
			var set struct {
				Images []struct {
					Filename, Idiom, Platform, Size string
					Appearances                     []struct{ Appearance, Value string }
				}
				Info struct {
					Author  string
					Version int
				}
			}
			if err := json.Unmarshal(mustRead(t, filepath.Join(setDir, "Contents.json")), &set); err != nil {
				t.Fatal(err)
			}
			if len(set.Images) != 1+len(tc.variants) || set.Info.Author != "mygo" || set.Info.Version != 1 {
				t.Fatalf("asset catalog metadata: %+v", set)
			}
			for i, entry := range set.Images {
				name, want := "icon.png", (color.NRGBA{255, 255, 255, 255})
				if i == 0 {
					if len(entry.Appearances) != 0 {
						t.Errorf("default appearance: %v", entry.Appearances)
					}
				} else {
					style := tc.variants[i-1]
					name = "icon-" + style + ".png"
					want = dark
					if style == "tinted" {
						want = tinted
					}
					if a := entry.Appearances; len(a) != 1 || a[0].Appearance != "luminosity" || a[0].Value != style {
						t.Errorf("appearance for %s: %v", name, a)
					}
				}
				if entry.Filename != name || entry.Idiom != "universal" || entry.Platform != "ios" || entry.Size != "1024x1024" {
					t.Errorf("entry for %s: %+v", name, entry)
				}
				img, err := png.Decode(bytes.NewReader(mustRead(t, filepath.Join(setDir, name))))
				if err != nil {
					t.Fatal(err)
				}
				if b := img.Bounds(); b.Dx() != 1024 || b.Dy() != 1024 {
					t.Errorf("%s: size %v", name, b)
				}
				if got := color.NRGBAModel.Convert(img.At(512, 512)); got != want {
					t.Errorf("%s: center pixel %v, want %v", name, got, want)
				}
			}
		})
	}
}

func TestIOSIconAppearancesRequiresDefault(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"ios":{"darkIcon":"dark.png"}}`))
	if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), "ios.darkIcon") {
		t.Fatalf("a dark icon needs a default icon, got %v", err)
	}
}

func TestIOSIconAppearancesInvalidPNG(t *testing.T) {
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{"icon":"base.png","ios":{"tintedIcon":"art/tinted.png"}}`))
	writeBytes(t, filepath.Join(dir, "base.png"), solidPNG(t, 4, color.White))
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	catalog := filepath.Join(dir, "Assets.xcassets")
	check := func(want string) {
		t.Helper()
		err := writeIconSet(c, catalog)
		if err == nil || !strings.Contains(err.Error(), "ios.tintedIcon") || !strings.Contains(err.Error(), want) {
			t.Fatalf("tinted icon error = %v, want %q", err, want)
		}
	}
	check("tinted.png")
	writeBytes(t, filepath.Join(dir, "art", "tinted.png"), []byte("not a PNG"))
	check("PNG")
}

func TestIOSIconAppearancesActool(t *testing.T) {
	if testing.Short() || runtime.GOOS != "darwin" {
		t.Skip("requires the iOS simulator SDK")
	}
	if err := exec.Command("xcrun", "--sdk", "iphonesimulator", "--show-sdk-path").Run(); err != nil {
		t.Skip("iOS simulator SDK unavailable")
	}
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, jsonConfig), []byte(`{
		"icon":"base.png","ios":{"darkIcon":"dark.png","tintedIcon":"tinted.png"}
	}`))
	writeBytes(t, filepath.Join(dir, "base.png"), solidPNG(t, 4, color.White))
	writeBytes(t, filepath.Join(dir, "dark.png"), solidPNG(t, 4, color.NRGBA{80, 120, 160, 128}))
	writeBytes(t, filepath.Join(dir, "tinted.png"), solidPNG(t, 4, color.NRGBA{150, 150, 150, 192}))
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	tc := &iosToolchain{sdkName: "iphonesimulator", minimumVersion: c.IOS.MinimumSystemVersion}
	app := t.TempDir()
	info, err := tc.compileAssets(c, t.TempDir(), app)
	if err != nil {
		t.Fatal(err)
	}
	if info["CFBundleIcons"] == nil {
		t.Errorf("compiled icon keys missing from %v", info)
	}
	if st, err := os.Stat(filepath.Join(app, "Assets.car")); err != nil || st.Size() == 0 {
		t.Errorf("compiled Assets.car missing or empty: %v", err)
	}
}
