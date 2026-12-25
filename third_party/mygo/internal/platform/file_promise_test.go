package platform

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
)

func TestStageFilePromise(t *testing.T) {
	staging := NewFileStaging(t.Context())
	dir := t.TempDir()
	failed := errors.New("download interrupted")
	for _, tc := range []struct {
		name string
		err  error
	}{{"success", nil}, {"error", failed}, {"panic", transfer.ErrProviderPanic}} {
		t.Run(tc.name, func(t *testing.T) {
			file := transfer.FilePromise{Name: "remote.txt", Write: func(_ context.Context, w io.Writer) error {
				if _, err := io.WriteString(w, "payload"); err != nil {
					return err
				}
				if tc.err == transfer.ErrProviderPanic {
					panic("stopped")
				}
				return tc.err
			}}
			path := filepath.Join(dir, "remote.txt")
			err := staging.Promise(file).WriteTo(path)
			if !errors.Is(err, tc.err) {
				t.Fatalf("got %v, want %v", err, tc.err)
			}
			if err == nil {
				b, err := os.ReadFile(path)
				if err != nil || string(b) != "payload" {
					t.Fatalf("staged %q, %v", b, err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
				t.Errorf("files left: %v, %v", entries, err)
			}
		})
	}
}

func TestStageFilePromiseCancellation(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	staging := NewFileStaging(ctx)
	defer cancel()
	file := transfer.FilePromise{Name: "partial", Write: func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "part")
		cancel()
		return err
	}}
	err := staging.Promise(file).WriteTo(filepath.Join(dir, "partial"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("writer returned success after cancellation: %v", err)
	}
	staging.Stop()
	file.Write = func(context.Context, io.Writer) error {
		t.Error("writer ran after quit")
		return nil
	}
	if err := staging.Promise(file).WriteTo(filepath.Join(dir, "partial")); !errors.Is(err, context.Canceled) {
		t.Errorf("late request after quit: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		t.Errorf("files left: %v, %v", entries, err)
	}
}

func TestFileStagingStopJoinsWake(t *testing.T) {
	for range 10 {
		s := NewFileStaging(t.Context())
		started := make(chan struct{})
		p := s.Promise(transfer.FilePromise{Name: "slow", Write: func(ctx context.Context, w io.Writer) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}})
		// As in Backend.Wake and Backend.Exiting, deliberately share this
		// field without atomics. Stop must order the two accesses.
		hwnd := 1
		var seen int
		if err := p.StageForStream(func(_ string, err error) {
			if !errors.Is(err, context.Canceled) {
				t.Errorf("stage: %v", err)
			}
			seen = hwnd
		}); err != nil {
			t.Fatal(err)
		}
		wait.For(t, "write to start", started)
		s.Stop()
		hwnd = 0
		if seen != 1 {
			t.Fatalf("wakeup saw %d", seen)
		}
		p.Release()
	}
}

func TestFileStagingStreamLifetime(t *testing.T) {
	for _, end := range []string{"release", "quit"} {
		t.Run(end, func(t *testing.T) {
			s := NewFileStaging(t.Context())
			p := s.Promise(transfer.FilePromise{Name: "stream", Write: func(ctx context.Context, w io.Writer) error {
				_, err := io.WriteString(w, "bytes")
				return err
			}})
			defer p.Release()
			ready := make(chan string, 1)
			if err := p.StageForStream(func(path string, err error) {
				if err != nil {
					t.Error(err)
				}
				ready <- path
			}); err != nil {
				t.Fatal(err)
			}
			path := wait.For(t, "stream", ready)
			if data, err := os.ReadFile(path); err != nil || string(data) != "bytes" {
				t.Fatalf("read %q, %v", data, err)
			}
			if end == "quit" {
				s.Stop()
			} else {
				p.Release()
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("stream left behind: %v", err)
			}
		})
	}
}

func TestFilePromiseWriteTo(t *testing.T) {
	dir := t.TempDir()
	plain, path := filepath.Join(dir, "plain"), filepath.Join(dir, "promised")
	if err := os.WriteFile(plain, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	p := NewFileStaging(t.Context()).Promise(transfer.FilePromise{Name: "promised", Write: func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "payload")
		return err
	}})
	if err := p.WriteTo(path); err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(plain)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.Stat(path); err != nil || got.Mode() != want.Mode() {
		t.Errorf("promised file %v, %v; want the mode of an ordinary file, %v", got, err, want.Mode())
	}
	if err := p.WriteTo(path); !errors.Is(err, os.ErrExist) {
		t.Errorf("write over an existing file: %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "payload" {
		t.Errorf("existing file changed to %q, %v", b, err)
	}
}

// A save during the download must survive cleanup as well as publication.
func TestFilePromiseKeepsReplacement(t *testing.T) {
	failed := errors.New("download interrupted")
	for _, tc := range []struct {
		end  string
		want error
	}{{"error", failed}, {"cancel", context.Canceled}, {"success", os.ErrExist}} {
		t.Run(tc.end, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "report.csv")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			p := NewFileStaging(ctx).Promise(transfer.FilePromise{Name: "report.csv", Write: func(_ context.Context, w io.Writer) error {
				if _, err := io.WriteString(w, "part"); err != nil {
					return err
				}
				if err := os.WriteFile(path, []byte("important"), 0o666); err != nil {
					return err
				}
				switch tc.end {
				case "error":
					return failed
				case "cancel":
					cancel()
				}
				return nil
			}})
			if err := p.WriteTo(path); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != "important" {
				t.Errorf("user file = %q, %v", b, err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
				t.Errorf("files left: %v, %v", entries, err)
			}
		})
	}
}

// Exercise the fallback even on a volume that supports hard links.
func TestFilePromiseExclusiveCopy(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "staged"), filepath.Join(dir, "report.csv")
	if err := os.WriteFile(src, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := copyPromise(ctx, src, dst); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled copy: %v", err)
	}
	if err := copyPromise(t.Context(), src, dst); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyPromise(t.Context(), src, dst); !errors.Is(err, os.ErrExist) {
		t.Errorf("copy over an existing file: %v", err)
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "first" {
		t.Errorf("destination = %q, %v", b, err)
	}
}

// The notification unregisters Stop, so it must follow the cleanup and the
// wakeup that Stop would wait for.
func TestFileStagingNotifiesAfterCleanup(t *testing.T) {
	write := func(cancel func()) transfer.FilePromise {
		return transfer.FilePromise{Name: "f", Write: func(ctx context.Context, w io.Writer) error {
			cancel()
			return ctx.Err()
		}}
	}
	t.Run("file", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		s, dir := NewFileStaging(ctx), t.TempDir()
		p := s.Promise(write(cancel))
		defer p.Release()
		notified := make(chan struct{})
		s.Finish(func() {
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Errorf("notified before cleanup: %v, %v", entries, err)
			}
			close(notified)
		})
		if err := p.WriteTo(filepath.Join(dir, "f")); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		wait.For(t, "the notification", notified)
	})
	t.Run("wakeup", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		s := NewFileStaging(ctx)
		p := s.Promise(write(cancel))
		defer p.Release()
		notified, resume := make(chan struct{}), make(chan struct{})
		staged := make(chan struct{})
		s.Finish(func() { close(notified) })
		if err := p.StageForStream(func(string, error) { close(staged); <-resume }); err != nil {
			t.Fatal(err)
		}
		wait.For(t, "the wakeup", staged)
		s.mu.Lock() // the writer has returned or will call checkRelease next
		s.checkRelease()
		s.mu.Unlock()
		select {
		case <-notified:
			t.Error("notified during the wakeup")
		default:
		}
		close(resume)
		wait.For(t, "the notification", notified)
	})
}
