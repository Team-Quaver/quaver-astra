//go:build darwin && !ios

package permissionflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/i18n"
	testwait "github.com/egoist/mygo/internal/wait"
)

func TestAccessibilityTitle(t *testing.T) {
	if err := loadCore(); err != nil {
		t.Fatal(err)
	}
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	t.Cleanup(func() { i18n.SetLocaleFunc(nil) })
	want := "辅助功能"
	if macOS273OrLater(macMajor, macMinor) {
		want = "系统与 App 保护覆盖"
	} else if macMajor == 27 {
		want = "设备控制与数据访问"
	}
	if got := Accessibility.Title(); got != want {
		t.Errorf("macOS %d.%d: Accessibility = %q, want %q", macMajor, macMinor, got, want)
	}
}

// Check the dictionaries sent to AX without asking for any permissions.
func TestAccessibilityOptions(t *testing.T) {
	if err := loadCore(); err != nil {
		t.Fatal(err)
	}
	checkTrust := axIsProcessTrustedWithOptions
	t.Cleanup(func() { axIsProcessTrustedWithOptions = checkTrust })
	var prompts []bool
	axIsProcessTrustedWithOptions = func(options objc.ID) bool {
		if macOS273OrLater(macMajor, macMinor) {
			if axTarget == 0 || axAllApps == 0 || options.Send(sel("objectForKey:"), axTarget) != axAllApps {
				t.Error("the check must target all apps")
			}
		}
		prompt := options.Send(sel("objectForKey:"), axPrompt)
		prompts = append(prompts, prompt != 0 && objc.Send[bool](prompt, sel("boolValue")))
		return false
	}
	if st, err := Check(Accessibility); st != Denied || err != nil {
		t.Fatalf("Check = %v, %v", st, err)
	}
	if st, err := Request(t.Context(), Accessibility); st != Denied || err != nil {
		t.Fatalf("Request = %v, %v", st, err)
	}
	if len(prompts) != 3 || prompts[0] || prompts[1] || !prompts[2] {
		t.Errorf("prompt flags = %v, want only the request to prompt", prompts)
	}
}

func TestPickerDragWriter(t *testing.T) {
	if err := loadCore(); err != nil {
		t.Fatal(err)
	}
	withPool(func() {
		f := flow{steps: true, app: "/Applications/My App #1 测试.app"}
		url := f.dragWriter()
		if !objc.Send[bool](url, sel("isFileURL")) || goString(url.Send(sel("path"))) != f.app {
			t.Errorf("file picker received %q, want file URL for %q", goString(url.Send(sel("absoluteString"))), f.app)
		}
	})
}

func TestTCCStatus(t *testing.T) {
	for _, tc := range []struct {
		raw  int
		want Status
	}{
		{tccNotDetermined, NotDetermined},
		{tccRestricted, Restricted},
		{tccDenied, Denied},
		{tccAuthorized, Granted},
		{4, Denied}, // EventKit write-only
	} {
		if got := tccStatus(tc.raw); got != tc.want {
			t.Errorf("tccStatus(%d) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestNSErrorText(t *testing.T) {
	if err := loadCore(); err != nil {
		t.Fatal(err)
	}
	if err := nsErrorText(0); err != nil {
		t.Fatalf("nsErrorText(0) = %v, want nil", err)
	}

	var got error
	withPool(func() {
		info := class("NSDictionary").Send(
			sel("dictionaryWithObject:forKey:"),
			nsString("calendar daemon failed"),
			nsString("NSLocalizedDescription"),
		)
		nsErr := class("NSError").Send(
			sel("errorWithDomain:code:userInfo:"),
			nsString("EKErrorDomain"),
			29,
			info,
		)
		got = nsErrorText(nsErr)
	})
	if got == nil {
		t.Fatal("nsErrorText returned nil for NSError")
	}
	for _, sub := range []string{"calendar daemon failed", "EKErrorDomain", "code 29"} {
		if !strings.Contains(got.Error(), sub) {
			t.Errorf("nsErrorText() = %q, missing %q", got.Error(), sub)
		}
	}
}

func TestWaitRequest(t *testing.T) {
	ctx := context.Background()

	// Normal completion returns the re-checked status with nil error.
	done := make(chan error, 1)
	done <- nil
	st, err := waitRequest(ctx, NotDetermined, done, func() (Status, error) { return Granted, nil })
	if st != Granted || err != nil {
		t.Errorf("normal waitRequest = %v, %v; want granted, nil", st, err)
	}

	// Completion error is surfaced alongside the re-checked status.
	reqErr := errors.New("eventkit failed")
	done = make(chan error, 1)
	done <- reqErr
	st, err = waitRequest(ctx, NotDetermined, done, func() (Status, error) { return Denied, nil })
	if st != Denied || err != reqErr {
		t.Errorf("error waitRequest = %v, %v; want denied, %v", st, err, reqErr)
	}

	// Context cancellation returns the fallback status and ctx error.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	st, err = waitRequest(cancelled, NotDetermined, make(chan error, 1), func() (Status, error) {
		t.Error("check called on cancelled waitRequest")
		return Unknown, nil
	})
	if st != NotDetermined || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled waitRequest = %v, %v; want not determined, context.Canceled", st, err)
	}
}

func TestCompletionBlockSurvivesEarlyRelease(t *testing.T) {
	if err := loadCore(); err != nil {
		t.Fatal(err)
	}
	libSystem, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	var (
		dispatchQueueCreate func(label *byte, attr uintptr) objc.ID
		dispatchAsync       func(queue objc.ID, block objc.Block)
		dispatchRelease     func(obj objc.ID)
	)
	for _, f := range []struct {
		fn   any
		name string
	}{
		{&dispatchQueueCreate, "dispatch_queue_create"},
		{&dispatchAsync, "dispatch_async"},
		{&dispatchRelease, "dispatch_release"},
	} {
		p, err := purego.Dlsym(libSystem, f.name)
		if err != nil {
			t.Fatal(err)
		}
		purego.RegisterFunc(f.fn, p)
	}

	q := dispatchQueueCreate(cstr("dev.mygo.permissionflow.test"), 0)
	defer dispatchRelease(q)

	// Gate the serial queue so blk.Release() is guaranteed to run before blk executes.
	gate := make(chan struct{})
	gateBlk := objc.NewBlock(func(objc.Block) { <-gate })
	dispatchAsync(q, gateBlk)
	gateBlk.Release()

	done := make(chan struct{}, 1)
	blk := objc.NewBlock(func(objc.Block) {
		done <- struct{}{}
	})
	dispatchAsync(q, blk)
	blk.Release()

	close(gate)
	testwait.For(t, "completion block invocation after caller release", done)
}
