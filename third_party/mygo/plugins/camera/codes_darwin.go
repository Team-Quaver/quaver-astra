//go:build darwin && !ios

package camera

import (
	_ "embed"
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Vision on macOS, through purego: ImageIO decodes the image at most codeSide
// pixels a side (CGImageSourceCreateThumbnailAtIndex), and a
// VNImageRequestHandler performs a VNDetectBarcodesRequest for QR codes on it.
// The frameworks load, and the selectors register, on the first call: an app
// that imports the plugin and never reads a code does none of it.

// barcodesRevision2 is VNDetectBarcodesRequestRevision2.
const barcodesRevision2 = 2

// Vision's error codes (VNErrorCode) for an image it can't read.
const (
	vnErrorInvalidFormat = 2
	vnErrorInvalidImage  = 13
)

// probeImage is a QR code (testdata/one.png) that Vision must read: the first
// image read reads it first, to choose how to read the rest (see choose).
//
//go:embed testdata/one.png
var probeImage []byte

var vision struct {
	once     sync.Once
	err      error
	poolPush uintptr
	poolPop  uintptr
	cf       struct {
		dataCreate  func(alloc uintptr, bytes unsafe.Pointer, length int) uintptr
		release     func(obj uintptr)
		source      func(data, options uintptr) uintptr
		count       func(source uintptr) uintptr
		properties  func(source, index, options uintptr) uintptr
		thumbnail   func(source, index, options uintptr) uintptr
		image       func(source, index, options uintptr) uintptr
		imageWidth  func(image uintptr) uintptr
		imageHeight func(image uintptr) uintptr
	}
	// The constants, NSStrings and a CFBoolean.
	qr, errorDomain, pixelWidth, pixelHeight, maxPixelSize, fromImageAlways, subsample, boolTrue objc.ID
	sel                                                                                          struct {
		alloc, init, release, retain, dictionary, dictionaryObjects, number, arrayObject, initImage, symbologies,
		perform, results, count, objectAt, payload, description, domain, code, isEqual, objectFor, integerValue,
		utf8, utf8Length, respondsTo, setRevision, setCPUOnly, setDevice, isKind objc.SEL
	}

	// The way chosen by the first image read: its once runs on a locked
	// thread, in an autorelease pool.
	way   sync.Once
	cpu   objc.ID // CoreML's CPU device (macOS 14+), retained for good, or 0
	stage objc.ID // VNComputeStageMain (macOS 14+), or 0
	vnLib uintptr
	onCPU bool // read on the CPU, with the second revision
}

var errVisionAbsent = errors.New("camera: Vision is not available")

// variable reads the object an exported variable of a library holds.
func variable(lib uintptr, name string) objc.ID {
	p, err := purego.Dlsym(lib, name)
	if err != nil {
		return 0
	}
	return **(**objc.ID)(unsafe.Pointer(&p))
}

func loadVision() error {
	vision.once.Do(func() {
		vision.err = errVisionAbsent
		open := func(path string) uintptr {
			lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				return 0
			}
			return lib
		}
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		cg := open("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
		io := open("/System/Library/Frameworks/ImageIO.framework/ImageIO")
		fn := open("/System/Library/Frameworks/Foundation.framework/Foundation")
		vn := open("/System/Library/Frameworks/Vision.framework/Vision")
		libobjc := open("/usr/lib/libobjc.A.dylib")
		if cf == 0 || cg == 0 || io == 0 || fn == 0 || vn == 0 || libobjc == 0 {
			return
		}
		var err error
		if vision.poolPush, err = purego.Dlsym(libobjc, "objc_autoreleasePoolPush"); err != nil {
			return
		}
		if vision.poolPop, err = purego.Dlsym(libobjc, "objc_autoreleasePoolPop"); err != nil {
			return
		}
		f := &vision.cf
		purego.RegisterLibFunc(&f.dataCreate, cf, "CFDataCreate")
		purego.RegisterLibFunc(&f.release, cf, "CFRelease")
		purego.RegisterLibFunc(&f.source, io, "CGImageSourceCreateWithData")
		purego.RegisterLibFunc(&f.count, io, "CGImageSourceGetCount")
		purego.RegisterLibFunc(&f.properties, io, "CGImageSourceCopyPropertiesAtIndex")
		purego.RegisterLibFunc(&f.thumbnail, io, "CGImageSourceCreateThumbnailAtIndex")
		purego.RegisterLibFunc(&f.image, io, "CGImageSourceCreateImageAtIndex")
		purego.RegisterLibFunc(&f.imageWidth, cg, "CGImageGetWidth")
		purego.RegisterLibFunc(&f.imageHeight, cg, "CGImageGetHeight")
		for p, name := range map[*objc.ID]string{
			&vision.pixelWidth: "kCGImagePropertyPixelWidth", &vision.pixelHeight: "kCGImagePropertyPixelHeight",
			&vision.maxPixelSize:    "kCGImageSourceThumbnailMaxPixelSize",
			&vision.fromImageAlways: "kCGImageSourceCreateThumbnailFromImageAlways",
			&vision.subsample:       "kCGImageSourceSubsampleFactor",
		} {
			if *p = variable(io, name); *p == 0 {
				return
			}
		}
		vision.boolTrue = variable(cf, "kCFBooleanTrue")
		vision.qr = variable(vn, "VNBarcodeSymbologyQR")
		vision.errorDomain = variable(vn, "VNErrorDomain")
		if vision.boolTrue == 0 || vision.qr == 0 || vision.errorDomain == 0 || objc.GetClass("VNDetectBarcodesRequest") == 0 {
			return
		}
		vision.vnLib = vn
		sel := &vision.sel
		for p, name := range map[*objc.SEL]string{
			&sel.alloc: "alloc", &sel.init: "init", &sel.release: "release", &sel.retain: "retain",
			&sel.dictionary: "dictionary", &sel.dictionaryObjects: "dictionaryWithObjects:forKeys:count:",
			&sel.number: "numberWithInteger:", &sel.arrayObject: "arrayWithObject:",
			&sel.initImage: "initWithCGImage:options:", &sel.symbologies: "setSymbologies:",
			&sel.perform: "performRequests:error:", &sel.results: "results", &sel.count: "count",
			&sel.objectAt: "objectAtIndex:", &sel.payload: "payloadStringValue", &sel.description: "localizedDescription",
			&sel.domain: "domain", &sel.code: "code", &sel.isEqual: "isEqualToString:", &sel.objectFor: "objectForKey:",
			&sel.integerValue: "integerValue", &sel.utf8: "UTF8String", &sel.utf8Length: "lengthOfBytesUsingEncoding:",
			&sel.respondsTo: "respondsToSelector:", &sel.setRevision: "setRevision:", &sel.setCPUOnly: "setUsesCPUOnly:",
			&sel.setDevice: "setComputeDevice:forComputeStage:", &sel.isKind: "isKindOfClass:",
		} {
			*p = objc.RegisterName(name)
		}
		vision.err = nil
	})
	return vision.err
}

// visionJob is an image's bytes, copied into a CFData the job owns.
type visionJob struct{ data uintptr }

// supported says there is a system reader.
const supported = true

func prepare(data []byte) (job, error) {
	if err := loadVision(); err != nil {
		return nil, err
	}
	d := vision.cf.dataCreate(0, unsafe.Pointer(unsafe.SliceData(data)), len(data))
	runtime.KeepAlive(data)
	if d == 0 {
		return nil, errors.New("camera: no memory for the image")
	}
	return visionJob{d}, nil
}

func (j visionJob) drop() { vision.cf.release(j.data) }

// run reads the image on a locked thread, in an autorelease pool.
func (j visionJob) run() (texts []string, err error) {
	defer j.drop()
	inPool(func() {
		chooseWay()
		texts, err = readImage(j.data, vision.onCPU)
	})
	return texts, err
}

// inPool runs fn in an autorelease pool of a locked thread: a pool belongs to
// its thread.
func inPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(vision.poolPush)
	defer purego.SyscallN(vision.poolPop, pool)
	fn()
}

// chooseWay, once, finds CoreML's CPU device and reads probeImage to choose
// how every image is read: the later revisions' model wants the Neural
// Engine, and where there is none (the iOS simulator, as the iOS host knows; a
// virtual machine may be the same) the request fails with "Could not create
// inference context", or finds nothing. It runs in inPool.
func chooseWay() {
	vision.way.Do(func() {
		findCPU()
		d := vision.cf.dataCreate(0, unsafe.Pointer(unsafe.SliceData(probeImage)), len(probeImage))
		if d == 0 {
			return
		}
		defer vision.cf.release(d)
		vision.onCPU = choose(func(onCPU bool) ([]string, error) { return readImage(d, onCPU) })
	})
}

// choose reads the probe the default way, and on the CPU where that finds no
// code: the CPU's way is taken only where it reads the code. Where neither
// does, the default way stays, and each image's error is its own.
func choose(probe func(onCPU bool) ([]string, error)) (onCPU bool) {
	if texts, err := probe(false); err == nil && len(texts) > 0 {
		return false
	}
	texts, err := probe(true)
	return err == nil && len(texts) > 0
}

// findCPU finds CoreML's CPU device and Vision's main stage, to run a request
// on the CPU as macOS 14 and later ask (setComputeDevice:forComputeStage:);
// before them, usesCPUOnly does. It runs in inPool.
func findCPU() {
	stage := variable(vision.vnLib, "VNComputeStageMain")
	ml, err := purego.Dlopen("/System/Library/Frameworks/CoreML.framework/CoreML", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil || stage == 0 {
		return
	}
	all, err := purego.Dlsym(ml, "MLAllComputeDevices")
	class := objc.ID(objc.GetClass("MLCPUComputeDevice"))
	if err != nil || class == 0 {
		return
	}
	devices, _, _ := purego.SyscallN(all)
	if devices == 0 {
		return
	}
	sel := &vision.sel
	for i := range int(objc.Send[uint](objc.ID(devices), sel.count)) {
		d := objc.Send[objc.ID](objc.ID(devices), sel.objectAt, uint(i))
		if objc.Send[bool](d, sel.isKind, class) {
			vision.cpu = objc.Send[objc.ID](d, sel.retain)
			vision.stage = stage
			return
		}
	}
}

// decoded is the image in data as a CGImage, at most codeSide pixels a side,
// which the caller releases; ErrBadImage where ImageIO reads none, or one
// past the bounds (codes.go). Its size is read from its header first, and a
// larger image is decoded 2, 4 or 8 times smaller
// (kCGImageSourceSubsampleFactor, which JPEG, HEIF, TIFF and PNG but an
// interlaced one decode at that size): never whole, which a small file can
// claim 20,000 pixels a side for. Another is scaled down from whole, up to
// wholeMax. It runs in inPool.
func decoded(data uintptr) (uintptr, error) {
	f := &vision.cf
	src := f.source(data, 0)
	if src == 0 {
		return 0, ErrBadImage
	}
	defer f.release(src)
	if f.count(src) == 0 {
		return 0, ErrBadImage
	}
	props := f.properties(src, 0, 0)
	if props == 0 {
		return 0, ErrBadImage
	}
	sel := &vision.sel
	w := objc.Send[int](objc.Send[objc.ID](objc.ID(props), sel.objectFor, vision.pixelWidth), sel.integerValue)
	h := objc.Send[int](objc.Send[objc.ID](objc.ID(props), sel.objectFor, vision.pixelHeight), sel.integerValue)
	f.release(props)
	if w <= 0 || h <= 0 {
		return 0, ErrBadImage
	}
	if max(w, h) > sideMax || w*h > pixelsMax {
		return 0, errTooLarge
	}
	factor := 1
	for max(w, h)/factor > codeSide && factor < 8 {
		factor *= 2
	}
	nsNumber := objc.ID(objc.GetClass("NSNumber"))
	var opts objc.ID
	if factor > 1 {
		keys := [1]objc.ID{vision.subsample}
		values := [1]objc.ID{objc.Send[objc.ID](nsNumber, sel.number, factor)}
		opts = objc.Send[objc.ID](objc.ID(objc.GetClass("NSDictionary")), sel.dictionaryObjects,
			unsafe.Pointer(&values[0]), unsafe.Pointer(&keys[0]), uint(1))
	}
	// The image decodes when Vision reads it, at the size it says.
	img := f.image(src, 0, uintptr(opts))
	if img == 0 {
		return 0, ErrBadImage
	}
	if max(f.imageWidth(img), f.imageHeight(img)) <= codeSide {
		return img, nil
	}
	// A format ImageIO doesn't decode smaller: scaled down from whole.
	f.release(img)
	if w*h > wholeMax {
		return 0, errTooLarge
	}
	keys := [2]objc.ID{vision.fromImageAlways, vision.maxPixelSize}
	values := [2]objc.ID{vision.boolTrue, objc.Send[objc.ID](nsNumber, sel.number, codeSide)}
	opts = objc.Send[objc.ID](objc.ID(objc.GetClass("NSDictionary")), sel.dictionaryObjects,
		unsafe.Pointer(&values[0]), unsafe.Pointer(&keys[0]), uint(len(keys)))
	if img = f.thumbnail(src, 0, uintptr(opts)); img == 0 {
		return 0, ErrBadImage
	}
	return img, nil
}

// readImage reads the QR codes in the image in data, on the CPU with the
// second revision where onCPU is set. It runs in inPool.
func readImage(data uintptr, onCPU bool) ([]string, error) {
	img, err := decoded(data)
	if err != nil {
		return nil, err
	}
	defer vision.cf.release(img)
	sel := &vision.sel
	handler := objc.Send[objc.ID](objc.Send[objc.ID](objc.ID(objc.GetClass("VNImageRequestHandler")), sel.alloc), sel.initImage,
		img, objc.Send[objc.ID](objc.ID(objc.GetClass("NSDictionary")), sel.dictionary))
	if handler == 0 {
		return nil, ErrBadImage
	}
	defer objc.Send[objc.ID](handler, sel.release)
	return detect(handler, onCPU)
}

// detect performs one request for QR codes.
func detect(handler objc.ID, onCPU bool) ([]string, error) {
	sel := &vision.sel
	req := objc.Send[objc.ID](objc.Send[objc.ID](objc.ID(objc.GetClass("VNDetectBarcodesRequest")), sel.alloc), sel.init)
	if req == 0 {
		return nil, errVisionAbsent
	}
	defer objc.Send[objc.ID](req, sel.release)
	nsArray := objc.ID(objc.GetClass("NSArray"))
	objc.Send[objc.ID](req, sel.symbologies, objc.Send[objc.ID](nsArray, sel.arrayObject, vision.qr))
	if onCPU {
		objc.Send[objc.ID](req, sel.setRevision, uint(barcodesRevision2))
		if vision.cpu != 0 && objc.Send[bool](req, sel.respondsTo, sel.setDevice) {
			objc.Send[objc.ID](req, sel.setDevice, vision.cpu, vision.stage)
		} else {
			objc.Send[objc.ID](req, sel.setCPUOnly, true)
		}
	}
	var nsErr objc.ID
	if !objc.Send[bool](handler, sel.perform, objc.Send[objc.ID](nsArray, sel.arrayObject, req), unsafe.Pointer(&nsErr)) {
		if nsErr == 0 {
			return nil, errors.New("camera: Vision could not read the image")
		}
		err := errors.New("camera: " + goString(objc.Send[objc.ID](nsErr, sel.description)))
		if code := objc.Send[int](nsErr, sel.code); objc.Send[bool](objc.Send[objc.ID](nsErr, sel.domain), sel.isEqual, vision.errorDomain) &&
			(code == vnErrorInvalidFormat || code == vnErrorInvalidImage) {
			return nil, errors.Join(ErrBadImage, err)
		}
		return nil, err
	}

	results := objc.Send[objc.ID](req, sel.results)
	if results == 0 {
		return nil, nil
	}
	n := int(objc.Send[uint](results, sel.count))
	texts := make([]string, 0, n)
	for i := range n {
		obs := objc.Send[objc.ID](results, sel.objectAt, uint(i))
		if obs == 0 || !objc.Send[bool](obs, sel.respondsTo, sel.payload) {
			continue
		}
		// A code of bytes that aren't text has no string: it is left out, as
		// the camera's codes are.
		if s := objc.Send[objc.ID](obs, sel.payload); s != 0 {
			texts = append(texts, goString(s))
		}
	}
	return texts, nil
}

// nsUTF8StringEncoding is NSUTF8StringEncoding.
const nsUTF8StringEncoding = 4

// goString copies an NSString's UTF-8, NULs within it too.
func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[unsafe.Pointer](s, vision.sel.utf8)
	if p == nil {
		return ""
	}
	n := objc.Send[uint](s, vision.sel.utf8Length, uint(nsUTF8StringEncoding))
	return string(unsafe.Slice((*byte)(p), n))
}
