package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/transfer"
)

// FileDrag starts a native drag of promised files on the main thread.
type FileDrag func(DragRequest, []FilePromise)

// FilePromise is one native provider. Release it when the destination can
// no longer request it, even if it never requested the contents.
type FilePromise struct {
	Name    string
	Size    int64
	Release func()
	batch   *FileStaging
	write   func(context.Context, io.Writer) error
}

// FileStaging owns one drag. The native providers can outlive the gesture,
// and a canceled Write can outlive its temporary file.
type FileStaging struct {
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	providers int
	writers   int
	stages    int
	staged    sync.Cond // signals on mu that stages fell to zero
	notify    func()
	streams   []string // backing files owned by this batch until COM release or quit
}

func NewFileStaging(parent context.Context) *FileStaging {
	ctx, cancel := context.WithCancel(parent)
	s := &FileStaging{ctx: ctx, cancel: cancel}
	s.staged.L = &s.mu
	return s
}

// Promise is called for the whole offer before handing it to the backend.
func (s *FileStaging) Promise(p transfer.FilePromise) FilePromise {
	s.providers++
	return FilePromise{
		Name: p.Name, Size: p.Size, batch: s, write: p.Write,
		Release: sync.OnceFunc(s.releaseProvider),
	}
}

func (s *FileStaging) releaseProvider() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers--
	if s.providers == 0 {
		s.cancel()
		s.removeStreams()
	}
}

// Canceled also covers cached streams that no longer need to start a write.
func (p FilePromise) Canceled() bool { return p.batch.ctx.Err() != nil }

// Cancel stops writes when the gesture fails or is canceled.
func (s *FileStaging) Cancel() { s.cancel() }

// Finish arms the release notification after the gesture callback returns.
// The notification only enqueues work and must not call back into s.
func (s *FileStaging) Finish(notify func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notify = notify
	if s.ctx.Err() == nil {
		context.AfterFunc(s.ctx, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.checkRelease()
		})
	}
	s.checkRelease()
}

// checkRelease waits for the stages too: the notification unregisters Stop,
// which must be able to join their cleanup until it is done.
func (s *FileStaging) checkRelease() {
	if s.notify != nil && s.ctx.Err() != nil && s.stages == 0 && s.writers == 0 {
		s.removeStreams() // cancellation can precede the final native release
		s.notify()
		s.notify = nil
	}
}

// Stop waits for partial file cleanup and native wakeups, never for a
// provider stuck in a read or waiting for the main thread.
func (s *FileStaging) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancel()
	for s.stages > 0 {
		s.staged.Wait()
	}
	s.removeStreams()
	s.checkRelease()
	s.notify = nil // the main loop is closing
}

// The destination may still hold the data object at application shutdown.
// Keep paths that are still open so a later COM release can retry removal.
func (s *FileStaging) removeStreams() {
	remaining := s.streams[:0]
	for _, path := range s.streams {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			remaining = append(remaining, path)
		}
	}
	s.streams = remaining
}

func (p FilePromise) begin() error {
	s := p.batch
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return err
	}
	s.stages++
	return nil
}

func (s *FileStaging) endStage() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stages--
	if s.stages == 0 {
		s.staged.Broadcast()
		s.checkRelease()
	}
}

// WriteTo publishes the completed download without replacing a file the
// user saved meanwhile. Cleanup only ever removes private staging paths.
func (p FilePromise) WriteTo(path string) error {
	if err := p.begin(); err != nil {
		return err
	}
	defer p.batch.endStage()
	// Avoid fetching a file we already know we can't publish.
	if _, err := os.Lstat(path); err == nil {
		return &os.PathError{Op: "create", Path: path, Err: os.ErrExist}
	} else if !os.IsNotExist(err) {
		return err
	}
	// A private directory lets the file inherit the same mode as a
	// normal save, including the user's umask.
	dir, err := os.MkdirTemp(filepath.Dir(path), ".mygo-file-promise-")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	staged := filepath.Join(dir, "contents")
	f, err := os.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	if err := p.fill(f); err != nil {
		return err
	}
	// Link creates the final name atomically and fails if it exists.
	err = os.Link(staged, path)
	if errors.Is(err, errors.ErrUnsupported) || errors.Is(err, os.ErrPermission) {
		return copyPromise(p.batch.ctx, staged, path)
	}
	return err
}

// Volumes such as exFAT lack hard links. Copy the finished file into an
// exclusive destination. On a copy error the name may already belong to
// another file, so leave it to the receiver.
func copyPromise(ctx context.Context, staged, path string) error {
	src, err := os.Open(staged)
	if err != nil {
		return err
	}
	defer src.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { src.Close() })
	defer stop()
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close(), ctx.Err())
}

// StageForStream keeps the backing file until Windows releases the offer.
// Shutdown joins the wakeup too. It must not wait for the main thread.
func (p FilePromise) StageForStream(complete func(string, error)) error {
	if err := p.begin(); err != nil {
		return err
	}
	go func() {
		defer p.batch.endStage()
		complete(p.stage())
	}()
	return nil
}

func (p FilePromise) stage() (string, error) {
	f, err := os.CreateTemp("", ".mygo-file-promise-")
	if err != nil {
		return "", err
	}
	if err := p.fill(f); err != nil {
		return "", errors.Join(err, os.Remove(f.Name()))
	}
	// Closing the offer must see this path or cancel it before handoff.
	s := p.batch
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return "", errors.Join(err, os.Remove(f.Name()))
	}
	s.streams = append(s.streams, f.Name())
	return f.Name(), nil
}

// fill runs the writer and closes f. It returns on cancellation even if
// the writer is stuck. The caller owns the staging path.
func (p FilePromise) fill(f *os.File) error {
	s := p.batch
	s.mu.Lock()
	s.writers++
	s.mu.Unlock()
	done := make(chan error, 1)
	go func() {
		err := writePromise(s.ctx, p.write, f)
		s.mu.Lock()
		s.writers--
		s.checkRelease()
		s.mu.Unlock()
		done <- err
	}()
	var err error
	select {
	case err = <-done:
	case <-s.ctx.Done():
	}
	return errors.Join(err, f.Close(), s.ctx.Err())
}

func writePromise(ctx context.Context, write func(context.Context, io.Writer) error, w io.Writer) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("%w: %v", transfer.ErrProviderPanic, v)
		}
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	return write(ctx, w)
}
