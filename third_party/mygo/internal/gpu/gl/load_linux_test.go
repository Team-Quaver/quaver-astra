//go:build linux && !android && (amd64 || arm64 || loong64)

package gl

import "testing"

func TestParseGLVersion(t *testing.T) {
	for _, c := range []struct {
		s            string
		major, minor int
		es           bool
	}{
		{"OpenGL ES 3.0 Mesa 24.1.0", 3, 0, true},
		{"OpenGL ES 3.2 (git-abc)", 3, 2, true},
		{"OpenGL ES-CM 1.1", 1, 1, true},
		{"4.6 (Core Profile) Mesa 24.1.0", 4, 6, false},
		{"3.3.0 NVIDIA 550.0", 3, 3, false},
		{"", 0, 0, false},
		{"OpenGL ES ", 0, 0, true},
	} {
		major, minor, es := parseGLVersion(c.s)
		if major != c.major || minor != c.minor || es != c.es {
			t.Errorf("parseGLVersion(%q) = (%d, %d, %v), want (%d, %d, %v)",
				c.s, major, minor, es, c.major, c.minor, c.es)
		}
	}
}

func TestListsExtension(t *testing.T) {
	list := "GL_EXT_blend_func_extended GL_OES_rgb8_rgba8 GL_KHR_debug"
	for _, c := range []struct {
		name string
		want bool
	}{
		{"GL_EXT_blend_func_extended", true},
		{"GL_OES_rgb8_rgba8", true},
		{"GL_KHR_debug", true},
		{"GL_EXT_blend_func", false},
		{"", false},
	} {
		if got := listsExtension(list, c.name); got != c.want {
			t.Errorf("listsExtension(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}
