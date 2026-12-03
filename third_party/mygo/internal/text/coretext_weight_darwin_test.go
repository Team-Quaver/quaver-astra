//go:build darwin

package text

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/image/font/gofont/goregular"
)

func TestCoreTextRegisteredWeightAxis(t *testing.T) {
	if err := loadCoreText(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		tag    int64
		weight int
		want   float64
		found  bool
	}{
		{"weight", 0x77676874, 650, 650, true},
		{"minimum", 0x77676874, 100, 200, true},
		{"maximum", 0x77676874, 999, 800, true},
		{"other axis", 0x77647468, 650, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lo, hi := float64(200), float64(800)
			id := ct.numberCreate(0, cfNumberSInt64Type, unsafe.Pointer(&tc.tag))
			minimum := ct.numberCreate(0, cfNumberFloat64Type, unsafe.Pointer(&lo))
			maximum := ct.numberCreate(0, cfNumberFloat64Type, unsafe.Pointer(&hi))
			defer ct.release(id)
			defer ct.release(minimum)
			defer ct.release(maximum)
			axis := cfDictionary([]uintptr{ct.variationAxisID, ct.variationAxisMin, ct.variationAxisMax}, []uintptr{id, minimum, maximum})
			defer ct.release(axis)
			axes := ct.arrayCreate(0, &axis, 1, ct.arrayCallbacks)
			defer ct.release(axes)
			gotID, got := registeredWeightVariation(axes, tc.weight)
			if (gotID != 0) != tc.found || got != tc.want {
				t.Fatalf("identifier %v, weight %v; want found %v, weight %v", gotID, got, tc.found, tc.want)
			}
		})
	}
}

func TestCoreTextRegisteredStaticWeight(t *testing.T) {
	s := newSystem()
	if err := s.RegisterFont(goregular.TTF, "Static Weight Test"); err != nil {
		t.Fatal(err)
	}
	e := s.engine().(*coreText)
	faces := e.registered["static weight test"]
	for _, weight := range []int{300, 400, 600, 650} {
		style := Style{Size: 24, Weight: weight}
		want := ct.fontWithDescriptor(registeredDesc(faces, style), 24, 0)
		got := registeredFont(faces, style)
		if !ct.equal(got, want) {
			t.Errorf("static weight %d changed font matching", weight)
		}
		ct.release(want)
		ct.release(got)
	}
}

func TestCoreTextRegisteredVariableWeight(t *testing.T) {
	paths := filepath.SplitList(os.Getenv("MYGO_TEST_VARIABLE_FONTS"))
	if len(paths) == 0 {
		for _, candidate := range []string{"/System/Library/Fonts/NewYork.ttf", "/System/Library/Fonts/SFNS.ttf"} {
			if _, err := os.Stat(candidate); err == nil {
				paths = append(paths, candidate)
				break
			}
		}
	}
	if len(paths) == 0 {
		t.Skip("no system variable font found; set MYGO_TEST_VARIABLE_FONTS to run")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			s := newSystem()
			if err := s.RegisterFont(data, "Variable Weight Test"); err != nil {
				t.Fatal(err)
			}
			e := s.engine().(*coreText)
			for _, weight := range []int{300, 400, 600, 650} {
				for _, italic := range []bool{false, true} {
					t.Run(fmt.Sprintf("%d/italic=%v", weight, italic), func(t *testing.T) {
						style := Style{Family: "Variable Weight Test", Size: 24, Weight: weight, Italic: italic}
						font := e.ctFont(style)
						axes := ct.fontCopyVariationAxes(font)
						if axes == 0 {
							t.Fatal("fixture has no variable axes")
						}
						defer ct.release(axes)
						id, want := registeredWeightVariation(axes, weight)
						if id == 0 {
							t.Fatal("fixture has no wght axis")
						}
						variation := ct.fontCopyVariation(font)
						if variation == 0 {
							t.Fatal("font has no variation coordinates")
						}
						defer ct.release(variation)
						value := ct.dictionaryGetValue(variation, id)
						// CoreText omits default coordinates from the variation dictionary.
						if value == 0 {
							for i := 0; i < ct.arrayGetCount(axes); i++ {
								axis := ct.arrayGetValueAtIndex(axes, i)
								if ct.equal(ct.dictionaryGetValue(axis, ct.variationAxisID), id) {
									value = ct.dictionaryGetValue(axis, ct.variationAxisDefault)
									break
								}
							}
						}
						var got float64
						if value == 0 || !ct.numberGetValue(value, cfNumberFloat64Type, unsafe.Pointer(&got)) || got != want {
							t.Fatalf("final wght = %v, want %v (requested %d)", got, want, weight)
						}
					})
				}
			}
		})
	}
}
