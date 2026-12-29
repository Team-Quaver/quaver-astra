//go:build linux && !android && (amd64 || arm64 || loong64)

package text

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// fcResetLib holds the fontconfig functions used only by ResetForTest,
// bound lazily on first reset so production apps never link or bind them.
var fcResetLib struct {
	once    sync.Once
	create  func() uintptr
	parse   func(config, file uintptr, complain int32) int32
	build   func(config uintptr) int32
	set     func(config uintptr) int32
	destroy func(config uintptr)
}

func loadFCReset() {
	fcResetLib.once.Do(func() {
		fc, err := purego.Dlopen("libfontconfig.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		bind := func(fn any, name string) {
			if p, err := purego.Dlsym(fc, name); err == nil && p != 0 {
				purego.RegisterFunc(fn, p)
			}
		}
		bind(&fcResetLib.create, "FcConfigCreate")
		bind(&fcResetLib.parse, "FcConfigParseAndLoad")
		bind(&fcResetLib.build, "FcConfigBuildFonts")
		bind(&fcResetLib.set, "FcConfigSetCurrent")
		bind(&fcResetLib.destroy, "FcConfigDestroy")
	})
}

// resetPlatformFonts has fontconfig load its configuration again from the
// environment, as a new process would: it is the process-wide cache that
// Pango's font maps find fonts through. It also forgets the app's fonts in
// it, which new configurations do not hold; Shared re-registers them, and
// each reused engine registers its own again (reloadPlatformEngine).
func resetPlatformFonts() error {
	if err := pangoLoaded(); err != nil {
		// No Pango: no text stack, and no fontconfig of ours, to reset.
		fontConfigGen.Add(1)
		return nil
	}
	loadFCReset()
	r := &fcResetLib
	if r.create == nil || r.parse == nil || r.build == nil || r.set == nil {
		// No fontconfig: no process-wide configuration to read again.
		fontConfigGen.Add(1)
		return nil
	}
	config := r.create()
	if config == 0 {
		return fmt.Errorf("mygo: cannot create fontconfig's configuration")
	}
	ok := r.parse(config, 0, int32(gTrue)) != 0 && r.build(config) != 0
	if !ok {
		if r.destroy != nil {
			r.destroy(config)
		}
		return fmt.Errorf("mygo: cannot load fontconfig's configuration")
	}
	if r.set(config) == 0 {
		if r.destroy != nil {
			r.destroy(config)
		}
		return fmt.Errorf("mygo: cannot set fontconfig's configuration")
	}
	// FcConfigSetCurrent keeps a reference of its own.
	if r.destroy != nil {
		r.destroy(config)
	}
	pinLCDFilter()
	fcAppFonts.mu.Lock()
	fcAppFonts.files, fcAppFonts.given, fcAppFonts.ownOf = nil, nil, nil
	fcAppFonts.mu.Unlock()
	fontConfigGen.Add(1)
	return nil
}

// reloadPlatformEngine forgets the fonts and families found in fontconfig's
// configuration before ResetForTest loaded it again: Pango keeps the font
// set of a font map until its configuration changes
// (pango_fc_font_map_config_changed).
func reloadPlatformEngine(e engine) bool {
	pe, ok := e.(*pangoEngine)
	if !ok {
		return false
	}
	l := &pangoLib
	if pe.fontMap != 0 && l.fontMapConfigChanged != nil {
		l.fontMapConfigChanged(pe.fontMap)
	}
	pe.forgetFonts()
	for _, d := range pe.descs {
		l.descFree(d)
	}
	clear(pe.descs)
	clear(pe.hanFamilies)
	clear(pe.appFamily)
	pe.names = nil
	return true
}
