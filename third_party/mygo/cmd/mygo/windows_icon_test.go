package main

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"strings"
	"testing"
)

func TestWindowsIcon(t *testing.T) {
	t.Parallel()
	// An ICO can have artwork at sizes the PNG renderer doesn't generate.
	small := solidPNG(t, 20, color.Black)
	large := solidPNG(t, 256, color.White)
	le := binary.LittleEndian
	header := []byte{0, 0, 1, 0, 2, 0}
	entry := func(dim byte, data []byte) []byte {
		return le.AppendUint32([]byte{dim, dim, 0, 0, 1, 0, 32, 0}, uint32(len(data)))
	}
	// The file stores the images in reverse order. Zero stands for 256.
	const start = 6 + 2*16
	ico := bytes.Join([][]byte{header,
		le.AppendUint32(entry(20, small), uint32(start+len(large))),
		le.AppendUint32(entry(0, large), start), large, small}, nil)
	group := bytes.Join([][]byte{header,
		le.AppendUint16(entry(20, small), 1), le.AppendUint16(entry(0, large), 2)}, nil)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"mygo.json":          `{"name":"Sample","windows":{"icon":"resources/app.ico"}}`,
		"resources/app.ico":  string(ico),
		"resources/icon.png": string(defaultIcon()),
	})
	c, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if devConfig(c).Windows.Icon != c.Windows.Icon {
		t.Fatal("dev did not fall back to the app's ICO")
	}
	syso, err := winresSyso(c, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(syso, group) || !bytes.Contains(syso, small) || !bytes.Contains(syso, large) {
		t.Error("Windows resources did not preserve the ICO directory and images")
	}
	writeFiles(t, dir, map[string]string{"resources/app-dev.ico": string(ico[:len(ico)-1])})
	if _, err := winresSyso(devConfig(c), "amd64"); err == nil || !strings.Contains(err.Error(), "app-dev.ico") {
		t.Errorf("truncated development icon: %v", err)
	}
	list, err := c.resources("windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list {
		if r.name == "app-dev.ico" {
			t.Error("development ICO shipped among the resources")
		}
	}
	c.Windows.Icon = "app.png"
	if err := c.validate(); err == nil || !strings.Contains(err.Error(), "windows.icon") {
		t.Errorf("non-ICO windows.icon: %v", err)
	}
}

func TestInvalidICO(t *testing.T) {
	for _, src := range [][]byte{
		{}, {0, 0, 2, 0, 1, 0}, {0, 0, 1, 0, 0, 0}, {0, 0, 1, 0, 1, 0},
		{0, 0, 1, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0, 1, 0, 0, 0, 255, 255, 255, 255},
	} {
		if _, _, err := icoResources(src); err == nil {
			t.Errorf("accepted invalid ICO % x", src)
		}
	}
}
