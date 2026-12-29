//go:build windows && (amd64 || arm64)

package video

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestMFBackToBackSeekPosition checks that Position does not report 0 while
// Media Foundation is still completing the second of two back-to-back seeks
// after the first seek's eventSeeked cleared seekSince (#4027).
func TestMFBackToBackSeekPosition(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "seconds.mkv", time.Time{}, bytes.NewReader(secondsMKV))
	}))
	t.Cleanup(srv.Close)
	p, tt, shows := played(t, func() (*ui.VideoPlayer, error) { return OpenURL(srv.URL + "/seconds.mkv") })
	p.Pause()
	const first, second = 500 * time.Millisecond, 1500 * time.Millisecond
	p.Seek(first)
	p.Seek(second)
	wait.Until(t, "the picture at 1.5s", func() bool {
		tt.Frame()
		checkErr(t, p)
		if pos := p.Position(); pos < first-100*time.Millisecond {
			t.Fatalf("during back-to-back seek to %v: position dropped to %v", second, pos)
		}
		return near(shows(), green)
	})
	if pos := p.Position(); pos < second-100*time.Millisecond || pos > second+100*time.Millisecond {
		t.Errorf("sought to %v: position %v", second, pos)
	}
}

var testCoGetApartmentType = ole32.NewProc("CoGetApartmentType")

const (
	testCoInitMTA          = 0
	testCoInitSTA          = 2
	testRPCEChangedMode    = 0x80010106
	testAptTypeSTA         = 0
	testAptTypeMainSTA     = 3
	testAptQualImplicitMTA = 1
)

func testApartmentType() (hr uintptr, apt, qual int32) {
	hr, _, _ = testCoGetApartmentType.Call(uintptr(unsafe.Pointer(&apt)), uintptr(unsafe.Pointer(&qual)))
	return hr, apt, qual
}

// runOnUntaintedOSThread runs fn on a locked OS thread that has no explicit
// COM apartment initialized beforehand, and lets the Go runtime destroy the
// thread on exit so no test can leak COM state into Go's thread pool.
func runOnUntaintedOSThread(t *testing.T, fn func() error) {
	t.Helper()
	var parked []chan struct{}
	var parkedWG sync.WaitGroup
	defer func() {
		for _, ch := range parked {
			close(ch)
		}
		parkedWG.Wait()
	}()
	for range 32 {
		ready := make(chan bool, 1)
		release := make(chan struct{})
		done := make(chan error, 1)
		parkedWG.Go(func() {
			runtime.LockOSThread()
			hr, _, qual := testApartmentType()
			// CO_E_NOTINITIALIZED or APTTYPEQUALIFIER_IMPLICIT_MTA means this
			// thread has no explicit CoInitializeEx call active.
			clean := failed(hr) || qual == testAptQualImplicitMTA
			ready <- clean
			if !clean {
				<-release
				runtime.UnlockOSThread()
				return
			}
			done <- fn()
			// Leave the OS thread locked on return so Go exits this OS thread
			// rather than returning it to the scheduler pool.
		})
		if <-ready {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			return
		}
		parked = append(parked, release)
	}
	t.Fatal("could not obtain an OS thread without explicit COM initialization")
}

func TestClassifyCOMInit(t *testing.T) {
	for _, tc := range []struct {
		name       string
		hr         uintptr
		wantUninit bool
		wantErr    bool
	}{
		{"S_OK", 0, true, false},
		{"S_FALSE", 1, true, false},
		{"RPC_E_CHANGED_MODE", rpcEChangedMode, false, false},
		{"E_OUTOFMEMORY", 0x8007000e, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uninit, err := classifyCOMInit(tc.hr)
			if uninit != tc.wantUninit || (err != nil) != tc.wantErr {
				t.Fatalf("classifyCOMInit(%#x) = (%v, %v), want (%v, err=%v)", uint32(tc.hr), uninit, err, tc.wantUninit, tc.wantErr)
			}
		})
	}
}

// TestMFCOMInitBalance verifies that constructing a Windows Media Foundation
// player leaves the calling thread's COM initialization count and apartment
// mode unchanged across uninitialized, STA, MTA, and failure paths, and ties
// MTA usage lifetime to the engine (#4376).
func TestMFCOMInitBalance(t *testing.T) {
	if err := loadMediaFoundation(); err != nil {
		t.Skip(err)
	}

	checkUninit := func(label string) error {
		hrSTA, _, _ := procCoInitializeEx.Call(0, testCoInitSTA)
		if failed(hrSTA) {
			return fmt.Errorf("%s: CoInitializeEx(STA) = %#x, want S_OK", label, uint32(hrSTA))
		}
		procCoUninitialize.Call()
		hrMTA, _, _ := procCoInitializeEx.Call(0, testCoInitMTA)
		if failed(hrMTA) {
			return fmt.Errorf("%s: CoInitializeEx(MTA) = %#x, want S_OK", label, uint32(hrMTA))
		}
		procCoUninitialize.Call()
		return nil
	}

	t.Run("uninitialized_thread", func(t *testing.T) {
		runOnUntaintedOSThread(t, func() error {
			e, err := newEngine(source{data: rgbMP4})
			if err != nil {
				return fmt.Errorf("newEngine: %w", err)
			}
			mf := e.(*mfEngine)
			hasMTAAPI := procCoIncrementMTAUsage.Find() == nil && procCoDecrementMTAUsage.Find() == nil
			if hasMTAAPI && mf.mta == 0 {
				e.Close()
				return errors.New("expected non-zero MTA usage cookie while engine is open")
			}
			if err := checkUninit("after newEngine on uninitialized thread"); err != nil {
				e.Close()
				return err
			}
			if err := e.Close(); err != nil {
				return fmt.Errorf("Close: %w", err)
			}
			if mf.mta != 0 {
				return fmt.Errorf("MTA usage cookie not cleared on Close: %#x", mf.mta)
			}
			return checkUninit("after Close on uninitialized thread")
		})
	})

	t.Run("preinitialized_STA_thread", func(t *testing.T) {
		runOnUntaintedOSThread(t, func() error {
			if hr, _, _ := procCoInitializeEx.Call(0, testCoInitSTA); failed(hr) {
				return fmt.Errorf("setup CoInitializeEx(STA) = %#x", uint32(hr))
			}
			p, err := OpenData(rgbMP4)
			if err != nil {
				procCoUninitialize.Call()
				return fmt.Errorf("OpenData: %w", err)
			}
			defer p.Close()
			// One matching CoUninitialize must tear down our STA; if newEngine
			// leaked an S_FALSE CoInitializeEx(STA), the thread stays in STA.
			procCoUninitialize.Call()
			hr, apt, qual := testApartmentType()
			if !failed(hr) && (apt == testAptTypeSTA || apt == testAptTypeMainSTA) {
				return fmt.Errorf("leaked STA refcount: after 1x CoUninitialize, CoGetApartmentType=(hr=%#x, apt=%d, qual=%d)", uint32(hr), apt, qual)
			}
			return nil
		})
	})

	t.Run("preinitialized_MTA_thread", func(t *testing.T) {
		runOnUntaintedOSThread(t, func() error {
			if hr, _, _ := procCoInitializeEx.Call(0, testCoInitMTA); failed(hr) {
				return fmt.Errorf("setup CoInitializeEx(MTA) = %#x", uint32(hr))
			}
			p, err := OpenData(rgbMP4)
			if err != nil {
				procCoUninitialize.Call()
				return fmt.Errorf("OpenData: %w", err)
			}
			defer p.Close()
			// Caller's MTA must still be active.
			if hrSTA, _, _ := procCoInitializeEx.Call(0, testCoInitSTA); uint32(hrSTA) != testRPCEChangedMode {
				if !failed(hrSTA) {
					procCoUninitialize.Call()
				}
				return fmt.Errorf("caller MTA disturbed: CoInitializeEx(STA) = %#x, want RPC_E_CHANGED_MODE", uint32(hrSTA))
			}
			// One matching CoUninitialize must release our MTA so STA succeeds.
			procCoUninitialize.Call()
			hrSTA, _, _ := procCoInitializeEx.Call(0, testCoInitSTA)
			if failed(hrSTA) {
				return fmt.Errorf("leaked MTA refcount: after 1x CoUninitialize, CoInitializeEx(STA) = %#x", uint32(hrSTA))
			}
			procCoUninitialize.Call()
			return nil
		})
	})

	t.Run("failure_paths", func(t *testing.T) {
		prev := newVideoDevice
		newVideoDevice = func() (uintptr, uintptr, bool, error) {
			return 0, 0, false, errors.New("forced device failure")
		}
		defer func() { newVideoDevice = prev }()

		t.Run("uninitialized", func(t *testing.T) {
			runOnUntaintedOSThread(t, func() error {
				if p, err := OpenData(rgbMP4); err == nil {
					p.Close()
					return errors.New("OpenData succeeded, want error")
				} else if !errors.Is(err, ErrUnsupported) {
					return fmt.Errorf("OpenData err = %v, want ErrUnsupported", err)
				}
				return checkUninit("after failed OpenData on uninitialized thread")
			})
		})

		t.Run("STA", func(t *testing.T) {
			runOnUntaintedOSThread(t, func() error {
				if hr, _, _ := procCoInitializeEx.Call(0, testCoInitSTA); failed(hr) {
					return fmt.Errorf("setup CoInitializeEx(STA) = %#x", uint32(hr))
				}
				if p, err := OpenData(rgbMP4); err == nil {
					p.Close()
					procCoUninitialize.Call()
					return errors.New("OpenData succeeded, want error")
				}
				procCoUninitialize.Call()
				hr, apt, qual := testApartmentType()
				if !failed(hr) && (apt == testAptTypeSTA || apt == testAptTypeMainSTA) {
					return fmt.Errorf("leaked STA refcount on failure: hr=%#x apt=%d qual=%d", uint32(hr), apt, qual)
				}
				return nil
			})
		})

		t.Run("MTA", func(t *testing.T) {
			runOnUntaintedOSThread(t, func() error {
				if hr, _, _ := procCoInitializeEx.Call(0, testCoInitMTA); failed(hr) {
					return fmt.Errorf("setup CoInitializeEx(MTA) = %#x", uint32(hr))
				}
				if p, err := OpenData(rgbMP4); err == nil {
					p.Close()
					procCoUninitialize.Call()
					return errors.New("OpenData succeeded, want error")
				}
				if hrSTA, _, _ := procCoInitializeEx.Call(0, testCoInitSTA); uint32(hrSTA) != testRPCEChangedMode {
					if !failed(hrSTA) {
						procCoUninitialize.Call()
					}
					return fmt.Errorf("caller MTA disturbed on failure: CoInitializeEx(STA) = %#x", uint32(hrSTA))
				}
				procCoUninitialize.Call()
				hrSTA, _, _ := procCoInitializeEx.Call(0, testCoInitSTA)
				if failed(hrSTA) {
					return fmt.Errorf("leaked MTA refcount on failure: CoInitializeEx(STA) = %#x", uint32(hrSTA))
				}
				procCoUninitialize.Call()
				return nil
			})
		})
	})
}

// TestMFPlaybackCrossThreadAndRepeated verifies playback after construction,
// close from another thread (including idempotent double close), and repeated
// open/play/close cycles under uninitialized and STA caller threads (#4376).
func TestMFPlaybackCrossThreadAndRepeated(t *testing.T) {
	if err := loadMediaFoundation(); err != nil {
		t.Skip(err)
	}

	playAndSeek := func(p *ui.VideoPlayer) error {
		p.SetMuted(true)
		tt := ui.NewTester(func() { ui.Video(p).Style(style.Width(64), style.Height(48)) }, 64, 48)
		var playErr error
		if !wait.Poll(func() bool {
			tt.Frame()
			if err := p.Err(); err != nil {
				playErr = err
				return true
			}
			return p.Ready()
		}) {
			return errors.New("timed out waiting for video ready")
		}
		if playErr != nil {
			return playErr
		}
		p.Pause()
		p.Seek(500 * time.Millisecond)
		if !wait.Poll(func() bool {
			tt.Frame()
			if err := p.Err(); err != nil {
				playErr = err
				return true
			}
			return near(tt.Image().RGBAAt(32, 24), green)
		}) {
			return fmt.Errorf("timed out waiting for green frame, got %v", tt.Image().RGBAAt(32, 24))
		}
		return playErr
	}

	t.Run("open_uninit_play_STA_close_other", func(t *testing.T) {
		var p *ui.VideoPlayer
		runOnUntaintedOSThread(t, func() error {
			var err error
			p, err = OpenData(rgbMP4)
			return err
		})
		defer p.Close()
		runOnUntaintedOSThread(t, func() error {
			if hr, _, _ := procCoInitializeEx.Call(0, testCoInitSTA); failed(hr) {
				return fmt.Errorf("CoInitializeEx(STA) = %#x", uint32(hr))
			}
			defer procCoUninitialize.Call()
			return playAndSeek(p)
		})
		runOnUntaintedOSThread(t, func() error {
			p.Close()
			p.Close() // idempotent
			return nil
		})
	})

	t.Run("open_STA_play_other_close_uninit", func(t *testing.T) {
		var p *ui.VideoPlayer
		runOnUntaintedOSThread(t, func() error {
			if hr, _, _ := procCoInitializeEx.Call(0, testCoInitSTA); failed(hr) {
				return fmt.Errorf("CoInitializeEx(STA) = %#x", uint32(hr))
			}
			var err error
			p, err = OpenData(rgbMP4)
			procCoUninitialize.Call()
			if err != nil {
				return err
			}
			hr, apt, qual := testApartmentType()
			if !failed(hr) && (apt == testAptTypeSTA || apt == testAptTypeMainSTA) {
				return fmt.Errorf("leaked STA refcount: hr=%#x apt=%d qual=%d", uint32(hr), apt, qual)
			}
			return nil
		})
		defer p.Close()
		runOnUntaintedOSThread(t, func() error {
			return playAndSeek(p)
		})
		runOnUntaintedOSThread(t, func() error {
			p.Close()
			p.Close() // idempotent
			return nil
		})
	})

	t.Run("repeated_open_play_close_uninit", func(t *testing.T) {
		runOnUntaintedOSThread(t, func() error {
			for i := range 5 {
				p, err := OpenData(rgbMP4)
				if err != nil {
					return fmt.Errorf("iter %d OpenData: %w", i, err)
				}
				if err := playAndSeek(p); err != nil {
					p.Close()
					return fmt.Errorf("iter %d play: %w", i, err)
				}
				p.Close()
			}
			hrSTA, _, _ := procCoInitializeEx.Call(0, testCoInitSTA)
			if failed(hrSTA) {
				return fmt.Errorf("after 5 uninit open/close rounds, CoInitializeEx(STA) = %#x", uint32(hrSTA))
			}
			procCoUninitialize.Call()
			return nil
		})
	})

	t.Run("repeated_open_play_close_STA", func(t *testing.T) {
		runOnUntaintedOSThread(t, func() error {
			if hr, _, _ := procCoInitializeEx.Call(0, testCoInitSTA); failed(hr) {
				return fmt.Errorf("CoInitializeEx(STA) = %#x", uint32(hr))
			}
			for i := range 5 {
				p, err := OpenData(rgbMP4)
				if err != nil {
					procCoUninitialize.Call()
					return fmt.Errorf("iter %d OpenData: %w", i, err)
				}
				if err := playAndSeek(p); err != nil {
					p.Close()
					procCoUninitialize.Call()
					return fmt.Errorf("iter %d play: %w", i, err)
				}
				p.Close()
			}
			procCoUninitialize.Call()
			hr, apt, qual := testApartmentType()
			if !failed(hr) && (apt == testAptTypeSTA || apt == testAptTypeMainSTA) {
				return fmt.Errorf("after 5 STA open/close rounds and 1x CoUninitialize, STA leaked: hr=%#x apt=%d qual=%d", uint32(hr), apt, qual)
			}
			return nil
		})
	})
}
