package main

import (
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

const cfStringEncodingUTF8 = 0x08000100

var uti struct {
	once      sync.Once
	ok        bool
	create    func(alloc uintptr, s *byte, encoding uint32) uintptr
	getString func(s uintptr, buf *byte, size int, encoding uint32) bool
	release   func(uintptr)
	preferred func(tagClass, tag, conformingTo uintptr) uintptr
}

// systemTypeForExtension is the system's uniform type identifier of files
// with the extension, as UTType(filenameExtension:) gives it, or "" when
// the system has none: then it makes up a dynamic one ("dyn.…"), which
// no document type can name. iOS apps are built on a Mac, whose
// LaunchServices declares the same public types as iOS.
func systemTypeForExtension(ext string) string {
	uti.once.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		cs, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&uti.create, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&uti.getString, cf, "CFStringGetCString")
		purego.RegisterLibFunc(&uti.release, cf, "CFRelease")
		purego.RegisterLibFunc(&uti.preferred, cs, "UTTypeCreatePreferredIdentifierForTag")
		uti.ok = true
	})
	if !uti.ok || ext == "" {
		return ""
	}
	cfString := func(s string) uintptr {
		b := append([]byte(s), 0)
		return uti.create(0, &b[0], cfStringEncodingUTF8)
	}
	class, tag := cfString("public.filename-extension"), cfString(ext)
	defer uti.release(class)
	defer uti.release(tag)
	id := uti.preferred(class, tag, 0)
	if id == 0 {
		return ""
	}
	defer uti.release(id)
	buf := make([]byte, 256)
	if !uti.getString(id, &buf[0], len(buf), cfStringEncodingUTF8) {
		return ""
	}
	s, _, _ := strings.Cut(string(buf), "\x00")
	if strings.HasPrefix(s, "dyn.") {
		return ""
	}
	return s
}
