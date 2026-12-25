//go:build darwin && !ios

package permissionflow

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/l10n"
)

// macOS keeps the permissions in TCC, which the frameworks ask: the
// accessibility API (ApplicationServices), CoreGraphics for the screen and
// the input, AVFoundation for the microphone and the camera, EventKit for
// calendars and reminders, and CoreBluetooth. Their frameworks are loaded
// when a permission of theirs is first checked.

const (
	applicationServicesPath = "/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices"
	coreGraphicsPath        = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	coreFoundationPath      = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	avFoundationPath        = "/System/Library/Frameworks/AVFoundation.framework/AVFoundation"
	eventKitPath            = "/System/Library/Frameworks/EventKit.framework/EventKit"
	coreBluetoothPath       = "/System/Library/Frameworks/CoreBluetooth.framework/CoreBluetooth"
	appKitPath              = "/System/Library/Frameworks/AppKit.framework/AppKit"
	libObjCPath             = "/usr/lib/libobjc.A.dylib"

	settingsBundleID = "com.apple.systempreferences"

	// TCC's authorization statuses, as AVFoundation, EventKit and
	// CoreBluetooth number them.
	tccNotDetermined = 0
	tccRestricted    = 1
	tccDenied        = 2
	tccAuthorized    = 3

	ekEntityTypeEvent    = 0
	ekEntityTypeReminder = 1
)

var (
	coreOnce sync.Once
	coreErr  error

	axIsProcessTrustedWithOptions  func(options objc.ID) bool
	cgPreflightScreenCaptureAccess func() bool
	cgRequestScreenCaptureAccess   func() bool
	cgPreflightListenEventAccess   func() bool
	cgRequestListenEventAccess     func() bool
	cgWindowListCopyWindowInfo     func(option, relativeTo uint32) objc.ID
	cfRelease                      func(obj objc.ID)

	// Messages of the types that Guide sends 30 times a second, which
	// objc.Send would register anew each time.
	sendUint   func(obj objc.ID, s objc.SEL) uint
	sendInt    func(obj objc.ID, s objc.SEL) int
	sendFloat  func(obj objc.ID, s objc.SEL) float64
	sendString func(obj objc.ID, s objc.SEL) string

	poolPush, poolPop uintptr
	avMediaTypeAudio  objc.ID
	avMediaTypeVideo  objc.ID

	frameworks sync.Map // path → error of loading it

	macMajor, macMinor            int
	axPrompt, axTarget, axAllApps objc.ID
)

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func loadCore() error {
	coreOnce.Do(func() {
		libs := map[string]uintptr{}
		for _, path := range []string{applicationServicesPath, coreGraphicsPath, coreFoundationPath, appKitPath, libObjCPath} {
			h, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err != nil {
				coreErr = fmt.Errorf("permissionflow: %w", err)
				return
			}
			libs[path] = h
		}
		for _, f := range []struct {
			fn        any
			lib, name string
		}{
			{&axIsProcessTrustedWithOptions, applicationServicesPath, "AXIsProcessTrustedWithOptions"},
			{&cgPreflightScreenCaptureAccess, coreGraphicsPath, "CGPreflightScreenCaptureAccess"},
			{&cgRequestScreenCaptureAccess, coreGraphicsPath, "CGRequestScreenCaptureAccess"},
			{&cgPreflightListenEventAccess, coreGraphicsPath, "CGPreflightListenEventAccess"},
			{&cgRequestListenEventAccess, coreGraphicsPath, "CGRequestListenEventAccess"},
			{&cgWindowListCopyWindowInfo, coreGraphicsPath, "CGWindowListCopyWindowInfo"},
			{&cfRelease, coreFoundationPath, "CFRelease"},
		} {
			p, err := purego.Dlsym(libs[f.lib], f.name)
			if err != nil {
				coreErr = fmt.Errorf("permissionflow: missing %s (macOS 10.15 and later): %w", f.name, errors.ErrUnsupported)
				return
			}
			purego.RegisterFunc(f.fn, p)
		}
		msgSend, err := purego.Dlsym(libs[libObjCPath], "objc_msgSend")
		if err != nil {
			coreErr = fmt.Errorf("permissionflow: %w", err)
			return
		}
		purego.RegisterFunc(&sendUint, msgSend)
		purego.RegisterFunc(&sendInt, msgSend)
		purego.RegisterFunc(&sendFloat, msgSend)
		purego.RegisterFunc(&sendString, msgSend)
		poolPush, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPush")
		poolPop, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPop")
		withPool(func() {
			type osVersion struct{ Major, Minor, Patch int }
			info := class("NSProcessInfo").Send(sel("processInfo"))
			v := objc.Send[osVersion](info, sel("operatingSystemVersion"))
			macMajor, macMinor = v.Major, v.Minor
		})
		constant := func(name string) objc.ID {
			p, err := purego.Dlsym(libs[applicationServicesPath], name)
			if err != nil || p == 0 {
				return 0
			}
			return **(**objc.ID)(unsafe.Pointer(&p))
		}
		axPrompt = constant("kAXTrustedCheckOptionPrompt")
		if macOS273OrLater(macMajor, macMinor) {
			axTarget = constant("kAXTrustedCheckOptionTargetBundleIdentifier")
			axAllApps = constant("kAXTrustedCheckTargetAllApplications")
		}
	})
	return coreErr
}

// loadFramework loads the framework at path once, for its classes.
func loadFramework(path string) (uintptr, error) {
	type loaded struct {
		h   uintptr
		err error
	}
	if v, ok := frameworks.Load(path); ok {
		return v.(loaded).h, v.(loaded).err
	}
	h, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		err = fmt.Errorf("permissionflow: %w", err)
	}
	v, _ := frameworks.LoadOrStore(path, loaded{h, err})
	return v.(loaded).h, v.(loaded).err
}

func loadAVFoundation() error {
	h, err := loadFramework(avFoundationPath)
	if err != nil {
		return err
	}
	if avMediaTypeAudio == 0 {
		audio, err1 := purego.Dlsym(h, "AVMediaTypeAudio")
		video, err2 := purego.Dlsym(h, "AVMediaTypeVideo")
		if err1 != nil || err2 != nil {
			return fmt.Errorf("permissionflow: AVFoundation lacks its media types: %w", errors.ErrUnsupported)
		}
		avMediaTypeAudio = **(**objc.ID)(unsafe.Pointer(&audio))
		avMediaTypeVideo = **(**objc.ID)(unsafe.Pointer(&video))
	}
	return nil
}

// withPool runs fn in an autorelease pool, on one thread.
func withPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p, _, _ := purego.SyscallN(poolPush)
	defer purego.SyscallN(poolPop, p)
	fn()
}

func cstr(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

// nsString returns an autoreleased NSString.
func nsString(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), cstr(s))
}

func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return sendString(s, sel("UTF8String"))
}

const ungated = true

func title(p Permission, t string) string {
	if p == Accessibility && loadCore() == nil && macMajor >= 27 {
		if macOS273OrLater(macMajor, macMinor) {
			return guideMessages().Format(i18n.Locale(), "protection", nil)
		}
		return l10n.In(i18n.Locale()).PermissionDeviceControlAndDataAccess()
	}
	return t
}

// tccStatus converts a status of AVFoundation, EventKit or CoreBluetooth.
// EventKit's 4, write only, isn't the access asked for.
func tccStatus(v int) Status {
	switch v {
	case tccNotDetermined:
		return NotDetermined
	case tccRestricted:
		return Restricted
	case tccAuthorized:
		return Granted
	}
	return Denied
}

func granted(ok bool) Status {
	if ok {
		return Granted
	}
	return Denied
}

// Since macOS 27.3 a check without a target can succeed for access to a
// single app. Accessibility means control of the Mac, as on older systems.
// Asking also puts the caller in the + menu's Recently Requested section.
func accessibility(prompt bool) (Status, error) {
	all := macOS273OrLater(macMajor, macMinor)
	if all && (axTarget == 0 || axAllApps == 0) || prompt && axPrompt == 0 {
		return Unknown, errors.New("permissionflow: missing accessibility check options")
	}
	if !all && !prompt {
		return granted(axIsProcessTrustedWithOptions(0)), nil
	}
	var st Status
	withPool(func() {
		opts := class("NSMutableDictionary").Send(sel("dictionary"))
		if all {
			opts.Send(sel("setObject:forKey:"), axAllApps, axTarget)
		}
		if prompt {
			opts.Send(sel("setObject:forKey:"), class("NSNumber").Send(sel("numberWithBool:"), true), axPrompt)
		}
		st = granted(axIsProcessTrustedWithOptions(opts))
	})
	return st, nil
}

func check(p Permission) (st Status, err error) {
	if err := loadCore(); err != nil {
		return Unknown, err
	}
	switch p {
	case Accessibility:
		return accessibility(false)
	case ScreenRecording:
		return granted(cgPreflightScreenCaptureAccess()), nil
	case InputMonitoring:
		return granted(cgPreflightListenEventAccess()), nil
	case FullDiskAccess:
		return fullDiskAccess(), nil
	case Microphone, Camera:
		if err := loadAVFoundation(); err != nil {
			return Unknown, err
		}
		withPool(func() {
			st = tccStatus(objc.Send[int](class("AVCaptureDevice"), sel("authorizationStatusForMediaType:"), mediaType(p)))
		})
		return st, nil
	case Calendars, Reminders:
		if _, err := loadFramework(eventKitPath); err != nil {
			return Unknown, err
		}
		withPool(func() {
			st = tccStatus(objc.Send[int](class("EKEventStore"), sel("authorizationStatusForEntityType:"), entityType(p)))
		})
		return st, nil
	case Bluetooth:
		if _, err := loadFramework(coreBluetoothPath); err != nil {
			return Unknown, err
		}
		cb := class("CBManager")
		if cb == 0 || !objc.Send[bool](cb, sel("respondsToSelector:"), sel("authorization")) {
			return Unknown, nil
		}
		withPool(func() { st = tccStatus(objc.Send[int](cb, sel("authorization"))) })
		return st, nil
	}
	return Unknown, nil
}

func mediaType(p Permission) objc.ID {
	if p == Camera {
		return avMediaTypeVideo
	}
	return avMediaTypeAudio
}

func entityType(p Permission) int {
	if p == Reminders {
		return ekEntityTypeReminder
	}
	return ekEntityTypeEvent
}

// fullDiskAccess tries to read files that only apps with Full Disk Access
// read: TCC's own database of the user, then Safari's files.
func fullDiskAccess() Status {
	home, err := os.UserHomeDir()
	if err != nil {
		return Unknown
	}
	f, err := os.Open(filepath.Join(home, "Library/Application Support/com.apple.TCC/TCC.db"))
	if err == nil {
		f.Close()
		return Granted
	}
	if errors.Is(err, fs.ErrPermission) {
		return Denied
	}
	if _, err := os.ReadDir(filepath.Join(home, "Library/Safari")); err == nil {
		return Granted
	} else if errors.Is(err, fs.ErrPermission) {
		return Denied
	}
	return Unknown
}

// usageDescription checks that the app's Info.plist describes why it asks,
// as macOS ends apps in bundles that ask without. A program outside a
// bundle asks for the app that started it.
func usageDescription(keys ...string) error {
	var err error
	withPool(func() {
		b := class("NSBundle").Send(sel("mainBundle"))
		if !strings.HasSuffix(goString(b.Send(sel("bundlePath"))), ".app") {
			return
		}
		for _, k := range keys {
			if b.Send(sel("objectForInfoDictionaryKey:"), nsString(k)) == 0 {
				err = fmt.Errorf("%w: add %s to macos.infoPlist", ErrUsageDescription, k)
				return
			}
		}
	})
	return err
}

var (
	eventStore objc.ID // kept: a request dies with its store
	requestMu  sync.Mutex
)

func nsErrorText(nsErr objc.ID) error {
	if nsErr == 0 {
		return nil
	}
	var (
		domain string
		code   int
		desc   string
	)
	withPool(func() {
		domain = goString(nsErr.Send(sel("domain")))
		code = objc.Send[int](nsErr, sel("code"))
		desc = goString(nsErr.Send(sel("localizedDescription")))
	})
	switch {
	case domain != "" && desc != "":
		return fmt.Errorf("permissionflow: %s (%s code %d)", desc, domain, code)
	case domain != "":
		return fmt.Errorf("permissionflow: request failed (%s code %d)", domain, code)
	case desc != "":
		return fmt.Errorf("permissionflow: %s", desc)
	default:
		return errors.New("permissionflow: request failed")
	}
}

func request(ctx context.Context, p Permission) (Status, error) {
	st, err := check(p)
	if err != nil {
		return st, err
	}
	switch p {
	case Accessibility:
		if st == Granted {
			return st, nil
		}
		return accessibility(true)
	case ScreenRecording:
		if st == Granted {
			return st, nil
		}
		return granted(cgRequestScreenCaptureAccess()), nil
	case InputMonitoring:
		if st == Granted {
			return st, nil
		}
		return granted(cgRequestListenEventAccess()), nil
	}
	if st != NotDetermined {
		return st, nil
	}
	switch p {
	case Microphone, Camera:
		key := "NSMicrophoneUsageDescription"
		if p == Camera {
			key = "NSCameraUsageDescription"
		}
		if err := usageDescription(key); err != nil {
			return st, err
		}
		done := make(chan error, 1)
		blk := objc.NewBlock(func(objc.Block, bool) {
			select {
			case done <- nil:
			default:
			}
		})
		withPool(func() {
			class("AVCaptureDevice").Send(sel("requestAccessForMediaType:completionHandler:"), mediaType(p), blk)
		})
		// The framework copies the block; drop our reference now so cancellation
		// does not need to keep a goroutine waiting to release it.
		blk.Release()
		return waitRequest(ctx, st, done, func() (Status, error) { return check(p) })
	case Calendars, Reminders:
		modern := objc.Send[bool](class("EKEventStore"), sel("instancesRespondToSelector:"), sel("requestFullAccessToEventsWithCompletion:"))
		keys := []string{"NSCalendarsUsageDescription"}
		if p == Reminders {
			keys = []string{"NSRemindersUsageDescription"}
		}
		if modern {
			keys[0] = strings.Replace(keys[0], "UsageDescription", "FullAccessUsageDescription", 1)
		}
		if err := usageDescription(keys...); err != nil {
			return st, err
		}
		done := make(chan error, 1)
		blk := objc.NewBlock(func(_ objc.Block, ok bool, nsErr objc.ID) {
			var reqErr error
			if !ok && nsErr != 0 {
				reqErr = nsErrorText(nsErr)
			}
			select {
			case done <- reqErr:
			default:
			}
		})
		requestMu.Lock()
		if eventStore == 0 {
			withPool(func() {
				eventStore = class("EKEventStore").Send(sel("alloc")).Send(sel("init"))
			})
		}
		store := eventStore
		requestMu.Unlock()
		withPool(func() {
			switch {
			case modern && p == Calendars:
				store.Send(sel("requestFullAccessToEventsWithCompletion:"), blk)
			case modern:
				store.Send(sel("requestFullAccessToRemindersWithCompletion:"), blk)
			default:
				store.Send(sel("requestAccessToEntityType:completion:"), entityType(p), blk)
			}
		})
		blk.Release()
		return waitRequest(ctx, st, done, func() (Status, error) { return check(p) })
	case Bluetooth:
		if err := usageDescription("NSBluetoothAlwaysUsageDescription"); err != nil {
			return st, err
		}
		var manager objc.ID
		withPool(func() {
			// Its delegate would hear of the state of the radio:
			// the prompt shows without one.
			manager = class("CBCentralManager").Send(sel("alloc")).Send(sel("initWithDelegate:queue:"), objc.ID(0), objc.ID(0))
		})
		defer func() {
			if manager != 0 {
				withPool(func() { manager.Send(sel("release")) })
			}
		}()
		// CoreBluetooth calls no block: wait for the status to change.
		return waitDetermined(ctx, p)
	default:
		return st, nil
	}
}

func waitRequest(ctx context.Context, fallback Status, done <-chan error, check func() (Status, error)) (Status, error) {
	select {
	case reqErr := <-done:
		st, err := check()
		if err != nil {
			return st, err
		}
		if reqErr != nil {
			return st, reqErr
		}
		return st, nil
	case <-ctx.Done():
		return fallback, ctx.Err()
	}
}

// waitDetermined waits until the user has answered for p.
func waitDetermined(ctx context.Context, p Permission) (Status, error) {
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		st, err := check(p)
		if err != nil || st != NotDetermined {
			return st, err
		}
		select {
		case <-ctx.Done():
			return st, ctx.Err()
		case <-t.C:
		}
	}
}

func openSettings(p Permission) error {
	if err := loadCore(); err != nil {
		return err
	}
	return openMacSettings(p, macMajor, macMinor, openSettingsURL)
}

func openSettingsURL(url string) bool {
	ok := false
	mygo.RunOnMain(func() {
		withPool(func() {
			u := class("NSURL").Send(sel("URLWithString:"), nsString(url))
			ws := class("NSWorkspace").Send(sel("sharedWorkspace"))
			ok = objc.Send[bool](ws, sel("openURL:"), u)
		})
	})
	return ok
}
