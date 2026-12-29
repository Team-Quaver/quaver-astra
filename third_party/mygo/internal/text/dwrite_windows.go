//go:build windows && (amd64 || arm64)

package text

import (
	"cmp"
	"errors"
	"fmt"
	"hash/maphash"
	"log"
	"math"
	"math/bits"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unicode"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/internal/scene"
	"golang.org/x/text/width"
)

// DirectWrite lays out paragraphs with IDWriteTextLayout, which finds the
// fonts, falls back to others for what a font lacks, shapes, and breaks
// lines, and hands its glyph runs to a renderer (an IDWriteTextRenderer
// implemented here); IDWriteGlyphRunAnalysis rasterizes glyphs, layer by
// layer for color fonts such as Segoe UI Emoji. Fonts are those of the
// system's font collection, memory mapped and shared by every process,
// and those the app registers, in a collection of its own.
//
// Glyphs look as Direct2D draws them with the system's settings: in the
// rendering mode and grid fitting DirectWrite recommends for their font
// and size, with ClearType where the system smooths fonts with it (on
// opaque backgrounds), aliased where it does not smooth them, and blended
// with the gamma and contrast of the system's rendering parameters, which
// renderers apply (scene.TextParams).

func newEngine() engine {
	e, err := newDWrite()
	if err != nil {
		log.Printf("mygo: %v: text will not show", err)
		return &stubEngine{}
	}
	return e
}

var (
	dwriteDLL           = syscall.NewLazyDLL(systemDir() + `\dwrite.dll`)
	procDWriteCreate    = dwriteDLL.NewProc("DWriteCreateFactory")
	kernel32DLL         = syscall.NewLazyDLL(systemDir() + `\kernel32.dll`)
	procUserLocaleName  = kernel32DLL.NewProc("GetUserDefaultLocaleName")
	procPreferredLangs  = kernel32DLL.NewProc("GetUserPreferredUILanguages")
	procRegGetValue     = syscall.NewLazyDLL(systemDir() + `\advapi32.dll`).NewProc("RegGetValueW")
	procSystemDirectory = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	procSystemParams    = syscall.NewLazyDLL(systemDir() + `\user32.dll`).NewProc("SystemParametersInfoW")
)

func systemDir() string {
	buf := make([]uint16, 260)
	n, _, _ := procSystemDirectory.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) > len(buf) {
		return `C:\Windows\System32`
	}
	return syscall.UTF16ToString(buf[:n])
}

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	iidIUnknown             = guid{0x00000000, 0x0000, 0x0000, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIDWriteFactory       = guid{0xb859ee5a, 0xd838, 0x4b5b, [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}
	iidIDWriteFactory2      = guid{0x0439fc60, 0xca44, 0x4994, [8]byte{0x8d, 0xee, 0x3a, 0x9a, 0xf7, 0xb7, 0x32, 0xec}}
	iidIDWriteFactory5      = guid{0x958db99a, 0xbe2a, 0x4f09, [8]byte{0xaf, 0x7d, 0x65, 0x18, 0x98, 0x03, 0xd1, 0xd3}}
	iidIDWriteFont1         = guid{0xacd16696, 0x8c14, 0x4f5d, [8]byte{0x87, 0x7e, 0xfe, 0x3f, 0xc1, 0xd3, 0x27, 0x38}}
	iidIDWriteFontFace2     = guid{0xd8b768ff, 0x64bc, 0x4e66, [8]byte{0x98, 0x2b, 0xec, 0x8e, 0x87, 0xf6, 0x93, 0xf7}}
	iidIDWriteFontFace3     = guid{0xd37d7598, 0x09be, 0x4222, [8]byte{0xa2, 0x36, 0x20, 0x81, 0x34, 0x1c, 0xc1, 0xf2}}
	iidIDWriteFontFace5     = guid{0x98eff3a5, 0xb667, 0x479a, [8]byte{0xb1, 0x45, 0xe2, 0xfa, 0x5b, 0x9f, 0xdc, 0x29}}
	iidIDWriteFactory3      = guid{0x9a1b41c3, 0xd3bb, 0x466a, [8]byte{0x87, 0xfc, 0xfe, 0x67, 0x55, 0x6a, 0x3b, 0x65}}
	iidIDWriteRendParams1   = guid{0x94413cf4, 0xa6fc, 0x4248, [8]byte{0x8b, 0x50, 0x66, 0x74, 0x34, 0x8f, 0xca, 0xd3}}
	iidIDWritePixelSnapping = guid{0xeaf3a2da, 0xecf4, 0x4d24, [8]byte{0xb6, 0x44, 0xb3, 0x4f, 0x68, 0x42, 0x02, 0x4b}}
	iidIDWriteTextRenderer  = guid{0xef8a8135, 0x5cc6, 0x45fe, [8]byte{0x88, 0x25, 0xc5, 0xa0, 0x72, 0x4e, 0xb8, 0x19}}
	iidIDWriteTextLayout1   = guid{0x9064d822, 0x80a7, 0x465c, [8]byte{0xa9, 0x86, 0xdf, 0x65, 0xf7, 0x8b, 0x8f, 0xeb}}
	iidIDWriteTextFormat1   = guid{0x5f174b49, 0x0d8b, 0x4cfb, [8]byte{0x8b, 0xca, 0xf1, 0xcc, 0xe9, 0xd0, 0x6c, 0x67}}
	iidIDWriteTextLayout4   = guid{0x05a9bf42, 0x223f, 0x4441, [8]byte{0xb5, 0xfb, 0x82, 0x63, 0x68, 0x5f, 0x55, 0xe9}}
)

// Vtable indices, from the Windows SDK headers.
const (
	// IUnknown
	comQueryInterface = 0
	comAddRef         = 1
	comRelease        = 2

	// IDWriteFactory
	factoryGetSystemFontCollection  = 3
	factoryRegisterFontFileLoader   = 13
	factoryUnregisterFontFileLoader = 14
	factoryCreateRenderingParams    = 10
	factoryCreateTextFormat         = 15
	factoryCreateTypography         = 16
	factoryCreateTextLayout         = 18
	factoryCreateGlyphRunAnalysis   = 23
	// IDWriteFactory2
	factory2GetSystemFontFallback  = 26
	factory2CreateFallbackBuilder  = 27
	factory2TranslateColorGlyphRun = 28
	factory2CreateGlyphRunAnalysis = 30
	fallbackAddMapping             = 3
	fallbackAddMappings            = 4
	fallbackCreate                 = 5
	format1SetFontFallback         = 34
	// IDWriteFactory3
	factory3CreateGlyphRunAnalysis          = 31
	factory3CreateFontCollectionFromFontSet = 37
	// IDWriteFactory5
	factory5CreateFontSetBuilder         = 43
	factory5CreateInMemoryFontFileLoader = 44

	// IDWriteFontCollection
	collectionGetFontFamilyCount = 3
	collectionGetFontFamily      = 4
	collectionFindFamilyName     = 5
	collectionGetFontFromFace    = 6
	// IDWriteFontFamily
	familyGetFamilyNames       = 6
	familyGetFirstMatchingFont = 7
	// IDWriteFont
	fontGetFontFamily  = 3
	fontCreateFontFace = 13
	// IDWriteFont1
	font1IsMonospacedFont = 17
	// IDWriteFontFace
	faceGetSimulations        = 6
	faceGetMetrics            = 8
	faceGetDesignGlyphMetrics = 10
	faceGetGlyphIndices       = 11
	faceTryGetFontTable       = 12
	faceReleaseFontTable      = 13
	// IDWriteFontFace2
	face2IsColorFont                 = 30
	face2GetRecommendedRenderingMode = 34
	// IDWriteFontFace3
	face3GetRecommendedRenderingMode = 44
	// IDWriteFontFace5
	face5GetFontAxisValueCount = 53
	face5GetFontAxisValues     = 54
	face5GetFontResource       = 56
	// IDWriteFontResource
	resourceGetFontAxisCount  = 5
	resourceGetFontAxisRanges = 7
	resourceCreateFontFace    = 13
	// IDWriteRenderingParams, and IDWriteRenderingParams1
	paramsGetGamma                      = 3
	paramsGetEnhancedContrast           = 4
	paramsGetClearTypeLevel             = 5
	paramsGetPixelGeometry              = 6
	paramsGetRenderingMode              = 7
	params1GetGrayscaleEnhancedContrast = 8
	// IDWriteLocalizedStrings
	stringsGetCount            = 3
	stringsFindLocaleName      = 4
	stringsGetLocaleNameLength = 5
	stringsGetLocaleName       = 6
	stringsGetStringLength     = 7
	stringsGetString           = 8

	// IDWriteTextFormat, and IDWriteTextLayout which extends it
	formatSetTextAlignment     = 3
	formatSetWordWrapping      = 5
	formatSetReadingDirection  = 6
	formatSetIncrementalTab    = 8
	formatGetIncrementalTab    = 16
	layoutSetFontCollection    = 30
	layoutSetFontFamilyName    = 31
	layoutSetFontWeight        = 32
	layoutSetFontStyle         = 33
	layoutSetFontSize          = 35
	layoutSetInlineObject      = 39
	layoutSetTypography        = 40
	layoutSetLocaleName        = 41
	layoutDraw                 = 58
	layoutGetLineMetrics       = 59
	layoutGetClusterMetrics    = 62
	layoutHitTestTextPosition  = 65
	layout1SetCharacterSpacing = 69
	layout4SetFontAxisValues   = 84
	typographyAddFontFeature   = 3
	glyphsGetAlphaTextureBound = 3
	glyphsCreateAlphaTexture   = 4
	colorRunsMoveNext          = 3
	colorRunsGetCurrentRun     = 4
	// IDWriteFontSetBuilder, and IDWriteFontSetBuilder1
	builderAddFontFaceReference = 3 // with properties
	builderCreateFontSet        = 6
	builderAddFontFile          = 7
	// IDWriteFontSet
	setGetFontCount         = 3
	setGetFontFaceReference = 4
	setGetPropertyValues    = 9 // of a font
	// IDWriteInMemoryFontFileLoader
	loaderCreateInMemoryFontFileReference = 4
)

// DirectWrite enumerations.
const (
	fontStyleNormal   = 0
	fontStyleItalic   = 2
	fontStretchNormal = 5

	// DWRITE_FONT_PROPERTY_ID: the family names, and the last property.
	propertyWWSFamilyName         = 1
	propertyTypographicFamilyName = 2
	propertyWin32FamilyName       = 5
	propertyTypographicFaceName   = 13

	wordWrappingWrap      = 0
	wordWrappingNoWrap    = 1
	wordWrappingWholeWord = 3

	readingDirectionRTL   = 1
	textAlignmentTrailing = 1

	renderingModeAliased          = 1
	renderingModeGDIClassic       = 2
	renderingModeGDINatural       = 3
	renderingModeNatural          = 4
	renderingModeNaturalSymmetric = 5
	renderingModeOutline          = 6
	renderingModeDownsampled      = 7 // DWRITE_RENDERING_MODE1_NATURAL_SYMMETRIC_DOWNSAMPLED
	measuringModeNatural          = 0
	gridFitModeDefault            = 0
	gridFitModeDisabled           = 1
	antialiasModeClearType        = 0
	antialiasModeGrayscale        = 1
	outlineThresholdAntialiased   = 0
	outlineThresholdAliased       = 1
	textureAliased1x1             = 0
	textureClearType3x1           = 1
	pixelGeometryFlat             = 0
	pixelGeometryBGR              = 2

	spiGetFontSmoothing      = 0x004A
	spiGetFontSmoothingType  = 0x200A
	feFontSmoothingClearType = 2

	errNoColor                     = 0x8898500C
	errNotSufficientBuffer         = 0x8007007A
	errNoInterface                 = 0x80004002
	factoryTypeShared              = 0
	paletteIndexForeground         = 0xFFFF
	maxLayoutHeight        float32 = 1 << 24
)

// DirectWrite structs.
type (
	dwGlyphRun struct {
		fontFace      uintptr
		fontEmSize    float32
		glyphCount    uint32
		glyphIndices  *uint16
		glyphAdvances *float32
		glyphOffsets  *dwGlyphOffset
		isSideways    int32
		bidiLevel     uint32
	}
	dwGlyphOffset struct {
		advanceOffset, ascenderOffset float32
	}
	dwGlyphRunDescription struct {
		localeName   *uint16
		text         *uint16
		textLength   uint32
		clusterMap   *uint16
		textPosition uint32
	}
	dwColorGlyphRun struct {
		glyphRun                         dwGlyphRun
		glyphRunDescription              uintptr
		baselineOriginX, baselineOriginY float32
		runColor                         [4]float32
		paletteIndex                     uint16
	}
	dwLineMetrics struct {
		length, trailingWhitespaceLength, newlineLength uint32
		height, baseline                                float32
		isTrimmed                                       int32
	}
	// DWRITE_CLUSTER_METRICS, its flags canWrapLineAfter, isWhitespace,
	// isNewline, isSoftHyphen and isRightToLeft from the lowest bit.
	dwClusterMetrics struct {
		width  float32
		length uint16
		flags  uint16
	}
	dwHitTestMetrics struct {
		textPosition, length     uint32
		left, top, width, height float32
		bidiLevel                uint32
		isText, isTrimmed        int32
	}
	dwFontMetrics struct {
		designUnitsPerEm, ascent, descent uint16
		lineGap                           int16
		capHeight, xHeight                uint16
		underlinePosition                 int16
		underlineThickness                uint16
		strikethroughPosition             int16
		strikethroughThickness            uint16
	}
	dwGlyphMetrics struct {
		leftSideBearing                    int32
		advanceWidth                       uint32
		rightSideBearing, topSideBearing   int32
		advanceHeight                      uint32
		bottomSideBearing, verticalOriginY int32
	}
	dwRect         struct{ left, top, right, bottom int32 }
	dwFontProperty struct {
		id            uint32
		value, locale *uint16
	}
)

// ptr converts an address from DirectWrite to a pointer.
func ptr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func vtable(obj uintptr, i int) uintptr {
	return *(*uintptr)(unsafe.Add(ptr(*(*uintptr)(ptr(obj))), i*int(unsafe.Sizeof(uintptr(0)))))
}

// call calls method i of COM object obj. Pointers converted to uintptr in
// the call stay valid until it returns (go:uintptrescapes).
//
//go:uintptrescapes
func call(obj uintptr, i int, args ...uintptr) uintptr {
	var a [16]uintptr
	a[0] = obj
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(vtable(obj, i), a[:n+1]...)
	return r
}

type methodKey struct {
	fn uintptr
	t  reflect.Type
}

var methods sync.Map // methodKey → func

// method returns method i of COM object obj as a function of type F, for
// methods with floating point arguments: syscall does not pass them on
// ARM64, purego does.
func method[F any](obj uintptr, i int) F {
	key := methodKey{vtable(obj, i), reflect.TypeFor[F]()}
	if f, ok := methods.Load(key); ok {
		return f.(F)
	}
	var f F
	purego.RegisterFunc(&f, key.fn)
	methods.Store(key, f)
	return f
}

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func release(obj uintptr) {
	if obj != 0 {
		call(obj, comRelease)
	}
}

func queryInterface(obj uintptr, iid *guid) uintptr {
	var out uintptr
	if failed(call(obj, comQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))) {
		return 0
	}
	return out
}

func utf16z(s string) []uint16 {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return []uint16{0}
	}
	return u
}

// dwGeneric are the families the generic families stand for, best first.
var dwGeneric = map[string][]string{
	"system-ui":  {"Segoe UI", "Tahoma", "Arial"},
	"sans-serif": {"Segoe UI", "Arial"},
	"serif":      {"Times New Roman", "Cambria", "Georgia"},
	"monospace":  {"Cascadia Mono", "Consolas", "Courier New"},
}

type dwrite struct {
	shapeScratch
	nativeFonts
	factory  uintptr // IDWriteFactory
	factory2 uintptr // IDWriteFactory2, from Windows 8.1
	factory3 uintptr // IDWriteFactory3, from Windows 10
	factory5 uintptr // IDWriteFactory5, from Windows 10 1703
	system   uintptr // the system font collection
	locale   []uint16
	// han is the locale of Han characters in no language that writes
	// them, which would otherwise take locale (userHanLanguage); nil when
	// they keep it. It is read the first time a text has such characters
	// (userHan), and hanRead says whether it was.
	han     []uint16
	hanRead bool

	exists map[string]bool // whether the system has a family
	// picks are the families of family lists (family), until the app
	// registers a font.
	picks   map[string]familyPick
	formats map[formatKey]uintptr
	// fallbacks are the font fallbacks of family lists, 0 for a list of
	// one family.
	fallbacks map[string]uintptr
	faces     map[faceKey]dwFace
	// fonts are the Fonts of faces at sizes, which hold a reference to
	// their face until they are unreachable (nativeFonts).
	fonts map[fontKey]*Font
	// ascii holds what text formats shape short printable ASCII into.
	ascii map[formatKey]*asciiFont
	// wholes are the texts wrapping lately, shaped into one line, wrapFonts
	// what wrapping them keeps for text formats (wrapWhole), textSeed seeds
	// the hashes of their keys, and frame counts the frames.
	wholes    map[wholeKey]*keptWhole
	wrapFonts map[formatKey]*wrapFont
	textSeed  maphash.Seed
	frame     uint64
	thin      map[uintptr]bool    // whether a font face is too thin for antialiasing
	plain     map[uintptr]uintptr // the face without its simulated bold (plainFace)
	circles   map[uintptr]uint16  // glyph index of U+25CC (dotted circle) per font face

	// The system's settings for text (settings): its rendering parameters,
	// the correction renderers apply, whether it smooths fonts with
	// ClearType, on a panel of blue, green and red subpixels, at what
	// level, and whether it does not smooth them.
	settingsRead bool
	params       uintptr // IDWriteRenderingParams
	text         scene.TextParams
	clearType    bool
	bgr          bool
	clearLevel   float32
	aliased      bool

	// The fonts the app registers, a collection of them, the family name
	// of each name they are registered under, and the names they are
	// listed under: the one the app gave, or their own.
	loader  uintptr
	app     []appFont
	custom  uintptr
	aliases map[string]string
	names   []string

	scratch []byte
	// firsts is room for the code unit starting the cluster of each glyph of
	// a run (run).
	firsts []uint32
	// Reusable shaping buffers, not retained past the call that fills them.
	u16          []uint16
	index        []int
	units        []uint32
	metrics      []dwLineMetrics
	ends         []uint32
	clusters     []dwClusterMetrics
	drawRuns     []dwRun
	drawGlyphs   []uint16
	drawAdvances []float32
	drawOffsets  []dwGlyphOffset
	drawClusters []uint16
	hit          struct {
		x, y  float32
		m     dwHitTestMetrics
		count uint32
	}
}

// appFont is a font file the app registers: its own families, the
// families the app gave it, its own when it gave none, and its faces under
// the one it gave, when that is not its own.
type appFont struct {
	file  uintptr
	names []string
	gave  []string
	given []givenFace
}

// givenFace is a face of the app's fonts under a family the app gave it,
// which a font set holds apart from the face's own family (#1224).
type givenFace struct {
	ref   uintptr // IDWriteFontFaceReference
	props []fontProperty
}

type fontProperty struct {
	id            uint32
	value, locale string
}

type formatKey struct {
	list   string // the family list, whose others the fallback tries
	family string
	custom bool
	weight int
	italic bool
	size   float32
	lang   string // Style.Lang, "" for the user's locale
}

type faceKey struct {
	family string
	custom bool
	weight int
	italic bool
}

// dwFace is the face of a family that a weight and style match.
type dwFace struct {
	face uintptr
	// axis says the face is an instance of a variable font at the weight,
	// on its weight axis, which none of the family's named instances has:
	// DirectWrite matches weights against those (Segoe UI Variable's 500
	// draws its Semibold, 600), so the text it draws takes the weight as
	// the axis's value too (weightAxes, #2137).
	axis bool
}

type fontKey struct {
	face uintptr
	size float32
	text bool // a color face drawing in monochrome (emojiCluster)
	// cell marks a monochrome face drawing symbols in the wider cells of
	// a color face's (textGlyph), whose Font's data is a cellShifts.
	cell bool
}

func newDWrite() (*dwrite, error) {
	if err := procDWriteCreate.Find(); err != nil {
		return nil, err
	}
	e := &dwrite{
		exists:    map[string]bool{},
		picks:     map[string]familyPick{},
		formats:   map[formatKey]uintptr{},
		fallbacks: map[string]uintptr{},
		faces:     map[faceKey]dwFace{},
		fonts:     map[fontKey]*Font{},
		ascii:     map[formatKey]*asciiFont{},
		wholes:    map[wholeKey]*keptWhole{},
		wrapFonts: map[formatKey]*wrapFont{},
		textSeed:  maphash.MakeSeed(),
		thin:      map[uintptr]bool{},
		plain:     map[uintptr]uintptr{},
		aliases:   map[string]string{},
	}
	hr, _, _ := procDWriteCreate.Call(factoryTypeShared, uintptr(unsafe.Pointer(&iidIDWriteFactory)), uintptr(unsafe.Pointer(&e.factory)))
	if failed(hr) || e.factory == 0 {
		return nil, fmt.Errorf("DWriteCreateFactory failed (HRESULT %#08x)", uint32(hr))
	}
	e.factory2 = queryInterface(e.factory, &iidIDWriteFactory2)
	e.factory3 = queryInterface(e.factory, &iidIDWriteFactory3)
	e.factory5 = queryInterface(e.factory, &iidIDWriteFactory5)
	if hr := call(e.factory, factoryGetSystemFontCollection, uintptr(unsafe.Pointer(&e.system)), 0); failed(hr) {
		return nil, fmt.Errorf("IDWriteFactory::GetSystemFontCollection failed (HRESULT %#08x)", uint32(hr))
	}
	buf := make([]uint16, 85)
	if n, _, _ := procUserLocaleName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); n > 0 {
		e.locale = buf[:n]
	} else {
		e.locale = utf16z("en-US")
	}
	return e, nil
}

// userHan returns the locale of Han characters in no language that writes
// them (han), reading it the first time: unless the user's locale writes
// them, the first language that does of the user's display languages, or
// else of the languages of their profile (#1479).
func (e *dwrite) userHan() []uint16 {
	if !e.hanRead {
		e.hanRead = true
		if han := resolveUserHanLanguage(syscall.UTF16ToString(e.locale), preferredLanguages, userProfileLanguages); han != "" {
			e.han = utf16z(han)
		}
	}
	return e.han
}

// userProfileLanguages returns the languages of the user's profile, in
// order: those of Settings > Time & language > Language & region, with or
// without their language pack, as GlobalizationPreferences.Languages and
// Get-WinUserLanguageList return them. Windows keeps them, from Windows 8,
// in the value Languages of HKCU\Control Panel\International\User Profile,
// which this reads: in microseconds, where the Windows Runtime's class
// takes milliseconds the first time and a COM apartment on the thread,
// and text is laid out on any. A Windows without the value has none.
func userProfileLanguages() []string {
	const (
		hkeyCurrentUser = 0x80000001
		rrfRtRegMultiSz = 0x00000020
		errorMoreData   = 234
	)
	key := utf16z(`Control Panel\International\User Profile`)
	name := utf16z("Languages")
	size := uint32(256)
	for range 3 {
		buf := make([]uint16, (size+1)/2)
		size = uint32(len(buf) * 2)
		r, _, _ := procRegGetValue.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(&key[0])), uintptr(unsafe.Pointer(&name[0])), rrfRtRegMultiSz, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		switch r {
		case 0:
			return splitMultiString(buf[:min(int(size/2), len(buf))])
		case errorMoreData: // size is now the value's, which may grow again
		default:
			return nil
		}
	}
	return nil
}

// preferredLanguages returns the user's display languages, in order
// (GetUserPreferredUILanguages), as the backend reads them: those of the
// user's languages whose language pack is installed.
func preferredLanguages() []string {
	const muiLanguageName = 0x8
	var count, size uint32
	if ok, _, _ := procPreferredLangs.Call(muiLanguageName, uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&size))); ok == 0 || size == 0 {
		return nil
	}
	buf := make([]uint16, size)
	if ok, _, _ := procPreferredLangs.Call(muiLanguageName, uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); ok == 0 {
		return nil
	}
	return splitMultiString(buf)
}

// has reports whether a collection has a family.
func has(coll uintptr, family string) bool {
	name := utf16z(family)
	var index uint32
	var exists int32
	hr := call(coll, collectionFindFamilyName, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&exists)))
	return !failed(hr) && exists != 0
}

func (e *dwrite) hasSystem(family string) bool {
	key := strings.ToLower(family)
	ok, seen := e.exists[key]
	if !seen {
		ok = has(e.system, family)
		e.exists[key] = ok
	}
	return ok
}

// familyPick is the family a list draws with, and whether it is the app's.
type familyPick struct {
	name   string
	custom bool
}

// family returns the first family of a list the app or the system has,
// and whether it is the app's.
func (e *dwrite) family(list string) (string, bool) {
	if p, ok := e.picks[list]; ok {
		return p.name, p.custom
	}
	name, custom := e.pickFamily(list)
	if len(e.picks) >= 256 {
		clear(e.picks)
	}
	e.picks[list] = familyPick{name, custom}
	return name, custom
}

func (e *dwrite) pickFamily(list string) (string, bool) {
	for _, f := range familyList(list) {
		if g := generic(f); g != "" {
			for _, name := range dwGeneric[g] {
				if e.hasSystem(name) {
					return name, false
				}
			}
			continue
		}
		if name, ok := e.aliases[strings.ToLower(f)]; ok {
			return name, true
		}
		if e.hasSystem(f) {
			return f, false
		}
	}
	for _, name := range dwGeneric["system-ui"] {
		if e.hasSystem(name) {
			return name, false
		}
	}
	return "Segoe UI", false
}

func (e *dwrite) collection(custom bool) uintptr {
	if custom {
		return e.custom
	}
	return e.system
}

func dwStyle(italic bool) uintptr {
	if italic {
		return fontStyleItalic
	}
	return fontStyleNormal
}

// localeName returns the locale name DirectWrite takes for a language, which
// text formats shape with and the font fallback picks fonts by: the
// language's tag, or for "" the user's locale of regional formats
// (GetUserDefaultLocaleName), as text without a language had. So has text in
// what is no language's tag, as one cut inside a character: DirectWrite lays
// out nothing in a locale of such a name.
func (e *dwrite) localeName(lang string) []uint16 {
	if lang == "" || strings.ContainsFunc(lang, func(r rune) bool { return r > unicode.MaxASCII }) {
		return e.locale
	}
	return utf16z(lang)
}

func (e *dwrite) format(style Style) uintptr {
	family, custom := e.family(style.Family)
	key := formatKey{style.Family, family, custom, style.weight(), style.Italic, style.FontSize(), style.Lang}
	if f, ok := e.formats[key]; ok {
		return f
	}
	if len(e.formats) >= 256 {
		for _, f := range e.formats {
			release(f)
		}
		clear(e.formats)
	}
	name := utf16z(family)
	var format uintptr
	hr := method[func(this uintptr, family *uint16, coll uintptr, weight, style, stretch uintptr, size float32, locale *uint16, out *uintptr) uintptr](e.factory, factoryCreateTextFormat)(
		e.factory, &name[0], e.collection(custom), uintptr(key.weight), dwStyle(key.italic), fontStretchNormal, key.size, &e.localeName(key.lang)[0], &format)
	if failed(hr) {
		return 0
	}
	// The families of the list after the one it draws with come before the
	// system's for what that one lacks; IDWriteTextFormat1 came with
	// Windows 8.1.
	if fb := e.fallback(style.Family); fb != 0 {
		if f1 := queryInterface(format, &iidIDWriteTextFormat1); f1 != 0 {
			call(f1, format1SetFontFallback, fb)
			release(f1)
		}
	}
	e.formats[key] = format
	return format
}

// fallback returns a font fallback trying the families of a list after the
// first the app or the system has, before the system's own fallback; 0
// when there are none.
func (e *dwrite) fallback(list string) uintptr {
	if fb, ok := e.fallbacks[list]; ok {
		return fb
	}
	type family struct {
		name   string
		custom bool
	}
	var families []family
	first := true
	for _, f := range familyList(list) {
		if g := generic(f); g != "" {
			// The system's generic families fall back as the system does.
			first = first && !slices.ContainsFunc(dwGeneric[g], e.hasSystem)
			continue
		}
		var fam family
		if name, ok := e.aliases[strings.ToLower(f)]; ok {
			fam = family{name, true}
		} else if e.hasSystem(f) {
			fam = family{f, false}
		} else {
			continue
		}
		if first {
			first = false
			continue
		}
		families = append(families, fam)
	}
	var fb uintptr
	defer func() { e.fallbacks[list] = fb }()
	if len(families) == 0 || e.factory2 == 0 {
		return 0
	}
	var builder uintptr
	if failed(call(e.factory2, factory2CreateFallbackBuilder, uintptr(unsafe.Pointer(&builder)))) {
		return 0
	}
	defer release(builder)
	// DWRITE_UNICODE_RANGE: all of Unicode.
	all := [2]uint32{0, 0x10FFFF}
	for _, f := range families {
		name := utf16z(f.name)
		names := []*uint16{&name[0]}
		method[func(this uintptr, ranges *[2]uint32, nRanges uint32, names **uint16, nNames uint32, coll uintptr, locale, base *uint16, scale float32) uintptr](builder, fallbackAddMapping)(
			builder, &all, 1, &names[0], 1, e.collection(f.custom), nil, nil, 1)
		runtime.KeepAlive(name)
	}
	var system uintptr
	if !failed(call(e.factory2, factory2GetSystemFontFallback, uintptr(unsafe.Pointer(&system)))) {
		call(builder, fallbackAddMappings, system)
		release(system)
	}
	call(builder, fallbackCreate, uintptr(unsafe.Pointer(&fb)))
	return fb
}

func (e *dwrite) font(style Style) *Font {
	family, custom := e.family(style.Family)
	face := e.face(family, custom, style.weight(), style.Italic).face
	if face == 0 {
		return nil
	}
	return e.fontOf(face, style.FontSize(), false, false)
}

// face returns the face of a family that a weight and style match: the
// face DirectWrite matches, or the instance of its variable font at the
// weight, when its named instances lack the weight and its weight axis
// has it.
func (e *dwrite) face(family string, custom bool, weight int, italic bool) dwFace {
	key := faceKey{family, custom, weight, italic}
	f, ok := e.faces[key]
	if !ok {
		f.face = e.matchFace(e.collection(custom), family, weight, italic)
		if inst := weightInstance(f.face, weight); inst != 0 {
			release(f.face)
			f = dwFace{inst, true}
		}
		e.faces[key] = f
	}
	return f
}

// axisValue is a DWRITE_FONT_AXIS_VALUE, and axisRange a
// DWRITE_FONT_AXIS_RANGE.
type axisValue struct {
	tag   uint32
	value float32
}

type axisRange struct {
	tag      uint32
	min, max float32
}

const tagWght = 'w' | 'g'<<8 | 'h'<<16 | 't'<<24

func weightAxis(weight int) axisValue {
	return axisValue{tagWght, float32(weight)}
}

// weightInstance returns the instance of a variable font face at a value
// of its weight axis other than its own, with the face's values of the
// other axes (Segoe UI Variable Display's optical size among them); 0
// when the face is not variable (or Windows older than 10 1803), its
// weight axis lacks the weight, or the face is of the weight.
func weightInstance(face uintptr, weight int) uintptr {
	if face == 0 {
		return 0
	}
	f5 := queryInterface(face, &iidIDWriteFontFace5)
	if f5 == 0 {
		return 0
	}
	defer release(f5)
	n := uint32(call(f5, face5GetFontAxisValueCount))
	if n == 0 {
		return 0
	}
	values := make([]axisValue, n)
	if failed(call(f5, face5GetFontAxisValues, uintptr(unsafe.Pointer(&values[0])), uintptr(n))) {
		return 0
	}
	var res uintptr
	if failed(call(f5, face5GetFontResource, uintptr(unsafe.Pointer(&res)))) {
		return 0
	}
	defer release(res)
	ranges := make([]axisRange, call(res, resourceGetFontAxisCount))
	if len(ranges) == 0 || failed(call(res, resourceGetFontAxisRanges, uintptr(unsafe.Pointer(&ranges[0])), uintptr(len(ranges)))) {
		return 0
	}
	w := float32(weight)
	r := slices.IndexFunc(ranges, func(r axisRange) bool { return r.tag == tagWght })
	v := slices.IndexFunc(values, func(v axisValue) bool { return v.tag == tagWght })
	if r < 0 || v < 0 || w < ranges[r].min || w > ranges[r].max || values[v].value == w {
		return 0
	}
	values[v].value = w
	var inst uintptr
	if failed(call(res, resourceCreateFontFace, call(face, faceGetSimulations), uintptr(unsafe.Pointer(&values[0])), uintptr(n), uintptr(unsafe.Pointer(&inst)))) {
		return 0
	}
	return inst
}

// matchFace returns the face of a family that best matches a weight and
// style.
func (e *dwrite) matchFace(coll uintptr, family string, weight int, italic bool) uintptr {
	name := utf16z(family)
	var index uint32
	var exists int32
	if failed(call(coll, collectionFindFamilyName, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&exists)))) || exists == 0 {
		return 0
	}
	var fam, font, face uintptr
	if failed(call(coll, collectionGetFontFamily, uintptr(index), uintptr(unsafe.Pointer(&fam)))) {
		return 0
	}
	defer release(fam)
	if failed(call(fam, familyGetFirstMatchingFont, uintptr(weight), fontStretchNormal, dwStyle(italic), uintptr(unsafe.Pointer(&font)))) {
		return 0
	}
	defer release(font)
	if failed(call(font, fontCreateFontFace, uintptr(unsafe.Pointer(&face)))) {
		return 0
	}
	return face
}

// fontOf returns the Font of a face at a size, for text a Font of a color
// face that draws its glyphs' outlines in monochrome, for cell one that
// draws its glyphs in the middle of a color face's cells (textGlyph).
func (e *dwrite) fontOf(face uintptr, size float32, text, cell bool) *Font {
	key := fontKey{face, size, text, cell}
	if f, ok := e.fonts[key]; ok {
		return f
	}
	call(face, comAddRef)
	var m dwFontMetrics
	call(face, faceGetMetrics, uintptr(unsafe.Pointer(&m)))
	em := size / float32(max(m.designUnitsPerEm, 1))
	f := &Font{Size: size, Ascent: float32(m.ascent) * em, Descent: float32(m.descent) * em, LineGap: float32(m.lineGap) * em,
		CapHeight: float32(m.capHeight) * em, XHeight: float32(m.xHeight) * em,
		native: face, thin: e.isThin(face), color: !text && isColor(face),
		underlineTop: float32(m.underlinePosition) * em, underlineThick: float32(m.underlineThickness) * em,
		strikeTop: float32(m.strikethroughPosition) * em, strikeThick: float32(m.strikethroughThickness) * em}
	if cell {
		f.data = cellShifts{}
	}
	e.own(f)
	e.fonts[key] = f
	return f
}

// cellShifts are how far right, in DIPs, the glyphs of a cell Font draw
// from their origin (fontOf), by glyph: the middle of the cell, wider than
// the glyph, a color face laid them out in. The layout keeps the origin
// and the cell's advance, which carets and hit testing go by.
type cellShifts map[uint32]float32

// The renderer IDWriteTextLayout.Draw hands its glyph runs to, which
// collects them in drawing: a static COM object whose methods are created
// once (callbacks are never freed).
var (
	rendererOnce sync.Once
	rendererVtbl [10]uintptr
	rendererObj  struct{ vtbl *[10]uintptr }
	drawMu       sync.Mutex
	drawing      []dwRawRun
	drawGlyphs   []uint16
	drawAdvances []float32
	drawOffsets  []dwGlyphOffset
	drawClusters []uint16
)

func textRenderer() uintptr {
	rendererOnce.Do(func() {
		rendererVtbl = [10]uintptr{
			syscall.NewCallback(rendererQueryInterface),
			syscall.NewCallback(rendererAddRef),
			syscall.NewCallback(rendererAddRef), // Release
			syscall.NewCallback(rendererIsPixelSnappingDisabled),
			syscall.NewCallback(rendererGetCurrentTransform),
			syscall.NewCallback(rendererGetPixelsPerDip),
			syscall.NewCallback(rendererDrawGlyphRun),
			syscall.NewCallback(rendererDrawDecoration), // DrawUnderline
			syscall.NewCallback(rendererDrawDecoration), // DrawStrikethrough
			syscall.NewCallback(rendererDrawInlineObject),
		}
		rendererObj.vtbl = &rendererVtbl
	})
	return uintptr(unsafe.Pointer(&rendererObj))
}

func rendererQueryInterface(this, iid, out uintptr) uintptr {
	switch *(*guid)(ptr(iid)) {
	case iidIUnknown, iidIDWritePixelSnapping, iidIDWriteTextRenderer:
		*(*uintptr)(ptr(out)) = this
		return 0
	}
	*(*uintptr)(ptr(out)) = 0
	return errNoInterface
}

func rendererAddRef(this uintptr) uintptr { return 1 }

func rendererIsPixelSnappingDisabled(this, context, out uintptr) uintptr {
	*(*int32)(ptr(out)) = 1
	return 0
}

func rendererGetCurrentTransform(this, context, out uintptr) uintptr {
	*(*[6]float32)(ptr(out)) = [6]float32{1, 0, 0, 1, 0, 0}
	return 0
}

func rendererGetPixelsPerDip(this, context, out uintptr) uintptr {
	*(*float32)(ptr(out)) = 1
	return 0
}

// rendererDrawGlyphRun receives (this, context, FLOAT baselineOriginX,
// FLOAT baselineOriginY, measuringMode, glyphRun, glyphRunDescription,
// clientDrawingEffect). A Go callback cannot read the floats: on x64 they
// leave garbage in their argument slots, on ARM64 they take no integer
// register. The run's origin comes from hit testing instead.
func rendererDrawGlyphRun(this, context, a2, a3, a4, a5, a6, a7 uintptr) uintptr {
	run, desc := a5, a6
	if runtime.GOARCH == "arm64" {
		run, desc = a3, a4
	}
	collect((*dwGlyphRun)(ptr(run)), (*dwGlyphRunDescription)(ptr(desc)))
	return 0
}

func rendererDrawDecoration(this, context, a2, a3, a4, a5 uintptr) uintptr { return 0 }

func rendererDrawInlineObject(this, context, a2, a3, a4, a5, a6, a7 uintptr) uintptr { return 0 }

// dwRawRun records a glyph run inside the flat draw buffers during Draw.
type dwRawRun struct {
	face   uintptr
	size   float32
	rtl    bool
	pos, n uint32
	g0, g1 int
	o0, o1 int
	c0, c1 int
}

// dwRun is a glyph run of a layout, copied.
type dwRun struct {
	face     uintptr
	size     float32
	rtl      bool
	pos, n   uint32 // the run's code units
	glyphs   []uint16
	advances []float32
	offsets  []dwGlyphOffset
	clusters []uint16 // the first glyph of the cluster of each code unit
}

func collect(run *dwGlyphRun, desc *dwGlyphRunDescription) {
	n := int(run.glyphCount)
	r := dwRawRun{face: run.fontFace, size: run.fontEmSize, rtl: run.bidiLevel&1 != 0, pos: desc.textPosition, n: desc.textLength}
	if n > 0 {
		r.g0 = len(drawGlyphs)
		drawGlyphs = append(drawGlyphs, unsafe.Slice(run.glyphIndices, n)...)
		drawAdvances = append(drawAdvances, unsafe.Slice(run.glyphAdvances, n)...)
		r.g1 = len(drawGlyphs)
		if run.glyphOffsets != nil {
			r.o0 = len(drawOffsets)
			drawOffsets = append(drawOffsets, unsafe.Slice(run.glyphOffsets, n)...)
			r.o1 = len(drawOffsets)
		}
	}
	if desc.clusterMap != nil && desc.textLength > 0 {
		r.c0 = len(drawClusters)
		drawClusters = append(drawClusters, unsafe.Slice(desc.clusterMap, desc.textLength)...)
		r.c1 = len(drawClusters)
	}
	drawing = append(drawing, r)
}

// drawLayoutRuns runs IDWriteTextLayout::Draw and copies the collected runs
// into e's flat scratch buffers without per-run allocations.
func (e *dwrite) drawLayoutRuns(layout uintptr) []dwRun {
	drawMu.Lock()
	drawing = drawing[:0]
	drawGlyphs = drawGlyphs[:0]
	drawAdvances = drawAdvances[:0]
	drawOffsets = drawOffsets[:0]
	drawClusters = drawClusters[:0]
	method[func(this, context, renderer uintptr, x, y float32) uintptr](layout, layoutDraw)(layout, 0, textRenderer(), 0, 0)
	e.drawGlyphs = append(e.drawGlyphs[:0], drawGlyphs...)
	e.drawAdvances = append(e.drawAdvances[:0], drawAdvances...)
	e.drawOffsets = append(e.drawOffsets[:0], drawOffsets...)
	e.drawClusters = append(e.drawClusters[:0], drawClusters...)
	e.drawRuns = e.drawRuns[:0]
	for _, r := range drawing {
		dr := dwRun{
			face:     r.face,
			size:     r.size,
			rtl:      r.rtl,
			pos:      r.pos,
			n:        r.n,
			glyphs:   e.drawGlyphs[r.g0:r.g1],
			advances: e.drawAdvances[r.g0:r.g1],
		}
		if r.o1 > r.o0 {
			dr.offsets = e.drawOffsets[r.o0:r.o1]
		}
		if r.c1 > r.c0 {
			dr.clusters = e.drawClusters[r.c0:r.c1]
		}
		e.drawRuns = append(e.drawRuns, dr)
	}
	if cap(drawGlyphs) > maxScratch {
		drawing, drawGlyphs, drawAdvances, drawOffsets, drawClusters = nil, nil, nil, nil, nil
	}
	drawMu.Unlock()
	return e.drawRuns
}

// dropShapingBufs releases reusable shaping scratch when idle or after large texts.
func (e *dwrite) dropShapingBufs(force bool) {
	if force || cap(e.u16) > maxScratch {
		e.u16, e.index, e.units = nil, nil, nil
	}
	if force || cap(e.metrics) > maxScratch {
		e.metrics, e.ends = nil, nil
	}
	if force || cap(e.clusters) > maxScratch {
		e.clusters = nil
	}
	if force || cap(e.drawGlyphs) > maxScratch || cap(e.drawClusters) > maxScratch {
		e.drawRuns, e.drawGlyphs, e.drawAdvances, e.drawOffsets, e.drawClusters = nil, nil, nil, nil, nil
	}
}

func (e *dwrite) shape(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) []shapedLine {
	if lines := e.shapeASCII(text, style, spans, width, rtl); lines != nil {
		return lines
	}
	if wrapsFromWhole(text, style, spans, width, rtl, wholeWords) {
		if lines := e.wrapWhole(text, style, width); lines != nil {
			return lines
		}
	}
	return e.shapeText(text, style, spans, width, rtl, wholeWords)
}

// shapeText has DirectWrite shape text.
func (e *dwrite) shapeText(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) []shapedLine {
	format := e.format(style)
	if format == 0 || len(text) == 0 {
		return nil
	}
	keepsWords := keepsAnyWords(style.Lang, spans)
	var u16 []uint16
	var index []int
	if keepsWords {
		// keepWords calls e.shape recursively while still reading index.
		u16, index = utf16Text(text)
	} else {
		e.u16, e.index = appendUTF16(e.u16[:0], e.index[:0], text)
		u16, index = e.u16, e.index
	}
	// A line as wide as the width fits it: the layout that gave the width
	// summed the same advances, and may come out a rounding under them, which
	// would wrap the line's last cluster (as canvas_js.go allows too).
	wrapAt := width
	if width > 0 {
		wrapAt = width + 1e-3
	}
	// The layout's inline objects, unpinned after it is released.
	var objects layoutObjects
	defer objects.unpin()
	var layout uintptr
	hr := method[func(this uintptr, text *uint16, n uint32, format uintptr, width, height float32, out *uintptr) uintptr](e.factory, factoryCreateTextLayout)(
		e.factory, &u16[0], uint32(len(u16)), format, wrapAt, maxLayoutHeight, &layout)
	if failed(hr) {
		return nil
	}
	defer release(layout)
	wrapping := uintptr(wordWrappingWrap)
	switch {
	case width <= 0:
		wrapping = wordWrappingNoWrap
	case wholeWords:
		wrapping = wordWrappingWholeWord
	}
	call(layout, formatSetWordWrapping, wrapping)
	if style.tabStop > 0 {
		// Every stop at multiples of it, from the start of each line.
		method[func(this uintptr, stop float32) uintptr](layout, formatSetIncrementalTab)(layout, style.tabStop)
	}
	e.typeset(&objects, layout, style, spans, text)
	if rtl {
		// Trailing alignment keeps the lines at the left, as left-to-right
		// lines are.
		call(layout, formatSetReadingDirection, readingDirectionRTL)
		call(layout, formatSetTextAlignment, textAlignmentTrailing)
	}

	e.hit.count = 0
	metrics := growTo(e.metrics, max(cap(e.metrics), 16))
	e.metrics = metrics
	hr = call(layout, layoutGetLineMetrics, uintptr(unsafe.Pointer(&metrics[0])), uintptr(len(metrics)), uintptr(unsafe.Pointer(&e.hit.count)))
	if uint32(hr) == errNotSufficientBuffer && e.hit.count > 0 {
		metrics = growTo(e.metrics, int(e.hit.count))
		e.metrics = metrics
		hr = call(layout, layoutGetLineMetrics, uintptr(unsafe.Pointer(&metrics[0])), uintptr(len(metrics)), uintptr(unsafe.Pointer(&e.hit.count)))
	}
	if failed(hr) || e.hit.count == 0 {
		return nil
	}
	metrics = metrics[:e.hit.count]
	if len(metrics) > 1 && keepsWords {
		if lines := e.keepWords(layout, text, style, spans, wrapAt, rtl, wholeWords, metrics, index); lines != nil {
			return lines
		}
	}

	runs := tabRuns(layout, u16, e.drawLayoutRuns(layout))

	lines := make([]shapedLine, len(metrics))
	ends := growTo(e.ends, len(metrics)) // the code unit ending each line
	e.ends = ends
	pos := uint32(0)
	for i, m := range metrics {
		lines[i].start = index[min(int(pos), len(u16))]
		pos += m.length
		ends[i] = pos
		lines[i].end = index[min(int(pos), len(u16))]
	}
	lefts := make([][]float32, len(lines)) // the left of each run of a line
	for _, r := range runs {
		li, _ := slices.BinarySearch(ends, r.pos+1)
		if li >= len(lines) || int(r.pos+r.n) > len(u16) {
			continue
		}
		// A left-to-right run starts where its first glyph's code unit
		// does: code units before it, as a tab, have no glyph in it.
		at := r.pos
		if !r.rtl {
			at += r.firstGlyphUnit()
		}
		call(layout, layoutHitTestTextPosition, uintptr(at), 0, uintptr(unsafe.Pointer(&e.hit.x)), uintptr(unsafe.Pointer(&e.hit.y)), uintptr(unsafe.Pointer(&e.hit.m)))
		run, left := e.run(layout, u16, r, e.hit.x, index)
		// The runs of a line go from left to right, whatever order
		// DirectWrite draws them in: a line is few runs, nearly in order,
		// insertion sorted.
		ls := append(lefts[li], left)
		rs := append(lines[li].runs, run)
		for k := len(ls) - 1; k > 0 && ls[k-1] > ls[k]; k-- {
			ls[k-1], ls[k] = ls[k], ls[k-1]
			rs[k-1], rs[k] = rs[k], rs[k-1]
		}
		lefts[li], lines[li].runs = ls, rs
	}
	if len(objects.objects) > 0 {
		objectRuns(layout, lines, ends, spans, e.units, index)
	}
	if slices.ContainsFunc(text, isMark) {
		var tabStop float32
		hasTab := slices.Contains(text, '\t')
		if hasTab {
			tabStop = style.tabStop
			if tabStop <= 0 {
				tabStop = method[func(uintptr) float32](layout, formatGetIncrementalTab)(layout)
			}
		}
		dropped := 0
		splitMark := false
		for i := range lines {
			dropped += len(e.dropDottedCircles(&lines[i], text, tabStop))
			if i > 0 && lines[i].start < len(text) && isMark(text[lines[i].start]) {
				splitMark = true
			}
		}
		if (dropped > 0 || splitMark) && width > 0 && len(lines) > 1 && !hasTab && !slices.Contains(text, '\u2028') {
			if rewrapped := e.rewrapWithoutCircles(text, style, spans, wrapAt, rtl, wholeWords, lines); rewrapped != nil {
				return rewrapped
			}
		}
	}
	return lines
}

const dottedCircle = '\u25CC'

func isMark(r rune) bool { return r >= 0x0300 && unicode.Is(unicode.M, r) }

// isNonBase reports whether r cannot act as a visual base for a combining mark
// (control/format characters and inline object replacement characters).
func isNonBase(r rune) bool {
	return r < 0x20 || r >= 0x7F && r <= 0x9F || r == '\ufffc' || unicode.Is(unicode.Cf, r)
}

// baseRuneOf returns the rune index on the same line (at or after lineStart)
// that precedes markCluster after skipping any intervening combining marks, or
// -1 if no valid base rune exists on the line.
func baseRuneOf(text []rune, lineStart, markCluster int) int {
	base := markCluster - 1
	for base >= lineStart && isMark(text[base]) {
		base--
	}
	if base < lineStart || isNonBase(text[base]) {
		return -1
	}
	return base
}

// circleGlyph returns the glyph index of U+25CC (dotted circle) in face, or 0
// if the face has none. Cached per face until forgetFonts.
func (e *dwrite) circleGlyph(face uintptr) uint16 {
	if face == 0 {
		return 0
	}
	if e.circles != nil {
		if id, ok := e.circles[face]; ok {
			return id
		}
	} else {
		e.circles = map[uintptr]uint16{}
	}
	ch := uint32(dottedCircle)
	var id uint16
	call(face, faceGetGlyphIndices, uintptr(unsafe.Pointer(&ch)), 1, uintptr(unsafe.Pointer(&id)))
	call(face, comAddRef)
	e.circles[face] = id
	return id
}

type droppedCircle struct {
	runIdx     int
	glyphIdx   int
	cluster    int
	baseRune   int
	origCenter float32
	advance    float32
}

// baseGlyphCenter returns the horizontal center of the advancing base glyph(s)
// covering baseRune in runs.
func baseGlyphCenter(runs []shapedRun, baseRune int) (float32, bool) {
	for i := range runs {
		run := &runs[i]
		if baseRune < run.start || baseRune >= run.end {
			continue
		}
		bestCluster := -1
		var left, right float32
		found := false
		for _, g := range run.glyphs {
			if g.Advance <= 0 || g.Cluster > baseRune {
				continue
			}
			if !found || g.Cluster > bestCluster {
				bestCluster = g.Cluster
				left, right = g.X, g.X+g.Advance
				found = true
			} else if g.Cluster == bestCluster {
				left = min(left, g.X)
				right = max(right, g.X+g.Advance)
			}
		}
		if found {
			return (left + right) / 2, true
		}
	}
	return 0, false
}

func dwTabAdvance(x, stop float32) float32 {
	next := (float32(math.Floor(float64(x/stop+1e-4))) + 1) * stop
	return next - x
}

// dropDottedCircles removes the dotted circles (U+25CC) DirectWrite synthesizes
// under combining marks whose base came from another font or script (as in
// "･ิ" or "･̀"), closes the room they took, and centers their zero-advance
// marks on the base glyph before them, as browsers and Pango do. Explicit
// U+25CC characters and standalone marks without a preceding base are kept.
func (e *dwrite) dropDottedCircles(line *shapedLine, text []rune, tabStop float32) []droppedCircle {
	runs := line.runs
	var dropped []droppedCircle
	for ri := range runs {
		run := &runs[ri]
		var runCircle uint32
		if run.font != nil && run.font.native != 0 {
			runCircle = uint32(e.circleGlyph(run.font.native))
		}
		for gi, g := range run.glyphs {
			circle := runCircle
			if g.Font != run.font {
				if g.Font != nil && g.Font.native != 0 {
					circle = uint32(e.circleGlyph(g.Font.native))
				} else {
					circle = 0
				}
			}
			if circle == 0 || g.ID != circle || g.Cluster < line.start || g.Cluster >= len(text) || !isMark(text[g.Cluster]) {
				continue
			}
			base := baseRuneOf(text, line.start, g.Cluster)
			if base < 0 {
				continue
			}
			if _, ok := baseGlyphCenter(runs, base); !ok {
				continue
			}
			dropped = append(dropped, droppedCircle{
				runIdx:     ri,
				glyphIdx:   gi,
				cluster:    g.Cluster,
				baseRune:   base,
				origCenter: g.X + g.Advance/2,
				advance:    g.Advance,
			})
		}
	}
	if len(dropped) == 0 {
		return nil
	}

	type pendingMark struct {
		runIdx   int
		glyphIdx int
		baseRune int
	}
	var pending []pendingMark
	var shift float32
	di := 0
	for ri := range runs {
		run := &runs[ri]
		// Range of dropped entries belonging to this run.
		d0 := di
		for di < len(dropped) && dropped[di].runIdx == ri {
			di++
		}
		runDropped := dropped[d0:di]
		if len(runDropped) == 0 {
			if shift == 0 {
				continue
			}
			for gi := range run.glyphs {
				g := &run.glyphs[gi]
				if !g.RTL && tabStop > 0 && g.Advance > 0 && g.Cluster >= 0 && g.Cluster < len(text) && text[g.Cluster] == '\t' {
					origAdv := g.Advance
					g.X += shift
					g.Advance = dwTabAdvance(g.X, tabStop)
					shift += g.Advance - origAdv
					continue
				}
				g.X += shift
			}
			continue
		}

		kept := run.glyphs[:0]
		dk := 0
		for gi, g := range run.glyphs {
			if dk < len(runDropped) && runDropped[dk].glyphIdx == gi {
				shift -= g.Advance
				dk++
				continue
			}
			if g.Advance == 0 && g.Cluster >= line.start && g.Cluster < len(text) && isMark(text[g.Cluster]) {
				var match *droppedCircle
				for k := range runDropped {
					if runDropped[k].cluster == g.Cluster {
						match = &runDropped[k]
						break
					}
				}
				if match == nil {
					if base := baseRuneOf(text, line.start, g.Cluster); base >= 0 {
						for k := range runDropped {
							if runDropped[k].baseRune == base {
								match = &runDropped[k]
								break
							}
						}
					}
				}
				if match != nil {
					// Keep offset from the dropped circle's center; add final base center below.
					g.X -= match.origCenter
					pending = append(pending, pendingMark{runIdx: ri, glyphIdx: len(kept), baseRune: match.baseRune})
					kept = append(kept, g)
					continue
				}
			}
			if !g.RTL && tabStop > 0 && g.Advance > 0 && g.Cluster >= 0 && g.Cluster < len(text) && text[g.Cluster] == '\t' && shift != 0 {
				origAdv := g.Advance
				g.X += shift
				g.Advance = dwTabAdvance(g.X, tabStop)
				shift += g.Advance - origAdv
				kept = append(kept, g)
				continue
			}
			g.X += shift
			kept = append(kept, g)
		}
		run.glyphs = kept
	}

	for _, pm := range pending {
		if center, ok := baseGlyphCenter(runs, pm.baseRune); ok {
			runs[pm.runIdx].glyphs[pm.glyphIdx].X += center
		}
	}
	return dropped
}

// rewrapWithoutCircles re-breaks a wrapped paragraph after synthesized dotted
// circles are removed, using DirectWrite's unwrapped cluster metrics minus the
// dropped circles' advances and keeping combining marks with their base.
// Returns nil if the line breaks did not change.
func (e *dwrite) rewrapWithoutCircles(text []rune, style Style, spans []Span, wrapAt float32, rtl, wholeWords bool, origLines []shapedLine) []shapedLine {
	format := e.format(style)
	if format == 0 || len(text) == 0 {
		return nil
	}
	u16, index := utf16Text(text)
	var objects layoutObjects
	var layout uintptr
	hr := method[func(this uintptr, text *uint16, n uint32, format uintptr, width, height float32, out *uintptr) uintptr](e.factory, factoryCreateTextLayout)(
		e.factory, &u16[0], uint32(len(u16)), format, 0, maxLayoutHeight, &layout)
	if failed(hr) {
		return nil
	}
	call(layout, formatSetWordWrapping, wordWrappingNoWrap)
	e.typeset(&objects, layout, style, spans, text)
	if rtl {
		call(layout, formatSetReadingDirection, readingDirectionRTL)
		call(layout, formatSetTextAlignment, textAlignmentTrailing)
	}

	var count uint32
	if hr := call(layout, layoutGetClusterMetrics, 0, 0, uintptr(unsafe.Pointer(&count))); failed(hr) && uint32(hr) != errNotSufficientBuffer || count == 0 {
		release(layout)
		objects.unpin()
		return nil
	}
	clusters := make([]dwClusterMetrics, count)
	if failed(call(layout, layoutGetClusterMetrics, uintptr(unsafe.Pointer(&clusters[0])), uintptr(count), uintptr(unsafe.Pointer(&count)))) {
		release(layout)
		objects.unpin()
		return nil
	}
	clusters = clusters[:count]

	runs := e.drawLayoutRuns(layout)
	whole := shapedLine{start: 0, end: len(text)}
	var lefts []float32
	for _, r := range runs {
		if int(r.pos+r.n) > len(u16) {
			continue
		}
		at := r.pos
		if !r.rtl {
			at += r.firstGlyphUnit()
		}
		call(layout, layoutHitTestTextPosition, uintptr(at), 0, uintptr(unsafe.Pointer(&e.hit.x)), uintptr(unsafe.Pointer(&e.hit.y)), uintptr(unsafe.Pointer(&e.hit.m)))
		run, left := e.run(layout, u16, r, e.hit.x, index)
		lefts = append(lefts, left)
		whole.runs = append(whole.runs, run)
		for k := len(lefts) - 1; k > 0 && lefts[k-1] > lefts[k]; k-- {
			lefts[k-1], lefts[k] = lefts[k], lefts[k-1]
			whole.runs[k-1], whole.runs[k] = whole.runs[k], whole.runs[k-1]
		}
	}
	if len(objects.objects) > 0 {
		ends := []uint32{uint32(len(u16))}
		one := [1]shapedLine{whole}
		objectRuns(layout, one[:], ends, spans, e.units, index)
		whole = one[0]
	}
	release(layout)
	objects.unpin()

	dropped := e.dropDottedCircles(&whole, text, 0)

	n := len(index) - 1
	starts := make([]int, len(clusters)+1)
	breaks := make([]bool, len(text)+1)
	trueW := make([]float32, len(clusters))
	for k, c := range clusters {
		u := min(starts[k]+int(c.length), n)
		starts[k+1] = u
		breaks[index[u]] = c.flags&(clusterCanWrapLineAfter|clusterIsNewline) != 0
		trueW[k] = c.width
	}
	for _, dc := range dropped {
		// Find the cluster containing rune dc.cluster.
		lo, hi := 0, len(clusters)
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if index[starts[mid+1]] <= dc.cluster {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo < len(trueW) {
			trueW[lo] = max(trueW[lo]-dc.advance, 0)
		}
	}
	if keepsAnyWords(style.Lang, spans) {
		keepWordsWhole(breaks, text, style.Lang, spans)
	}
	clusterIsMark := func(k int) bool {
		r := index[starts[k]]
		return r < len(text) && isMark(text[r])
	}
	after := func(k int) bool {
		u := starts[k+1]
		if u >= n || clusters[k].flags&clusterIsNewline != 0 {
			return true
		}
		return !clusterIsMark(k+1) && breakAt(breaks, index, u)
	}

	var ranges [][2]int
	for k0 := 0; k0 < len(clusters); {
		end := len(clusters)
		last := -1
		w := float32(0)
		for k := k0; k < len(clusters); {
			next := k + 1
			gw := trueW[k]
			for next < len(clusters) && clusterIsMark(next) && clusters[next-1].flags&clusterIsNewline == 0 {
				gw += trueW[next]
				next++
			}
			c := clusters[k]
			// Whitespace ending a line hangs past it.
			if k > k0 && c.flags&clusterIsWhitespace == 0 && w+gw > wrapAt {
				switch {
				case last > k0:
					end = last
				case !wholeWords:
					end = k
					for end < len(clusters) && clusters[end].flags&clusterIsWhitespace != 0 {
						end++
					}
				default:
					end = next
					for end < len(clusters) && !after(end-1) {
						end++
					}
				}
				break
			}
			w += gw
			if clusters[next-1].flags&clusterIsNewline != 0 {
				end = next
				break
			}
			if after(next - 1) {
				last = next
			}
			k = next
		}
		start, stop := index[starts[k0]], index[starts[end]]
		if stop <= start {
			break
		}
		ranges = append(ranges, [2]int{start, stop})
		k0 = end
	}
	if len(ranges) == 0 {
		return nil
	}
	same := len(ranges) == len(origLines)
	for i := 0; same && i < len(ranges); i++ {
		same = ranges[i][0] == origLines[i].start && ranges[i][1] == origLines[i].end
	}
	if same {
		return nil
	}
	if len(ranges) == 1 && ranges[0][0] == 0 && ranges[0][1] == len(text) {
		return []shapedLine{whole}
	}
	var out []shapedLine
	for _, rg := range ranges {
		line := e.shapeText(text[rg[0]:rg[1]], style, spansIn(spans, rg[0], rg[1]), 0, rtl, false)
		offsetLines(line, rg[0])
		out = append(out, line...)
	}
	return out
}

// Cluster metrics' flags.
const (
	clusterCanWrapLineAfter = 1 << iota
	clusterIsWhitespace
	clusterIsNewline
	clusterIsSoftHyphen
	clusterIsRightToLeft
)

// keepWords breaks text, which layout laid out in lines of metrics, at
// most wrapAt DIPs wide, into lines between words, where it is in a
// language that keeps them whole (keepWordsWhole) and DirectWrite broke a
// line within a word: as DirectWrite breaks lines, at the breaks it finds
// but those, a word too long for a line within it unless wholeWords. It
// shapes each line apart. It returns nil when every line of the layout
// ends where the language lets it.
func (e *dwrite) keepWords(layout uintptr, text []rune, style Style, spans []Span, wrapAt float32, rtl, wholeWords bool, metrics []dwLineMetrics, index []int) []shapedLine {
	var count uint32
	if hr := call(layout, layoutGetClusterMetrics, 0, 0, uintptr(unsafe.Pointer(&count))); failed(hr) && uint32(hr) != errNotSufficientBuffer || count == 0 {
		return nil
	}
	clusters := make([]dwClusterMetrics, count)
	if failed(call(layout, layoutGetClusterMetrics, uintptr(unsafe.Pointer(&clusters[0])), uintptr(count), uintptr(unsafe.Pointer(&count)))) {
		return nil
	}
	clusters = clusters[:count]
	n := len(index) - 1
	// The code unit each cluster starts at, and where DirectWrite may
	// break lines, by rune, but those the language takes out.
	starts := make([]int, len(clusters)+1)
	breaks := make([]bool, len(text)+1)
	for k, c := range clusters {
		u := min(starts[k]+int(c.length), n)
		starts[k+1] = u
		breaks[index[u]] = c.flags&(clusterCanWrapLineAfter|clusterIsNewline) != 0
	}
	if !keepWordsWhole(breaks, text, style.Lang, spans) {
		return nil
	}
	within := false
	u := 0
	for _, m := range metrics[:len(metrics)-1] {
		u += int(m.length)
		if u <= 0 || u >= n || !breakAt(breaks, index, u) {
			within = true
			break
		}
	}
	if !within {
		return nil
	}
	// after reports whether a line may break after cluster k.
	after := func(k int) bool {
		u := starts[k+1]
		return u >= n || clusters[k].flags&clusterIsNewline != 0 || breakAt(breaks, index, u)
	}
	var lines []shapedLine
	for k0 := 0; k0 < len(clusters); {
		end := len(clusters) // the cluster after the line
		last := -1           // the cluster after the last break in the line
		w := float32(0)
		for k := k0; k < len(clusters); k++ {
			c := clusters[k]
			// Whitespace ending a line hangs past it.
			if k > k0 && c.flags&clusterIsWhitespace == 0 && w+c.width > wrapAt {
				switch {
				case last > k0:
					end = last
				case !wholeWords:
					end = k
				default:
					// A word kept whole overflows the line.
					end = k
					for end < len(clusters) && !after(end-1) {
						end++
					}
				}
				break
			}
			w += c.width
			if c.flags&clusterIsNewline != 0 {
				end = k + 1
				break
			}
			if after(k) {
				last = k + 1
			}
		}
		start, stop := index[starts[k0]], index[starts[end]]
		if stop <= start {
			break
		}
		line := e.shape(text[start:stop], style, spansIn(spans, start, stop), 0, rtl, false)
		offsetLines(line, start)
		lines = append(lines, line...)
		k0 = end
	}
	return lines
}

// tabRuns adds to the runs DirectWrite drew of a layout of text a run for
// each tab it drew no glyph of: a run may cover a tab whose cluster has no
// glyph, its advance only showing in where the run's glyphs start, so a
// line starting with tabs would lose them and tabs would add nothing to a
// line's width. The run is the space glyph of the nearest drawn run's
// font, as wide as hit testing finds the tab.
func tabRuns(layout uintptr, u16 []uint16, runs []dwRun) []dwRun {
	if len(runs) == 0 || !slices.Contains(u16, '\t') {
		return runs
	}
	// The code units starting a cluster with a glyph: a run may cover a
	// tab whose cluster has none.
	drawn := make([]bool, len(u16))
	for _, r := range runs {
		if r.clusters == nil {
			for u := r.pos; u < r.pos+r.n && int(u) < len(drawn); u++ {
				drawn[u] = true
			}
		}
		for k, g := range r.clusters {
			if u := int(r.pos) + k; int(g) < len(r.glyphs) && (k == 0 || r.clusters[k-1] != g) && u < len(drawn) {
				drawn[u] = true
			}
		}
	}
	n := len(runs)
	for i, c := range u16 {
		if c != '\t' || drawn[i] {
			continue
		}
		near := &runs[0]
		for k := range runs[:n] {
			if d, best := distance(runs[k], uint32(i)), distance(*near, uint32(i)); d < best {
				near = &runs[k]
			}
		}
		space := uint32(' ')
		var id uint16
		call(near.face, faceGetGlyphIndices, uintptr(unsafe.Pointer(&space)), 1, uintptr(unsafe.Pointer(&id)))
		if id == 0 {
			continue
		}
		var x, y float32
		var hit dwHitTestMetrics
		call(layout, layoutHitTestTextPosition, uintptr(i), 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&hit)))
		runs = append(runs, dwRun{face: near.face, size: near.size, rtl: hit.bidiLevel&1 != 0, pos: uint32(i), n: 1,
			glyphs: []uint16{id}, advances: []float32{hit.width}, clusters: []uint16{0}})
	}
	return runs
}

// firstGlyphUnit returns the code unit of the run, from its start, whose
// cluster holds its first glyph.
func (r *dwRun) firstGlyphUnit() uint32 {
	for k, g := range r.clusters {
		if g == 0 {
			return uint32(k)
		}
	}
	return 0
}

// distance returns how many code units lie between a run and code unit i.
func distance(r dwRun, i uint32) uint32 {
	switch {
	case i < r.pos:
		return r.pos - i
	case i >= r.pos+r.n:
		return i - (r.pos + r.n) + 1
	}
	return 0
}

// typeset applies a style's letter spacing and OpenType features to a text
// layout of text, and the styles of its spans to their ranges, keeping its
// inline objects in objects.
func (e *dwrite) typeset(objects *layoutObjects, layout uintptr, style Style, spans []Span, text []rune) {
	// The code unit of each rune, and a DWRITE_TEXT_RANGE of runes, passed
	// in a register.
	units := growTo(e.units, len(text)+1)
	e.units = units
	units[0] = 0
	for i, r := range text {
		units[i+1] = units[i] + 1
		if r >= 0x10000 {
			units[i+1]++
		}
	}
	textRange := func(from, to int) uintptr {
		return uintptr(units[from]) | uintptr(units[to]-units[from])<<32
	}
	all := textRange(0, len(text))
	e.weightAxes(layout, style, spans, text, textRange)
	e.spacing(layout, style.LetterSpacing, false, all)
	e.typography(layout, style.Features, all)
	from := 0
	for _, sp := range spans {
		to := max(from, min(sp.End, len(text)))
		r := textRange(from, to)
		from = to
		if r>>32 == 0 {
			continue
		}
		if sp.Family != "" {
			family, custom := e.family(sp.Family)
			name := utf16z(family)
			call(layout, layoutSetFontCollection, e.collection(custom), r)
			call(layout, layoutSetFontFamilyName, uintptr(unsafe.Pointer(&name[0])), r)
			runtime.KeepAlive(name)
		}
		if sp.Weight > 0 {
			call(layout, layoutSetFontWeight, uintptr(min(sp.Weight, 999)), r)
		}
		if sp.Italic {
			call(layout, layoutSetFontStyle, fontStyleItalic, r)
		} else if sp.Upright {
			// Upright in an italic text: the format's style is italic.
			call(layout, layoutSetFontStyle, fontStyleNormal, r)
		}
		if sp.Size > 0 {
			method[func(this uintptr, size float32, r uintptr) uintptr](layout, layoutSetFontSize)(layout, sp.Size, r)
		}
		e.spacing(layout, sp.LetterSpacing, sp.SpacingSet, r)
		e.typography(layout, sp.Features, r)
	}
	// The runes in other languages than the format's: those of spans, and
	// Han characters in a language that does not write them, which keep
	// the user's locale.
	for _, run := range langRuns(text, style.Lang, spans) {
		name := e.localeName(run.lang)
		call(layout, layoutSetLocaleName, uintptr(unsafe.Pointer(&name[0])), textRange(run.start, run.end))
		runtime.KeepAlive(name)
	}
	// Han characters left in the user's locale take the first of the
	// user's languages that writes them, when the locale does not (#1454),
	// read the first time a text has some (#1479).
	if !e.hanRead || e.han != nil {
		if runs := userHanRuns(text, style.Lang, spans); len(runs) > 0 {
			if han := e.userHan(); han != nil {
				for _, run := range runs {
					call(layout, layoutSetLocaleName, uintptr(unsafe.Pointer(&han[0])), textRange(run.start, run.end))
				}
			}
		}
	}
	setObjects(objects, layout, spans, units)
}

// weightAxes gives the runes that a variable font draws at a weight none
// of its named instances has (dwFace.axis) that weight as the value of
// its weight axis, which DirectWrite instances the font at. Only those
// runes: the axis's value takes part in matching too, and families
// without the axis match a weight differently with it, the fallback's
// among them (Yu Gothic UI's 650 would draw its Semilight, 350, rather
// than its Bold).
func (e *dwrite) weightAxes(layout uintptr, style Style, spans []Span, text []rune, textRange func(from, to int) uintptr) {
	faceOf := func(list string, weight int, italic bool) dwFace {
		family, custom := e.family(list)
		return e.face(family, custom, weight, italic)
	}
	type segment struct {
		from, to, weight int
		face             dwFace
	}
	base := segment{weight: style.weight(), face: faceOf(style.Family, style.weight(), style.Italic)}
	var segments []segment
	add := func(sg segment) {
		if sg.face.axis && sg.to > sg.from {
			segments = append(segments, sg)
		}
	}
	from := 0
	for _, sp := range spans {
		to := max(from, min(sp.End, len(text)))
		sg := base
		if sp.Family != "" || sp.Weight > 0 || sp.Italic || sp.Upright {
			list := cmp.Or(sp.Family, style.Family)
			if sp.Weight > 0 {
				sg.weight = min(sp.Weight, 999)
			}
			sg.face = faceOf(list, sg.weight, sp.style(style).Italic)
		}
		sg.from, sg.to = from, to
		add(sg)
		from = to
	}
	base.from, base.to = from, len(text)
	add(base)
	if len(segments) == 0 {
		return
	}
	l4 := queryInterface(layout, &iidIDWriteTextLayout4) // Windows 10 1803
	if l4 == 0 {
		return
	}
	defer release(l4)
	for _, sg := range segments {
		// The runes the face has a glyph for, which it draws.
		runes := make([]uint32, sg.to-sg.from)
		for i, r := range text[sg.from:sg.to] {
			runes[i] = uint32(r)
		}
		glyphs := make([]uint16, len(runes))
		if failed(call(sg.face.face, faceGetGlyphIndices, uintptr(unsafe.Pointer(&runes[0])), uintptr(len(runes)), uintptr(unsafe.Pointer(&glyphs[0])))) {
			continue
		}
		v := weightAxis(sg.weight)
		for i := 0; i < len(glyphs); {
			if glyphs[i] == 0 {
				i++
				continue
			}
			j := i + 1
			for j < len(glyphs) && glyphs[j] != 0 {
				j++
			}
			call(l4, layout4SetFontAxisValues, uintptr(unsafe.Pointer(&v)), 1, textRange(sg.from+i, sg.from+j))
			i = j
		}
	}
}

// spacing adds letter spacing to a range of a text layout, or, set, makes
// it that of the range, zero included.
func (e *dwrite) spacing(layout uintptr, spacing float32, set bool, r uintptr) {
	if spacing == 0 && !set {
		return
	}
	// IDWriteTextLayout1 came with Windows 8.
	if l1 := queryInterface(layout, &iidIDWriteTextLayout1); l1 != 0 {
		method[func(this uintptr, leading, trailing, minAdvance float32, r uintptr) uintptr](l1, layout1SetCharacterSpacing)(l1, 0, spacing, 0, r)
		release(l1)
	}
}

// typography sets OpenType features over a range of a text layout.
func (e *dwrite) typography(layout uintptr, list string, r uintptr) {
	fs := features(list)
	if len(fs) == 0 {
		return
	}
	var typography uintptr
	if failed(call(e.factory, factoryCreateTypography, uintptr(unsafe.Pointer(&typography)))) {
		return
	}
	defer release(typography)
	for _, f := range fs {
		// DWRITE_FONT_FEATURE{nameTag, parameter}, the tag in the byte order
		// of DWRITE_MAKE_OPENTYPE_TAG.
		tag := uint32(f.tag[0]) | uint32(f.tag[1])<<8 | uint32(f.tag[2])<<16 | uint32(f.tag[3])<<24
		call(typography, typographyAddFontFeature, uintptr(tag)|uintptr(f.value)<<32)
	}
	call(layout, layoutSetTypography, typography, r)
}

// run positions the glyphs of a run of a layout of u16 whose origin, on
// the right for a right-to-left run, is at x, in visual order, and returns
// them with the left of the run's advances. DirectWrite gives the glyphs of
// a run in logical order, those of a right-to-left run from the right. A
// tab's glyph has no advance of its own, its stop moving the origin of
// what follows, which a run's pen cannot see: its place and width are
// those hit testing finds.
func (e *dwrite) run(layout uintptr, u16 []uint16, r dwRun, x float32, index []int) (shapedRun, float32) {
	f := e.fontOf(r.face, r.size, false, false)
	// The glyphs last until the next layout, which takes them into its lines.
	out := shapedRun{font: f, start: index[r.pos], end: index[r.pos+r.n], glyphs: e.glyphRoom(len(r.glyphs))}
	// The code unit starting the cluster of each glyph.
	e.firsts = slices.Grow(e.firsts[:0], len(r.glyphs))[:len(r.glyphs)]
	first := e.firsts
	clear(first)
	for k := 0; k < len(r.clusters); {
		g0 := int(r.clusters[k])
		k1 := k + 1
		for k1 < len(r.clusters) && int(r.clusters[k1]) == g0 {
			k1++
		}
		g1 := len(r.glyphs)
		if k1 < len(r.clusters) {
			g1 = int(r.clusters[k1])
		}
		for g := g0; g < min(g1, len(first)); g++ {
			first[g] = uint32(k)
		}
		k = k1
	}
	pen := x
	for i, id := range r.glyphs {
		var off dwGlyphOffset
		if r.offsets != nil {
			off = r.offsets[i]
		}
		gf, gid := f, uint32(id)
		if f.color && len(r.clusters) > 0 {
			k := first[i]
			end := k + 1
			for int(end) < len(r.clusters) && r.clusters[end] == r.clusters[k] {
				end++
			}
			if c := u16[r.pos+k : r.pos+end]; !emojiCluster(c) {
				alone := (i == 0 || first[i-1] != k) && (i+1 == len(first) || first[i+1] != k)
				gf, gid = e.textGlyph(r, c, gid, r.advances[i], alone)
			}
		}
		g := Glyph{Font: gf, ID: gid, Advance: r.advances[i], Y: -off.ascenderOffset, Cluster: index[r.pos+first[i]], RTL: r.rtl}
		if u := r.pos + first[i]; !r.rtl && int(u) < len(u16) && u16[u] == '\t' && (i == 0 || first[i-1] != first[i]) {
			var tx, ty float32
			var hit dwHitTestMetrics
			call(layout, layoutHitTestTextPosition, uintptr(u), 0, uintptr(unsafe.Pointer(&tx)), uintptr(unsafe.Pointer(&ty)), uintptr(unsafe.Pointer(&hit)))
			pen, g.Advance = hit.left, hit.width
		}
		if r.rtl {
			pen -= g.Advance
			g.X = pen - off.advanceOffset
		} else {
			g.X = pen + off.advanceOffset
			pen += g.Advance
		}
		out.glyphs[i] = g
	}
	if r.rtl {
		// From the left, as Pango and Core Text give them: the pen
		// stopped at the run's left.
		for i, j := 0, len(out.glyphs)-1; i < j; i, j = i+1, j-1 {
			out.glyphs[i], out.glyphs[j] = out.glyphs[j], out.glyphs[i]
		}
		return out, pen
	}
	return out, x
}

// settings reads the system's settings for text once: the rendering
// parameters DirectWrite makes of them (gamma, contrast, ClearType level,
// pixel geometry) and how the system smooths fonts.
func (e *dwrite) settings() {
	if e.settingsRead {
		return
	}
	e.settingsRead = true
	e.clearLevel = 1
	if failed(call(e.factory, factoryCreateRenderingParams, uintptr(unsafe.Pointer(&e.params)))) {
		e.params = 0
		return
	}
	gamma := method[func(uintptr) float32](e.params, paramsGetGamma)(e.params)
	contrast := method[func(uintptr) float32](e.params, paramsGetEnhancedContrast)(e.params)
	gray := contrast
	if p1 := queryInterface(e.params, &iidIDWriteRendParams1); p1 != 0 {
		gray = method[func(uintptr) float32](p1, params1GetGrayscaleEnhancedContrast)(p1)
		release(p1)
	}
	e.clearLevel = method[func(uintptr) float32](e.params, paramsGetClearTypeLevel)(e.params)
	geometry := call(e.params, paramsGetPixelGeometry)
	e.text = scene.TextParams{GammaRatios: scene.GammaRatios(gamma), Contrast: gray, SubpixelContrast: contrast}
	e.bgr = geometry == pixelGeometryBGR
	var smooth int32
	var kind uint32
	procSystemParams.Call(spiGetFontSmoothing, 0, uintptr(unsafe.Pointer(&smooth)), 0)
	procSystemParams.Call(spiGetFontSmoothingType, 0, uintptr(unsafe.Pointer(&kind)), 0)
	e.aliased = smooth == 0 || call(e.params, paramsGetRenderingMode) == renderingModeAliased
	e.clearType = !e.aliased && kind == feFontSmoothingClearType && geometry != pixelGeometryFlat
}

func (e *dwrite) textParams() (scene.TextParams, bool) {
	e.settings()
	if e.aliased {
		return scene.TextParams{}, false
	}
	return e.text, e.clearType
}

// mode returns the rendering mode and grid fitting DirectWrite recommends
// for a font at scale pixels per DIP, as Direct2D draws it with: from
// Windows 10, with natural symmetric rendering downsampled at high
// resolutions (IDWriteFontFace3).
func (e *dwrite) mode(f *Font, scale float32) (mode, gridFit uintptr) {
	if e.aliased {
		return renderingModeAliased, gridFitModeDefault
	}
	mode, gridFit = renderingModeNaturalSymmetric, gridFitModeDefault
	face, index := uintptr(0), 0
	if e.factory3 != 0 {
		face, index = queryInterface(f.native, &iidIDWriteFontFace3), face3GetRecommendedRenderingMode
	}
	if face == 0 {
		face, index = queryInterface(f.native, &iidIDWriteFontFace2), face2GetRecommendedRenderingMode
	}
	if face == 0 {
		return mode, gridFit
	}
	defer release(face)
	var m, g uint32
	hr := method[func(this uintptr, size, dpiX, dpiY float32, transform uintptr, sideways int32, threshold, measuring, params uintptr, mode, gridFit *uint32) uintptr](face, index)(
		face, f.Size, 96*scale, 96*scale, 0, 0, outlineThresholdAntialiased, measuringModeNatural, e.params, &m, &g)
	if failed(hr) || m == 0 {
		return mode, gridFit
	}
	// Glyph run analyses draw no outlines, which large text recommends.
	if m == renderingModeOutline {
		m = renderingModeNaturalSymmetric
	}
	return uintptr(m), uintptr(g)
}

// positions are those DirectWrite rasterizes glyphs at in their rendering
// mode, the nearest to the pen: six a pixel for ClearType, eight in
// natural, four in natural symmetric and two in downsampled rendering, and
// whole pixels in aliased and GDI rendering.
func (e *dwrite) positions(f *Font, scale float32, subpixel bool) (int, bool) {
	e.settings()
	mode, _ := e.mode(f, scale)
	switch {
	case mode == renderingModeAliased || mode == renderingModeGDIClassic || mode == renderingModeGDINatural:
		return 1, true
	case subpixel && e.clearType:
		return 6, true
	case mode == renderingModeNatural:
		return 8, true
	case mode == renderingModeDownsampled:
		return 2, true
	}
	return 4, true
}

// decorate places underlines and strikethroughs as Direct2D draws a text
// layout's, run by run along their advances: an underline at its font's
// offset, rounded to whole pixels, from the baseline DirectWrite snaps, a
// strikethrough at its offset from the baseline as laid out, both as thick
// as the font says, with their edges where Direct2D's eight samples across
// and down a pixel put them.
func (e *dwrite) decorate(r decoRange) []Stroke {
	s := r.scale
	base := r.baseline() * s
	var out []Stroke
	r.runs(func(f *Font, i, j int) {
		x0, x1 := r.span(i, j)
		var top, thick float32
		if r.d == Underline {
			top = e.baseline(base) + float32(math.Round(float64(-f.underlineTop*s)))
			thick = f.underlineThick * s
		} else {
			top = base - f.strikeTop*s
			thick = f.strikeThick * s
		}
		out = append(out, Stroke{X0: eighths((r.x + x0) * s), X1: eighths((r.x + x1) * s), Top: eighths(top), Bottom: eighths(top + thick)})
	})
	return out
}

// eighths moves an edge to where Direct2D's coverage puts it: rasterizing
// with eight samples across and down each pixel, at (k+0.5)/8.
func eighths(v float32) float32 { return float32(math.Ceil(float64(v)*8-0.5)) / 8 }

// baseline is the nearest whole pixel, where DirectWrite snaps baselines.
func (e *dwrite) baseline(y float32) float32 { return nearest(y) }

func (e *dwrite) glyph(f *Font, id uint32, scale, dx float32, _ Shade, subpixel bool) bitmap {
	return e.hinted(f, id, scale, dx, subpixel, true)
}

// usesIntegerPPEM reads bit 3 of the flags in the OpenType head table.
// Glyph rasterization holds the System lock, so each Font checks it once.
func (f *Font) usesIntegerPPEM() bool {
	if !f.checkedPPEM {
		f.checkedPPEM = true
		const headTag = 'h' | 'e'<<8 | 'a'<<16 | 'd'<<24
		var data *[18]byte
		var size, exists uint32
		var tableContext uintptr
		if !failed(call(f.native, faceTryGetFontTable, headTag, uintptr(unsafe.Pointer(&data)),
			uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&tableContext)), uintptr(unsafe.Pointer(&exists)))) && exists != 0 {
			f.integerPPEM = data != nil && size >= 18 && data[17]&(1<<3) != 0
			call(f.native, faceReleaseFontTable, tableContext)
		}
	}
	return f.integerPPEM
}

// unhintedGlyph draws glyphs for scaled text without fitting to the
// pixel grid. For fonts such as Segoe UI, DirectWrite still rounds the
// pixels per em. Rasterize at roughly twice the requested size and
// downsample by the exact ratio. The extra resolution keeps pixel
// coverage when the glyph falls between pixels (#2713).
func (e *dwrite) unhintedGlyph(f *Font, id uint32, scale, dx float32, _ Shade, subpixel bool) bitmap {
	return e.hinted(f, id, scale, dx, subpixel, false)
}

// hinted is glyph, grid fitted as DirectWrite recommends if hint, else
// not at all (with IDWriteFactory2, from Windows 8.1).
func (e *dwrite) hinted(f *Font, id uint32, scale, dx float32, subpixel, hint bool) bitmap {
	e.settings()
	index := uint16(id)
	var advance float32
	run := dwGlyphRun{fontFace: f.native, fontEmSize: f.Size * scale, glyphCount: 1, glyphIndices: &index, glyphAdvances: &advance}
	if shifts, ok := f.data.(cellShifts); ok {
		dx += shifts[id] * scale
	}
	if f.color {
		if b, ok := e.colorGlyph(&run, dx); ok {
			return b
		}
	}
	mode, gridFit := e.mode(f, scale)
	ratio := float64(1)
	if !hint && mode != renderingModeAliased {
		gridFit = gridFitModeDisabled
		em := float64(run.fontEmSize)
		if ppem := math.Round(2 * em); ppem >= 1 && f.usesIntegerPPEM() {
			ratio = em / ppem
			run.fontEmSize = float32(ppem)
			dx /= float32(ratio)
		}
	}
	subpixel = subpixel && e.clearType
	var b bitmap
	if plain := e.plainFace(f.native); plain != 0 && mode != renderingModeAliased {
		run.fontFace = plain
		b = e.embolden(&run, dx, mode, gridFit, subpixel)
	} else {
		b = e.rasterize(&run, dx, 0, mode, gridFit, subpixel)
	}
	return b.scaleCoverage(ratio)
}

// simulationBold is DWRITE_FONT_SIMULATIONS_BOLD.
const simulationBold = 1

// plainFace returns the face of a font whose bold DirectWrite simulates,
// without the simulation; 0 for other faces, and before Windows 10 1803.
func (e *dwrite) plainFace(face uintptr) uintptr {
	sim := call(face, faceGetSimulations)
	if sim&simulationBold == 0 {
		return 0
	}
	if p, ok := e.plain[face]; ok {
		return p
	}
	var plain uintptr
	if f5 := queryInterface(face, &iidIDWriteFontFace5); f5 != 0 {
		n := uint32(call(f5, face5GetFontAxisValueCount))
		values := make([]axisValue, max(n, 1))
		var res uintptr
		if !failed(call(f5, face5GetFontAxisValues, uintptr(unsafe.Pointer(&values[0])), uintptr(n))) &&
			!failed(call(f5, face5GetFontResource, uintptr(unsafe.Pointer(&res)))) && res != 0 {
			if failed(call(res, resourceCreateFontFace, sim&^simulationBold, uintptr(unsafe.Pointer(&values[0])), uintptr(n), uintptr(unsafe.Pointer(&plain)))) {
				plain = 0
			}
			release(res)
		}
		release(f5)
	}
	// The key stays the face's own: a face freed could give its address to
	// another.
	call(face, comAddRef)
	e.plain[face] = plain
	return plain
}

// embolden rasterizes a run of a plain face as bold: thicker by a 50th of
// the em, as much as DirectWrite's simulation widens advances, across and
// down alike. DirectWrite's own thickens only vertical strokes at text
// sizes, and thins strokes whose contours overlap others, as those of
// fonts instanced from variable ones do.
func (e *dwrite) embolden(run *dwGlyphRun, dx float32, mode, gridFit uintptr, subpixel bool) bitmap {
	t := run.fontEmSize / 50
	if t <= 0 {
		return e.rasterize(run, dx, 0, mode, gridFit, subpixel)
	}
	y0 := -t / 2
	if t < 1 {
		return lighten(
			e.rasterize(run, dx, y0, mode, gridFit, subpixel),
			e.rasterize(run, dx+t, y0, mode, gridFit, subpixel),
			e.rasterize(run, dx+t/2, 0, mode, gridFit, subpixel),
			e.rasterize(run, dx, y0+t, mode, gridFit, subpixel),
			e.rasterize(run, dx+t, y0+t, mode, gridFit, subpixel),
		)
	}
	// Beyond one pixel of thickening, tile the [0, t] x [-t/2, t/2] span by
	// dilating fractional rasterizations over integer pixel shifts so large
	// sizes stay solid without ghosting.
	r0 := int(t)
	f := t - float32(r0)
	r5 := int(t - 0.5)
	var bs [5]bitmap
	n := 0
	bs[n] = dilateBitmap(e.rasterize(run, dx, y0, mode, gridFit, subpixel), r0, r0)
	n++
	if f > 0 {
		bs[n] = dilateBitmap(e.rasterize(run, dx+f, y0, mode, gridFit, subpixel), r0, r0)
		n++
		bs[n] = dilateBitmap(e.rasterize(run, dx, y0+f, mode, gridFit, subpixel), r0, r0)
		n++
		bs[n] = dilateBitmap(e.rasterize(run, dx+f, y0+f, mode, gridFit, subpixel), r0, r0)
		n++
	}
	if f != 0.5 {
		bs[n] = dilateBitmap(e.rasterize(run, dx+0.5, y0+0.5, mode, gridFit, subpixel), r5, r5)
		n++
	}
	return lighten(bs[:n]...)
}

// dilateBitmap returns the per-pixel maximum of b shifted by every integer
// offset (kx, ky) with 0 <= kx <= dx and 0 <= ky <= dy.
func dilateBitmap(b bitmap, dx, dy int) bitmap {
	if dx < 0 {
		dx = 0
	}
	if dy < 0 {
		dy = 0
	}
	if (dx == 0 && dy == 0) || len(b.pix) == 0 || b.w == 0 || b.h == 0 {
		return b
	}
	n := 1
	if b.subpixel {
		n = 4
	}
	w, h := b.w+dx, b.h+dy
	tmp := make([]byte, n*w*b.h)
	for y := range b.h {
		srcRow := b.pix[n*y*b.w : n*(y+1)*b.w]
		dstRow := tmp[n*y*w : n*(y+1)*w]
		for k := range dx + 1 {
			to := dstRow[n*k:]
			for i, v := range srcRow {
				to[i] = max(to[i], v)
			}
		}
	}
	if dy == 0 {
		return bitmap{left: b.left, top: b.top, w: w, h: b.h, pix: tmp, subpixel: b.subpixel}
	}
	out := make([]byte, n*w*h)
	rowBytes := n * w
	for y := range b.h {
		srcRow := tmp[y*rowBytes : (y+1)*rowBytes]
		for k := range dy + 1 {
			to := out[(y+k)*rowBytes:]
			for i, v := range srcRow {
				to[i] = max(to[i], v)
			}
		}
	}
	return bitmap{left: b.left, top: b.top, w: w, h: h, pix: out, subpixel: b.subpixel}
}

// lighten returns the greater coverage of non-empty bitmaps of a kind at
// each pixel.
func lighten(bs ...bitmap) bitmap {
	var first bitmap
	count := 0
	var left, top, right, bottom int
	for _, m := range bs {
		if len(m.pix) == 0 || m.w == 0 || m.h == 0 {
			continue
		}
		if count == 0 {
			first = m
			left, top, right, bottom = m.left, m.top, m.left+m.w, m.top+m.h
		} else {
			left = min(left, m.left)
			top = min(top, m.top)
			right = max(right, m.left+m.w)
			bottom = max(bottom, m.top+m.h)
		}
		count++
	}
	if count == 0 {
		return bitmap{}
	}
	if count == 1 {
		return first
	}
	n := 1
	if first.subpixel {
		n = 4
	}
	out := bitmap{left: left, top: top, w: right - left, h: bottom - top, subpixel: first.subpixel}
	out.pix = make([]byte, n*out.w*out.h)
	for _, m := range bs {
		if len(m.pix) == 0 || m.w == 0 || m.h == 0 {
			continue
		}
		for y := range m.h {
			to := out.pix[n*((y+m.top-top)*out.w+m.left-left):]
			for i, v := range m.pix[n*y*m.w : n*(y+1)*m.w] {
				to[i] = max(to[i], v)
			}
		}
	}
	return out
}

// rasterize returns the coverage of a run drawn at (x, y).
func (e *dwrite) rasterize(run *dwGlyphRun, x, y float32, mode, gridFit uintptr, subpixel bool) bitmap {
	a, r, ok := e.analyzeAs(run, x, y, mode, gridFit, subpixel)
	if !ok {
		return bitmap{}
	}
	defer release(a)
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	if subpixel {
		pix := e.subpixels(a, r)
		if pix == nil {
			return bitmap{}
		}
		return bitmap{left: int(r.left), top: int(r.top), w: w, h: h, pix: pix, subpixel: true}
	}
	alpha := e.alpha(a, r)
	if alpha == nil {
		return bitmap{}
	}
	return bitmap{left: int(r.left), top: int(r.top), w: w, h: h, pix: alpha}
}

// scaleCoverage resizes a mask around the glyph origin, counting the
// fraction of each destination pixel covered by each source pixel.
func (b bitmap) scaleCoverage(ratio float64) bitmap {
	if ratio == 1 || b.w == 0 || b.h == 0 {
		return b
	}
	left := int(math.Floor(float64(b.left) * ratio))
	top := int(math.Floor(float64(b.top) * ratio))
	right := int(math.Ceil(float64(b.left+b.w) * ratio))
	bottom := int(math.Ceil(float64(b.top+b.h) * ratio))
	w, h := right-left, bottom-top
	channels := 1
	if b.subpixel {
		channels = 4
	}
	pix := make([]byte, w*h*channels)
	xmin, ymin, xmax, ymax := w, h, 0, 0
	for y := range h {
		y0 := float64(top+y)/ratio - float64(b.top)
		y1 := float64(top+y+1)/ratio - float64(b.top)
		for x := range w {
			x0 := float64(left+x)/ratio - float64(b.left)
			x1 := float64(left+x+1)/ratio - float64(b.left)
			var sum [4]float64
			for sy := max(0, int(math.Floor(y0))); sy < min(b.h, int(math.Ceil(y1))); sy++ {
				wy := min(y1, float64(sy+1)) - max(y0, float64(sy))
				for sx := max(0, int(math.Floor(x0))); sx < min(b.w, int(math.Ceil(x1))); sx++ {
					wx := min(x1, float64(sx+1)) - max(x0, float64(sx))
					i := (sy*b.w + sx) * channels
					for c := range channels {
						sum[c] += float64(b.pix[i+c]) * wx * wy
					}
				}
			}
			i := (y*w + x) * channels
			ink := byte(0)
			for c := range channels {
				a := byte(min(255, sum[c]*ratio*ratio+0.5))
				pix[i+c] = a
				ink |= a
			}
			if ink != 0 {
				xmin, ymin = min(xmin, x), min(ymin, y)
				xmax, ymax = max(xmax, x+1), max(ymax, y+1)
			}
		}
	}
	if xmin >= xmax {
		return bitmap{}
	}
	// The analysis can include transparent padding. Off-grid resampling
	// can add another empty row or column, so keep only the ink bounds.
	row := (xmax - xmin) * channels
	for y := ymin; y < ymax; y++ {
		i := (y*w + xmin) * channels
		copy(pix[(y-ymin)*row:], pix[i:i+row])
	}
	return bitmap{left: left + xmin, top: top + ymin, w: xmax - xmin, h: ymax - ymin,
		pix: pix[:(ymax-ymin)*row], subpixel: b.subpixel}
}

// join: Direct2D draws the glyphs of a run from its glyph cache, each in
// turn.
func (e *dwrite) join() bool { return false }

// subpixels returns the ClearType coverage of an analyzed run's pixels in
// r, red, green, blue and their mean for each, at the system's ClearType
// level: none (0) is the mean of the three.
func (e *dwrite) subpixels(a uintptr, r dwRect) []byte {
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	n := 3 * w * h
	if cap(e.scratch) < n {
		e.scratch = make([]byte, n)
	}
	buf := e.scratch[:n]
	if failed(call(a, glyphsCreateAlphaTexture, textureClearType3x1, uintptr(unsafe.Pointer(&r)), uintptr(unsafe.Pointer(&buf[0])), uintptr(n))) {
		return nil
	}
	out := make([]byte, 4*w*h)
	level := min(max(e.clearLevel, 0), 1)
	for i := range w * h {
		c := buf[3*i : 3*i+3]
		if e.bgr {
			c = []byte{c[2], c[1], c[0]}
		}
		mean := (float32(c[0]) + float32(c[1]) + float32(c[2])) / 3
		for k := range 3 {
			out[4*i+k] = uint8(mean + (float32(c[k])-mean)*level + 0.5)
		}
		out[4*i+3] = uint8(mean + 0.5)
	}
	return out
}

// isThin reports whether a face is of a family whose strokes are too thin
// for antialiasing, which Direct2D gives more contrast: those Windows
// Terminal lists, digitized from typewriters' typeballs.
func (e *dwrite) isThin(face uintptr) bool {
	t, ok := e.thin[face]
	if ok {
		return t
	}
	var font, fam, strs uintptr
	if !failed(call(e.system, collectionGetFontFromFace, face, uintptr(unsafe.Pointer(&font)))) {
		if !failed(call(font, fontGetFontFamily, uintptr(unsafe.Pointer(&fam)))) {
			if !failed(call(fam, familyGetFamilyNames, uintptr(unsafe.Pointer(&strs)))) {
				switch englishName(strs) {
				case "Courier New", "Fixed Miriam Transparent", "Miriam Fixed", "Rod", "Rod Transparent", "Simplified Arabic Fixed":
					t = true
				}
				release(strs)
			}
			release(fam)
		}
		release(font)
	}
	e.thin[face] = t
	return t
}

// emojiCluster reports whether a cluster of code units drawn with a color
// font is an emoji, drawn in color, or text, drawn in the text's color, as
// UTS #51 presents it and Core Text and Ghostty draw it: a variation
// selector says which, else the default presentation of its first
// character. Characters with emoji presentation are the regional
// indicators, flags in pairs, and some East Asian Wide ones: UAX #11 gives
// them all W, and a symbol presented as text, such as ⏺, is narrow.
// DirectWrite's fallback picks Segoe UI Emoji for either.
func emojiCluster(u16 []uint16) bool {
	for _, c := range u16 {
		switch c {
		case 0xFE0E:
			return false
		case 0xFE0F:
			return true
		}
	}
	r := rune(u16[0])
	if utf16.IsSurrogate(r) && len(u16) > 1 {
		r = utf16.DecodeRune(r, rune(u16[1]))
	}
	return r >= 0x1F1E6 && r <= 0x1F1FF || width.LookupRune(r).Kind() == width.EastAsianWide
}

// textGlyph returns the font and glyph that draw glyph id of a run of a
// color font, of a cluster c presented as text (emojiCluster), alone when
// it is the cluster's only glyph: Segoe UI Symbol's glyph of the cluster's
// character, as Windows has that monochrome font for most symbols Segoe UI
// Emoji draws in color, else id's outline in monochrome. The glyph keeps
// the advance the run laid it out with, cell, and Segoe UI Symbol's,
// narrower, draws in the middle of it (cellShifts).
func (e *dwrite) textGlyph(r dwRun, c []uint16, id uint32, cell float32, alone bool) (*Font, uint32) {
	if alone && e.hasSystem("Segoe UI Symbol") {
		ch := uint32(c[0])
		if utf16.IsSurrogate(rune(ch)) && len(c) > 1 {
			ch = uint32(utf16.DecodeRune(rune(ch), rune(c[1])))
		}
		var sid uint16
		if sf := e.font(Style{Family: "Segoe UI Symbol", Size: r.size}); sf != nil {
			call(sf.native, faceGetGlyphIndices, uintptr(unsafe.Pointer(&ch)), 1, uintptr(unsafe.Pointer(&sid)))
			if sid != 0 {
				f := e.fontOf(sf.native, r.size, false, true)
				shifts := f.data.(cellShifts)
				if _, ok := shifts[uint32(sid)]; !ok {
					var gm dwGlyphMetrics
					var fm dwFontMetrics
					call(f.native, faceGetMetrics, uintptr(unsafe.Pointer(&fm)))
					shift := float32(0)
					if !failed(call(f.native, faceGetDesignGlyphMetrics, uintptr(unsafe.Pointer(&sid)), 1, uintptr(unsafe.Pointer(&gm)), 0)) {
						w := float32(gm.advanceWidth) * r.size / float32(max(fm.designUnitsPerEm, 1))
						shift = max(cell-w, 0) / 2
					}
					shifts[uint32(sid)] = shift
				}
				return f, uint32(sid)
			}
		}
	}
	return e.fontOf(r.face, r.size, true, false), id
}

// isColor reports whether a font face has color glyphs.
func isColor(face uintptr) bool {
	f2 := queryInterface(face, &iidIDWriteFontFace2)
	if f2 == 0 {
		return false
	}
	defer release(f2)
	return call(f2, face2IsColorFont) != 0
}

// analyze returns the grayscale glyph run analysis of a run drawn at
// (x, y), in natural symmetric rendering, and the bounds of its pixels.
func (e *dwrite) analyze(run *dwGlyphRun, x, y float32) (uintptr, dwRect, bool) {
	mode := uintptr(renderingModeNaturalSymmetric)
	if e.aliased {
		mode = renderingModeAliased
	}
	return e.analyzeAs(run, x, y, mode, gridFitModeDefault, false)
}

// analyzeAs returns the glyph run analysis of a run drawn at (x, y) in a
// rendering mode and grid fitting, with ClearType if clearType, and the
// bounds of its pixels.
func (e *dwrite) analyzeAs(run *dwGlyphRun, x, y float32, mode, gridFit uintptr, clearType bool) (uintptr, dwRect, bool) {
	var a uintptr
	var hr uintptr
	if e.factory2 != 0 {
		antialias := uintptr(antialiasModeGrayscale)
		if clearType {
			antialias = antialiasModeClearType
		}
		// IDWriteFactory3 takes the rendering modes of Windows 10 too.
		f, index := e.factory2, factory2CreateGlyphRunAnalysis
		if e.factory3 != 0 {
			f, index = e.factory3, factory3CreateGlyphRunAnalysis
		}
		hr = method[func(this uintptr, run *dwGlyphRun, transform, rendering, measuring, gridFit, antialias uintptr, x, y float32, out *uintptr) uintptr](f, index)(
			f, run, 0, mode, measuringModeNatural, gridFit, antialias, x, y, &a)
	} else {
		hr = method[func(this uintptr, run *dwGlyphRun, pixelsPerDip float32, transform, rendering, measuring uintptr, x, y float32, out *uintptr) uintptr](e.factory, factoryCreateGlyphRunAnalysis)(
			e.factory, run, 1, 0, mode, measuringModeNatural, x, y, &a)
	}
	if failed(hr) || a == 0 {
		return 0, dwRect{}, false
	}
	var r dwRect
	if failed(call(a, glyphsGetAlphaTextureBound, e.texture(mode, clearType), uintptr(unsafe.Pointer(&r)))) || r.right <= r.left || r.bottom <= r.top {
		release(a)
		return 0, dwRect{}, false
	}
	return a, r, true
}

// texture returns the kind of texture a glyph run analysis gives: aliased
// in aliased rendering, ClearType's three values a pixel for ClearType,
// and otherwise, with IDWriteFactory2, grayscale coverage. Without it
// analyses give ClearType only, which alpha averages.
func (e *dwrite) texture(mode uintptr, clearType bool) uintptr {
	if mode == renderingModeAliased || e.factory2 != 0 && !clearType {
		return textureAliased1x1
	}
	return textureClearType3x1
}

// alpha returns the coverage of an analyzed run's pixels in r.
func (e *dwrite) alpha(a uintptr, r dwRect) []byte {
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	out := make([]byte, w*h)
	if e.factory2 != 0 || e.aliased {
		if failed(call(a, glyphsCreateAlphaTexture, textureAliased1x1, uintptr(unsafe.Pointer(&r)), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)))) {
			return nil
		}
		return out
	}
	n := 3 * w * h
	if cap(e.scratch) < n {
		e.scratch = make([]byte, n)
	}
	buf := e.scratch[:n]
	if failed(call(a, glyphsCreateAlphaTexture, textureClearType3x1, uintptr(unsafe.Pointer(&r)), uintptr(unsafe.Pointer(&buf[0])), uintptr(n))) {
		return nil
	}
	for i := range out {
		out[i] = uint8((uint16(buf[3*i]) + uint16(buf[3*i+1]) + uint16(buf[3*i+2]) + 1) / 3)
	}
	return out
}

// colorGlyph draws a glyph of a color font layer by layer, or reports
// that it has no color.
func (e *dwrite) colorGlyph(run *dwGlyphRun, dx float32) (bitmap, bool) {
	if e.factory2 == 0 {
		return bitmap{}, false
	}
	var layers uintptr
	hr := method[func(this uintptr, x, y float32, run *dwGlyphRun, desc, measuring, transform, palette uintptr, out *uintptr) uintptr](e.factory2, factory2TranslateColorGlyphRun)(
		e.factory2, dx, 0, run, 0, measuringModeNatural, 0, 0, &layers)
	if failed(hr) || layers == 0 {
		return bitmap{}, false
	}
	defer release(layers)
	type layer struct {
		r     dwRect
		alpha []byte
		color [4]float32
	}
	var ls []layer
	var box dwRect
	for {
		var more int32
		if failed(call(layers, colorRunsMoveNext, uintptr(unsafe.Pointer(&more)))) || more == 0 {
			break
		}
		var cr *dwColorGlyphRun
		if failed(call(layers, colorRunsGetCurrentRun, uintptr(unsafe.Pointer(&cr)))) || cr == nil {
			break
		}
		a, r, ok := e.analyze(&cr.glyphRun, cr.baselineOriginX, cr.baselineOriginY)
		if !ok {
			continue
		}
		alpha := e.alpha(a, r)
		release(a)
		if alpha == nil {
			continue
		}
		c := cr.runColor
		if cr.paletteIndex == paletteIndexForeground {
			c = [4]float32{0, 0, 0, 1}
		}
		if len(ls) == 0 {
			box = r
		} else {
			box = dwRect{min(box.left, r.left), min(box.top, r.top), max(box.right, r.right), max(box.bottom, r.bottom)}
		}
		ls = append(ls, layer{r, alpha, c})
	}
	if len(ls) == 0 {
		return bitmap{}, true
	}
	w, h := int(box.right-box.left), int(box.bottom-box.top)
	pix := make([]byte, 4*w*h)
	for _, l := range ls {
		lw := int(l.r.right - l.r.left)
		for y := range int(l.r.bottom - l.r.top) {
			row := (y+int(l.r.top-box.top))*w + int(l.r.left-box.left)
			for x := range lw {
				cov := float32(l.alpha[y*lw+x]) / 255 * l.color[3]
				if cov == 0 {
					continue
				}
				p := pix[4*(row+x):]
				for c := range 3 {
					p[c] = uint8(l.color[c]*cov*255 + float32(p[c])*(1-cov) + 0.5)
				}
				p[3] = uint8(cov*255 + float32(p[3])*(1-cov) + 0.5)
			}
		}
	}
	return bitmap{left: int(box.left), top: int(box.top), w: w, h: h, pix: pix, color: true}, true
}

func (e *dwrite) register(data []byte, family string) error {
	if e.factory5 == 0 {
		return errors.New("mygo: adding fonts needs Windows 10 version 1703 or later")
	}
	if len(data) == 0 {
		return errors.New("mygo: no font data")
	}
	if e.loader == 0 {
		var loader uintptr
		if hr := call(e.factory5, factory5CreateInMemoryFontFileLoader, uintptr(unsafe.Pointer(&loader))); failed(hr) {
			return fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
		}
		if hr := call(e.factory, factoryRegisterFontFileLoader, loader); failed(hr) {
			release(loader)
			return fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
		}
		e.loader = loader
	}
	// With an owner, the loader keeps a pointer to the data rather than
	// a copy of it (fontData).
	owner := keepFontData(data)
	var file uintptr
	if hr := call(e.loader, loaderCreateInMemoryFontFileReference, e.factory, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), owner, uintptr(unsafe.Pointer(&file))); failed(hr) {
		return fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
	}
	set, err := e.fileSet(file)
	if err != nil {
		release(file)
		return err
	}
	var names []string
	if one, err := e.collectionOf(set); err == nil {
		names = familyNames(one)
		release(one)
	}
	if len(names) == 0 {
		release(set)
		release(file)
		return errors.New("mygo: cannot add font: not a font DirectWrite reads")
	}
	// A family the app gives holds only the files registered under it, as
	// on macOS: their faces again, under it rather than their own family,
	// unless it is their own (#1224).
	font := appFont{file: file, names: names, gave: names}
	alias := names[0]
	if family != "" {
		font.gave = []string{family}
	}
	if family != "" && !strings.EqualFold(family, names[0]) {
		alias = family
		if a, ok := e.aliases[strings.ToLower(family)]; ok {
			alias = a
		}
		if font.given = givenFaces(set, alias); len(font.given) == 0 {
			release(set)
			release(file)
			return errors.New("mygo: cannot add font under another family name")
		}
	}
	release(set)
	coll, err := e.newCollection(append(e.app, font))
	if err != nil {
		for _, f := range font.given {
			release(f.ref)
		}
		release(file)
		return err
	}
	e.app = append(e.app, font)
	release(e.custom)
	e.custom = coll
	for _, name := range names {
		e.aliases[strings.ToLower(name)] = name
	}
	// Lists may draw with the app's fonts now.
	clear(e.picks)
	if family != "" {
		e.aliases[strings.ToLower(family)] = alias
		// Listed under the name the app gave it, which is the one it uses.
		e.names = append(e.names, family)
	} else {
		e.names = append(e.names, names...)
	}
	for k, f := range e.formats {
		if k.custom {
			release(f)
			delete(e.formats, k)
		}
	}
	for k := range e.faces {
		if k.custom {
			delete(e.faces, k)
		}
	}
	return nil
}

// fontData is the owner of the data of the fonts engines register, for
// their in-memory loaders to read in place: without an owner, a loader
// copies the data, and each engine has a loader of its own, as each
// Tester's has, so a font took its size again in every Tester (#1902).
// The data stays where it is, pinned for the process (pinFontData), and
// owner is the IUnknown each loader holds while it reads it: a COM object
// of Go whose methods are created once (callbacks are never freed), which
// counts its references but never lets go of the data.
var fontData struct {
	mu    sync.Mutex
	vtbl  [3]uintptr
	owner fontOwner
}

type fontOwner struct {
	vtbl *[3]uintptr
	refs atomic.Int64
}

// keepFontData pins data for the process and returns the owner of it to
// give DirectWrite.
func keepFontData(data []byte) uintptr {
	pinFontData(data)
	fontData.mu.Lock()
	defer fontData.mu.Unlock()
	if fontData.owner.vtbl == nil {
		fontData.vtbl = [3]uintptr{
			syscall.NewCallback(fontOwnerQueryInterface),
			syscall.NewCallback(fontOwnerAddRef),
			syscall.NewCallback(fontOwnerRelease),
		}
		fontData.owner.vtbl = &fontData.vtbl
	}
	return uintptr(unsafe.Pointer(&fontData.owner))
}

func fontOwnerQueryInterface(this, iid, out uintptr) uintptr {
	if *(*guid)(ptr(iid)) == iidIUnknown {
		fontOwnerAddRef(this)
		*(*uintptr)(ptr(out)) = this
		return 0
	}
	*(*uintptr)(ptr(out)) = 0
	return errNoInterface
}

func fontOwnerAddRef(this uintptr) uintptr {
	return uintptr(uint32((*fontOwner)(ptr(this)).refs.Add(1)))
}

func fontOwnerRelease(this uintptr) uintptr {
	return uintptr(uint32((*fontOwner)(ptr(this)).refs.Add(-1)))
}

// newCollection returns a font collection of the app's fonts.
func (e *dwrite) newCollection(fonts []appFont) (uintptr, error) {
	set, err := e.newFontSet(fonts)
	if err != nil {
		return 0, err
	}
	defer release(set)
	return e.collectionOf(set)
}

// fileSet returns a font set of the faces of a font file.
func (e *dwrite) fileSet(file uintptr) (uintptr, error) {
	var builder, set uintptr
	if hr := call(e.factory5, factory5CreateFontSetBuilder, uintptr(unsafe.Pointer(&builder))); failed(hr) {
		return 0, fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
	}
	defer release(builder)
	if hr := call(builder, builderAddFontFile, file); failed(hr) {
		return 0, fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
	}
	if hr := call(builder, builderCreateFontSet, uintptr(unsafe.Pointer(&set))); failed(hr) {
		return 0, fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
	}
	return set, nil
}

// newFontSet returns a font set of the app's fonts: each under its own
// families, but for those the app gives other fonts, and again under the
// family the app gave it. So a family the app gives holds only the files
// it gave it, and the faces of a family that declare the same weight, as
// Selawik's Light and Semilight, are told apart whichever the app
// registers first (#1224).
func (e *dwrite) newFontSet(fonts []appFont) (uintptr, error) {
	taken := map[string]bool{}
	for _, f := range fonts {
		for _, name := range f.gave {
			taken[strings.ToLower(name)] = true
		}
	}
	var builder, set uintptr
	if hr := call(e.factory5, factory5CreateFontSetBuilder, uintptr(unsafe.Pointer(&builder))); failed(hr) {
		return 0, fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
	}
	defer release(builder)
	var own []givenFace // faces under the own families a font keeps
	defer func() {
		for _, f := range own {
			release(f.ref)
		}
	}()
	add := func(given []givenFace) error {
		for _, f := range given {
			props := make([]dwFontProperty, len(f.props))
			for i, p := range f.props {
				props[i] = dwFontProperty{p.id, &utf16z(p.value)[0], &utf16z(p.locale)[0]}
			}
			hr := call(builder, builderAddFontFaceReference, f.ref, uintptr(unsafe.Pointer(&props[0])), uintptr(len(props)))
			runtime.KeepAlive(props)
			if failed(hr) {
				return fmt.Errorf("mygo: cannot add font under another family name (HRESULT %#08x)", uint32(hr))
			}
		}
		return nil
	}
	for _, f := range fonts {
		gave := func(name string) bool {
			return slices.ContainsFunc(f.gave, func(g string) bool { return strings.EqualFold(g, name) })
		}
		keep := slices.DeleteFunc(slices.Clone(f.names), func(name string) bool { return taken[strings.ToLower(name)] && !gave(name) })
		if len(keep) == len(f.names) {
			if hr := call(builder, builderAddFontFile, f.file); failed(hr) {
				return 0, fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
			}
		} else if len(keep) > 0 {
			one, err := e.fileSet(f.file)
			if err != nil {
				return 0, err
			}
			for _, name := range keep {
				faces := givenFaces(one, name)
				own = append(own, faces...)
				if err := add(faces); err != nil {
					release(one)
					return 0, err
				}
			}
			release(one)
		}
		if err := add(f.given); err != nil {
			return 0, err
		}
	}
	if hr := call(builder, builderCreateFontSet, uintptr(unsafe.Pointer(&set))); failed(hr) {
		return 0, fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
	}
	return set, nil
}

// collectionOf returns the font collection of a font set.
func (e *dwrite) collectionOf(set uintptr) (uintptr, error) {
	var coll uintptr
	if hr := call(e.factory5, factory3CreateFontCollectionFromFontSet, set, uintptr(unsafe.Pointer(&coll))); failed(hr) {
		return 0, fmt.Errorf("mygo: cannot add font (HRESULT %#08x)", uint32(hr))
	}
	return coll, nil
}

// givenFaces returns the faces of a font set under a family the app gives
// them: each with its own properties, its weight, stretch and style among
// them, but for its family names, which are family.
func givenFaces(set uintptr, family string) []givenFace {
	var out []givenFace
	for i := range uint32(call(set, setGetFontCount)) {
		var ref uintptr
		if failed(call(set, setGetFontFaceReference, uintptr(i), uintptr(unsafe.Pointer(&ref)))) {
			continue
		}
		f := givenFace{ref: ref}
		for id := uint32(propertyWWSFamilyName); id <= propertyTypographicFaceName; id++ {
			switch id {
			case propertyWWSFamilyName, propertyTypographicFamilyName, propertyWin32FamilyName:
				f.props = append(f.props, fontProperty{id, family, "en-us"})
				continue
			}
			var exists int32
			var strs uintptr
			if failed(call(set, setGetPropertyValues, uintptr(i), uintptr(id), uintptr(unsafe.Pointer(&exists)), uintptr(unsafe.Pointer(&strs)))) || strs == 0 {
				continue // as the typographic face name before Windows 10 1709
			}
			for j := range uint32(call(strs, stringsGetCount)) {
				f.props = append(f.props, fontProperty{id,
					localizedString(strs, j, stringsGetStringLength, stringsGetString),
					localizedString(strs, j, stringsGetLocaleNameLength, stringsGetLocaleName)})
			}
			release(strs)
		}
		out = append(out, f)
	}
	return out
}

// appFamilies lists the families of the app's fonts, monospaced when
// their regular font in the app's collection is.
func (e *dwrite) appFamilies() []FontFamily {
	if len(e.names) == 0 {
		return nil
	}
	mono := map[string]bool{} // by the family's own name
	for _, f := range collectionFamilies(e.custom) {
		mono[f.Name] = f.Monospaced
	}
	out := make([]FontFamily, len(e.names))
	for i, name := range e.names {
		out[i] = FontFamily{Name: name, Monospaced: mono[e.aliases[strings.ToLower(name)]]}
	}
	return out
}

// systemFamilies lists the system collection's families, which hold none
// of the app's, monospaced when their regular font IDWriteFont1 (Windows 8
// and later) calls so: DirectWrite's shared factory is thread-safe.
func (e *dwrite) systemFamilies() func() []FontFamily {
	coll := e.system
	if coll == 0 {
		return nil
	}
	call(coll, comAddRef)
	return func() []FontFamily {
		defer release(coll)
		return collectionFamilies(coll)
	}
}

// familyNames returns the English names of a collection's families.
func familyNames(coll uintptr) []string {
	var names []string
	eachFamily(coll, func(fam uintptr, name string) { names = append(names, name) })
	return names
}

// collectionFamilies returns the families of a collection, by their
// English names.
func collectionFamilies(coll uintptr) []FontFamily {
	var out []FontFamily
	eachFamily(coll, func(fam uintptr, name string) {
		out = append(out, FontFamily{Name: name, Monospaced: monospaced(fam)})
	})
	return out
}

// eachFamily calls fn with each family of a collection and its English
// name.
func eachFamily(coll uintptr, fn func(fam uintptr, name string)) {
	if coll == 0 {
		return
	}
	n := uint32(call(coll, collectionGetFontFamilyCount))
	for i := range n {
		var fam, strs uintptr
		if failed(call(coll, collectionGetFontFamily, uintptr(i), uintptr(unsafe.Pointer(&fam)))) {
			continue
		}
		if !failed(call(fam, familyGetFamilyNames, uintptr(unsafe.Pointer(&strs)))) {
			if name := englishName(strs); name != "" {
				fn(fam, name)
			}
			release(strs)
		}
		release(fam)
	}
}

// monospaced reports whether a family's regular font is monospaced.
func monospaced(fam uintptr) bool {
	var font uintptr
	if failed(call(fam, familyGetFirstMatchingFont, 400, fontStretchNormal, dwStyle(false), uintptr(unsafe.Pointer(&font)))) {
		return false
	}
	defer release(font)
	font1 := queryInterface(font, &iidIDWriteFont1)
	if font1 == 0 {
		return false
	}
	defer release(font1)
	return call(font1, font1IsMonospacedFont) != 0
}

// englishName returns the English name of localized strings, or their
// first.
func englishName(strs uintptr) string {
	var index uint32
	var exists int32
	en := utf16z("en-us")
	call(strs, stringsFindLocaleName, uintptr(unsafe.Pointer(&en[0])), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&exists)))
	if exists == 0 {
		index = 0
	}
	return localizedString(strs, index, stringsGetStringLength, stringsGetString)
}

// localizedString returns a string of localized strings, or its locale
// name, by the methods of its length and of it.
func localizedString(strs uintptr, index uint32, length, get int) string {
	var n uint32
	if failed(call(strs, length, uintptr(index), uintptr(unsafe.Pointer(&n)))) {
		return ""
	}
	buf := make([]uint16, n+1)
	if failed(call(strs, get, uintptr(index), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))) {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func (e *dwrite) fontCount() int { return len(e.fonts) }

// forgetFonts lets go of the Fonts made so far; the faces of the families
// stay. The Fonts' references to their faces go with them, once nothing
// refers to them (releaseFonts).
func (e *dwrite) forgetFonts() {
	clear(e.fonts)
	clear(e.ascii)
	clear(e.wholes)
	clear(e.wrapFonts)
	for face, plain := range e.plain {
		release(face)
		release(plain)
	}
	clear(e.plain)
	for face := range e.circles {
		release(face)
	}
	clear(e.circles)
	e.dropShapingBufs(true)
	e.dropScratch()
}

// releaseFonts releases the faces of the Fonts nothing refers to.
func (e *dwrite) releaseFonts() { e.releaseDead(release) }

// close releases what the engine holds of DirectWrite once its System is
// unreachable (engineCloser): its text formats, font fallbacks, faces and
// rendering parameters, the app's fonts it registered with their
// collection and loader, which it unregisters, the system's collection
// and its references to the factory, which DirectWrite shares.
func (e *dwrite) close() {
	e.forgetFonts()
	e.closeFonts(release)
	for _, f := range e.formats {
		release(f)
	}
	clear(e.formats)
	for _, fb := range e.fallbacks {
		release(fb)
	}
	clear(e.fallbacks)
	for _, face := range e.faces {
		release(face.face)
	}
	clear(e.faces)
	release(e.params)
	release(e.custom)
	for _, f := range e.app {
		release(f.file)
		for _, g := range f.given {
			release(g.ref)
		}
	}
	e.app = nil
	if e.loader != 0 {
		call(e.factory, factoryUnregisterFontFileLoader, e.loader)
		release(e.loader)
	}
	release(e.system)
	for _, f := range []uintptr{e.factory5, e.factory3, e.factory2, e.factory} {
		release(f)
	}
	e.params, e.custom, e.loader, e.system = 0, 0, 0, 0
	e.factory, e.factory2, e.factory3, e.factory5 = 0, 0, 0, 0
}

// fontTable returns a copy of f's table tagged tag, nil if it has none
// (tableReader).
func (e *dwrite) fontTable(f *Font, tag uint32) []byte {
	var data *byte
	var size, exists uint32
	var tableContext uintptr
	// DirectWrite's tags are little-endian.
	if failed(call(f.native, faceTryGetFontTable, uintptr(bits.ReverseBytes32(tag)), uintptr(unsafe.Pointer(&data)),
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&tableContext)), uintptr(unsafe.Pointer(&exists)))) || exists == 0 {
		return nil
	}
	defer call(f.native, faceReleaseFontTable, tableContext)
	if data == nil || size == 0 {
		return nil
	}
	return append([]byte(nil), unsafe.Slice(data, size)...)
}
