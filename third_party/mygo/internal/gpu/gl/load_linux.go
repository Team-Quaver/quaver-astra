//go:build linux && !android && (amd64 || arm64 || loong64)

// On Linux desktops the GL renderer draws only in tests and benchmarks
// (Offscreen, with EGL): it is the renderer of browsers and Android, whose
// pixels CI checks there against the CPU's. Linux's windows draw with
// Vulkan (package vulkan), and no app on Linux links this package.

package gl

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	glExtensions    = 0x1F03
	glNumExtensions = 0x821D
)

// The functions of libepoxy (or libGLESv2 + libEGL) and GL this package calls.
var (
	loadOnce sync.Once
	errLoad  error

	epoxyGLVersion    func() int32
	epoxyIsDesktopGL  func() bool
	epoxyHasExtension func(name string) bool
	eglCurrentContext func() uintptr // eglGetCurrentContext, from libepoxy or libEGL

	glGetString             func(name uint32) uintptr
	glGetStringi            func(name, index uint32) uintptr
	glGetError              func() uint32
	glGetIntegerv           func(name uint32, data *int32)
	glCreateShader          func(typ uint32) uint32
	glShaderSource          func(shader uint32, count int32, sources **byte, lengths *int32)
	glCompileShader         func(shader uint32)
	glGetShaderiv           func(shader, name uint32, out *int32)
	glGetShaderInfoLog      func(shader uint32, size int32, length *int32, log *byte)
	glDeleteShader          func(shader uint32)
	glCreateProgram         func() uint32
	glAttachShader          func(program, shader uint32)
	glLinkProgram           func(program uint32)
	glGetProgramiv          func(program, name uint32, out *int32)
	glGetProgramInfoLog     func(program uint32, size int32, length *int32, log *byte)
	glUseProgram            func(program uint32)
	glDeleteProgram         func(program uint32)
	glGetUniformLocation    func(program uint32, name string) int32
	glGetUniformBlockIndex  func(program uint32, name string) uint32
	glUniformBlockBinding   func(program, index, binding uint32)
	glBindBufferBase        func(target, index, buffer uint32)
	glUniform1i             func(location, v int32)
	glUniform2f             func(location int32, x, y float32)
	glUniform1f             func(location int32, v float32)
	glUniform2i             func(location, x, y int32)
	glUniform4i             func(location, x, y, z, w int32)
	glCopyTexSubImage2D     func(target uint32, level, xoff, yoff, x, y, w, h int32)
	glGenVertexArrays       func(n int32, out *uint32)
	glBindVertexArray       func(array uint32)
	glDeleteVertexArrays    func(n int32, arrays *uint32)
	glGenBuffers            func(n int32, out *uint32)
	glBindBuffer            func(target, buffer uint32)
	glBufferData            func(target uint32, size int, data unsafe.Pointer, usage uint32)
	glDeleteBuffers         func(n int32, buffers *uint32)
	glEnableVertexAttrib    func(index uint32)
	glVertexAttribPointer   func(index uint32, size int32, typ uint32, normalized bool, stride int32, offset uintptr)
	glVertexAttribDivisor   func(index, divisor uint32)
	glGenTextures           func(n int32, out *uint32)
	glBindTexture           func(target, texture uint32)
	glActiveTexture         func(unit uint32)
	glTexImage2D            func(target uint32, level, internalFormat, w, h, border int32, format, typ uint32, pix unsafe.Pointer)
	glTexSubImage2D         func(target uint32, level, x, y, w, h int32, format, typ uint32, pix unsafe.Pointer)
	glTexParameteri         func(target, name uint32, v int32)
	glDeleteTextures        func(n int32, textures *uint32)
	glPixelStorei           func(name uint32, v int32)
	glViewport              func(x, y, w, h int32)
	glScissor               func(x, y, w, h int32)
	glEnable                func(cap uint32)
	glDisable               func(cap uint32)
	glBlendFunc             func(src, dst uint32)
	glBlendFuncSeparate     func(srcRGB, dstRGB, srcAlpha, dstAlpha uint32)
	glClearColor            func(r, g, b, a float32)
	glClear                 func(mask uint32)
	glDrawArraysInstanced   func(mode uint32, first, count, instances int32)
	glReadPixels            func(x, y, w, h int32, format, typ uint32, pix unsafe.Pointer)
	glGenFramebuffers       func(n int32, out *uint32)
	glBindFramebuffer       func(target, fb uint32)
	glFramebufferTexture2D  func(target, attachment, texTarget, texture uint32, level int32)
	glCheckFramebufferState func(target uint32) uint32
	glDeleteFramebuffers    func(n int32, fbs *uint32)
	glBlitFramebuffer       func(sx0, sy0, sx1, sy1, dx0, dy0, dx1, dy1 int32, mask, filter uint32)
)

func load() error {
	loadOnce.Do(func() {
		var missing []string
		library := "libepoxy"
		epoxyLib, err := purego.Dlopen("libepoxy.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		var lookup func(name string) uintptr
		var eglLib uintptr
		if err == nil {
			fn := func(f any, name string) {
				sym, err := purego.Dlsym(epoxyLib, name)
				if err != nil || sym == 0 {
					missing = append(missing, name)
					return
				}
				purego.RegisterFunc(f, sym)
			}
			fn(&epoxyGLVersion, "epoxy_gl_version")
			fn(&epoxyIsDesktopGL, "epoxy_is_desktop_gl")
			fn(&epoxyHasExtension, "epoxy_has_gl_extension")
			// libepoxy exports a pointer for each GL function, to a stub that
			// finds the function of the current context when first called.
			lookup = func(name string) uintptr {
				sym, err := purego.Dlsym(epoxyLib, "epoxy_"+name)
				if err != nil || sym == 0 {
					return 0
				}
				return **(**uintptr)(unsafe.Pointer(&sym))
			}
		} else {
			var glesErr error
			library = "libGLESv2"
			if lookup, eglLib, glesErr = glesProcs(); glesErr != nil {
				errLoad = fmt.Errorf("gl: cannot load OpenGL: %w; %w", err, glesErr)
				return
			}
		}
		gl := func(f any, name string) {
			sym := lookup(name)
			if sym == 0 {
				missing = append(missing, name)
				return
			}
			purego.RegisterFunc(f, sym)
		}
		gl(&glGetString, "glGetString")
		if epoxyLib == 0 {
			gl(&glGetStringi, "glGetStringi")
		}
		gl(&glGetError, "glGetError")
		gl(&glGetIntegerv, "glGetIntegerv")
		gl(&glCreateShader, "glCreateShader")
		gl(&glShaderSource, "glShaderSource")
		gl(&glCompileShader, "glCompileShader")
		gl(&glGetShaderiv, "glGetShaderiv")
		gl(&glGetShaderInfoLog, "glGetShaderInfoLog")
		gl(&glDeleteShader, "glDeleteShader")
		gl(&glCreateProgram, "glCreateProgram")
		gl(&glAttachShader, "glAttachShader")
		gl(&glLinkProgram, "glLinkProgram")
		gl(&glGetProgramiv, "glGetProgramiv")
		gl(&glGetProgramInfoLog, "glGetProgramInfoLog")
		gl(&glUseProgram, "glUseProgram")
		gl(&glDeleteProgram, "glDeleteProgram")
		gl(&glGetUniformLocation, "glGetUniformLocation")
		gl(&glGetUniformBlockIndex, "glGetUniformBlockIndex")
		gl(&glUniformBlockBinding, "glUniformBlockBinding")
		gl(&glBindBufferBase, "glBindBufferBase")
		gl(&glUniform1i, "glUniform1i")
		gl(&glUniform2f, "glUniform2f")
		gl(&glUniform1f, "glUniform1f")
		gl(&glUniform2i, "glUniform2i")
		gl(&glUniform4i, "glUniform4i")
		gl(&glCopyTexSubImage2D, "glCopyTexSubImage2D")
		gl(&glGenVertexArrays, "glGenVertexArrays")
		gl(&glBindVertexArray, "glBindVertexArray")
		gl(&glDeleteVertexArrays, "glDeleteVertexArrays")
		gl(&glGenBuffers, "glGenBuffers")
		gl(&glBindBuffer, "glBindBuffer")
		gl(&glBufferData, "glBufferData")
		gl(&glDeleteBuffers, "glDeleteBuffers")
		gl(&glEnableVertexAttrib, "glEnableVertexAttribArray")
		gl(&glVertexAttribPointer, "glVertexAttribPointer")
		gl(&glVertexAttribDivisor, "glVertexAttribDivisor")
		gl(&glGenTextures, "glGenTextures")
		gl(&glBindTexture, "glBindTexture")
		gl(&glActiveTexture, "glActiveTexture")
		gl(&glTexImage2D, "glTexImage2D")
		gl(&glTexSubImage2D, "glTexSubImage2D")
		gl(&glTexParameteri, "glTexParameteri")
		gl(&glDeleteTextures, "glDeleteTextures")
		gl(&glPixelStorei, "glPixelStorei")
		gl(&glViewport, "glViewport")
		gl(&glScissor, "glScissor")
		gl(&glEnable, "glEnable")
		gl(&glDisable, "glDisable")
		gl(&glBlendFunc, "glBlendFunc")
		gl(&glBlendFuncSeparate, "glBlendFuncSeparate")
		gl(&glClearColor, "glClearColor")
		gl(&glClear, "glClear")
		gl(&glDrawArraysInstanced, "glDrawArraysInstanced")
		gl(&glReadPixels, "glReadPixels")
		gl(&glGenFramebuffers, "glGenFramebuffers")
		gl(&glBindFramebuffer, "glBindFramebuffer")
		gl(&glFramebufferTexture2D, "glFramebufferTexture2D")
		gl(&glCheckFramebufferState, "glCheckFramebufferStatus")
		gl(&glDeleteFramebuffers, "glDeleteFramebuffers")
		gl(&glBlitFramebuffer, "glBlitFramebuffer")
		if len(missing) > 0 {
			errLoad = fmt.Errorf("gl: %s lacks %s", library, strings.Join(missing, ", "))
			return
		}
		if epoxyLib != 0 {
			direct(epoxyLib)
			if sym, err := purego.Dlsym(epoxyLib, "epoxy_eglGetCurrentContext"); err == nil && sym != 0 {
				purego.RegisterFunc(&eglCurrentContext, **(**uintptr)(unsafe.Pointer(&sym)))
			}
		} else {
			directSyms(lookup)
			if sym, err := purego.Dlsym(eglLib, "eglGetCurrentContext"); err == nil && sym != 0 {
				purego.RegisterFunc(&eglCurrentContext, sym)
			}
		}
	})
	return errLoad
}

// glesProcs loads libGLESv2 and libEGL and returns a function finding a GL
// function in them, or 0: what systems without libepoxy have.
func glesProcs() (func(name string) uintptr, uintptr, error) {
	gles, err := purego.Dlopen("libGLESv2.so.2", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, 0, fmt.Errorf("cannot load libGLESv2: %w", err)
	}
	egl, err := purego.Dlopen("libEGL.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, 0, fmt.Errorf("cannot load libEGL: %w", err)
	}
	sym, err := purego.Dlsym(egl, "eglGetProcAddress")
	if err != nil || sym == 0 {
		return nil, 0, fmt.Errorf("EGL has no eglGetProcAddress: %w", err)
	}
	var getProcAddress func(name string) uintptr
	purego.RegisterFunc(&getProcAddress, sym)
	return func(name string) uintptr {
		if sym, err := purego.Dlsym(gles, name); err == nil && sym != 0 {
			return sym
		}
		return getProcAddress(name)
	}, egl, nil
}

// direct calls the GL functions a frame calls for each batch with
// purego.SyscallN, through libepoxy's pointer to each: a function
// RegisterFunc made builds its arguments with reflection on every call,
// which cost more than the call itself, and a frame makes hundreds.
func direct(lib uintptr) {
	ptr := func(name string) *uintptr {
		sym, err := purego.Dlsym(lib, "epoxy_"+name)
		if err != nil || sym == 0 {
			return nil
		}
		return *(**uintptr)(unsafe.Pointer(&sym))
	}
	b := func(v bool) uintptr {
		if v {
			return 1
		}
		return 0
	}
	if p := ptr("glVertexAttribPointer"); p != nil {
		glVertexAttribPointer = func(index uint32, size int32, typ uint32, normalized bool, stride int32, offset uintptr) {
			purego.SyscallN(*p, uintptr(index), uintptr(size), uintptr(typ), b(normalized), uintptr(stride), offset)
		}
	}
	if p := ptr("glScissor"); p != nil {
		glScissor = func(x, y, w, h int32) { purego.SyscallN(*p, uintptr(x), uintptr(y), uintptr(w), uintptr(h)) }
	}
	if p := ptr("glDrawArraysInstanced"); p != nil {
		glDrawArraysInstanced = func(mode uint32, first, count, instances int32) {
			purego.SyscallN(*p, uintptr(mode), uintptr(first), uintptr(count), uintptr(instances))
		}
	}
	if p := ptr("glActiveTexture"); p != nil {
		glActiveTexture = func(unit uint32) { purego.SyscallN(*p, uintptr(unit)) }
	}
	if p := ptr("glBindTexture"); p != nil {
		glBindTexture = func(target, texture uint32) { purego.SyscallN(*p, uintptr(target), uintptr(texture)) }
	}
	if p := ptr("glUseProgram"); p != nil {
		glUseProgram = func(program uint32) { purego.SyscallN(*p, uintptr(program)) }
	}
	if p := ptr("glBindBuffer"); p != nil {
		glBindBuffer = func(target, buffer uint32) { purego.SyscallN(*p, uintptr(target), uintptr(buffer)) }
	}
	if p := ptr("glEnable"); p != nil {
		glEnable = func(c uint32) { purego.SyscallN(*p, uintptr(c)) }
	}
	if p := ptr("glDisable"); p != nil {
		glDisable = func(c uint32) { purego.SyscallN(*p, uintptr(c)) }
	}
	if p := ptr("glBlendFunc"); p != nil {
		glBlendFunc = func(src, dst uint32) { purego.SyscallN(*p, uintptr(src), uintptr(dst)) }
	}
	if p := ptr("glBlendFuncSeparate"); p != nil {
		glBlendFuncSeparate = func(srcRGB, dstRGB, srcAlpha, dstAlpha uint32) {
			purego.SyscallN(*p, uintptr(srcRGB), uintptr(dstRGB), uintptr(srcAlpha), uintptr(dstAlpha))
		}
	}
}

// directSyms is direct for functions resolved directly from libGLESv2/EGL.
func directSyms(lookup func(name string) uintptr) {
	b := func(v bool) uintptr {
		if v {
			return 1
		}
		return 0
	}
	if p := lookup("glVertexAttribPointer"); p != 0 {
		glVertexAttribPointer = func(index uint32, size int32, typ uint32, normalized bool, stride int32, offset uintptr) {
			purego.SyscallN(p, uintptr(index), uintptr(size), uintptr(typ), b(normalized), uintptr(stride), offset)
		}
	}
	if p := lookup("glScissor"); p != 0 {
		glScissor = func(x, y, w, h int32) { purego.SyscallN(p, uintptr(x), uintptr(y), uintptr(w), uintptr(h)) }
	}
	if p := lookup("glDrawArraysInstanced"); p != 0 {
		glDrawArraysInstanced = func(mode uint32, first, count, instances int32) {
			purego.SyscallN(p, uintptr(mode), uintptr(first), uintptr(count), uintptr(instances))
		}
	}
	if p := lookup("glActiveTexture"); p != 0 {
		glActiveTexture = func(unit uint32) { purego.SyscallN(p, uintptr(unit)) }
	}
	if p := lookup("glBindTexture"); p != 0 {
		glBindTexture = func(target, texture uint32) { purego.SyscallN(p, uintptr(target), uintptr(texture)) }
	}
	if p := lookup("glUseProgram"); p != 0 {
		glUseProgram = func(program uint32) { purego.SyscallN(p, uintptr(program)) }
	}
	if p := lookup("glBindBuffer"); p != 0 {
		glBindBuffer = func(target, buffer uint32) { purego.SyscallN(p, uintptr(target), uintptr(buffer)) }
	}
	if p := lookup("glEnable"); p != 0 {
		glEnable = func(c uint32) { purego.SyscallN(p, uintptr(c)) }
	}
	if p := lookup("glDisable"); p != 0 {
		glDisable = func(c uint32) { purego.SyscallN(p, uintptr(c)) }
	}
	if p := lookup("glBlendFunc"); p != 0 {
		glBlendFunc = func(src, dst uint32) { purego.SyscallN(p, uintptr(src), uintptr(dst)) }
	}
	if p := lookup("glBlendFuncSeparate"); p != 0 {
		glBlendFuncSeparate = func(srcRGB, dstRGB, srcAlpha, dstAlpha uint32) {
			purego.SyscallN(p, uintptr(srcRGB), uintptr(dstRGB), uintptr(srcAlpha), uintptr(dstAlpha))
		}
	}
}

// currentContext returns EGL's current context, which the renderer was
// made in.
func currentContext() uintptr {
	if eglCurrentContext == nil {
		return 0
	}
	return eglCurrentContext()
}

func goString(p uintptr) string {
	if p == 0 {
		return ""
	}
	var b []byte
	for i := uintptr(0); ; i++ {
		c := *(*byte)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&p)), i))
		if c == 0 {
			return string(b)
		}
		b = append(b, c)
	}
}

// parseGLVersion returns the version that s, a GL_VERSION string, starts
// with, and whether it is of OpenGL ES; 0.0 when s has none.
func parseGLVersion(s string) (major, minor int, es bool) {
	s, es = strings.CutPrefix(s, "OpenGL ES")
	// OpenGL ES 1 names its profile: "OpenGL ES-CM 1.1".
	s = strings.TrimLeft(s, "-CML ")
	if _, err := fmt.Sscanf(s, "%d.%d", &major, &minor); err != nil {
		return 0, 0, es
	}
	return major, minor, es
}

// listsExtension reports whether list, extension names separated by spaces,
// has name.
func listsExtension(list, name string) bool {
	return slices.Contains(strings.Fields(list), name)
}

// contextVersion returns the version of the current context, major × 10 +
// minor, and whether it is OpenGL ES.
func contextVersion() (version int32, es bool) {
	if epoxyGLVersion != nil {
		return epoxyGLVersion(), !epoxyIsDesktopGL()
	}
	major, minor, es := parseGLVersion(versionString())
	return int32(major*10 + minor), es
}

// hasExtension reports whether the current context has an extension.
func hasExtension(name string) bool {
	if epoxyHasExtension != nil {
		return epoxyHasExtension(name)
	}
	var n int32
	glGetIntegerv(glNumExtensions, &n)
	for i := range n {
		if goString(glGetStringi(glExtensions, uint32(i))) == name {
			return true
		}
	}
	return n <= 0 && listsExtension(goString(glGetString(glExtensions)), name)
}

// hasContext reports whether a context is current, which GDK may think one
// is when OpenGL does not: libepoxy aborts the first call of most GL
// functions without one. glGetString it finds without.
func hasContext() bool { return glGetString(glVersion) != 0 }

// versionString describes the current context's version, for errors.
func versionString() string { return goString(glGetString(glVersion)) }

// rendererString names the current context's renderer.
func rendererString() string { return goString(glGetString(glRenderer)) }

// setShaderSource sets the source of a shader.
func setShaderSource(s uint32, src string) {
	b := append([]byte(src), 0)
	p := &b[0]
	glShaderSource(s, 1, &p, nil)
}

// shaderLog and programLog return what compiling a shader or linking a
// program logged.
func shaderLog(s uint32) string  { return infoLog(s, glGetShaderiv, glGetShaderInfoLog) }
func programLog(p uint32) string { return infoLog(p, glGetProgramiv, glGetProgramInfoLog) }

func infoLog(obj uint32, get func(uint32, uint32, *int32), read func(uint32, int32, *int32, *byte)) string {
	var n int32
	get(obj, glInfoLogLength, &n)
	if n <= 1 {
		return "no log"
	}
	buf := make([]byte, n)
	read(obj, n, nil, &buf[0])
	return strings.TrimSpace(string(buf[:n-1]))
}

// uploadElement is for browsers' video elements, which Linux has none of.
func uploadElement(uintptr) bool { return false }
