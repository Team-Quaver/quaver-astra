package audiocapture

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/audio"
)

// RecordToWAV records audio until ctx is canceled (or VADOptions.SilenceTimeout
// triggers) and streams it to path as a standard WAV file with constant memory
// usage. The optional encoding defaults to [WAVPCM16].
//
// Samples are written to a temporary file in path's directory and atomically
// renamed to path only after WAV finalization succeeds, so an existing file at
// path is never truncated or deleted if opening the audio device fails.
//
// When ctx is canceled, RecordToWAV cleanly flushes all buffered samples and
// finalizes the WAV RIFF header, returning nil error (not context.Canceled) so
// callers can treat timeout/cancellation as normal stop signals.
func RecordToWAV(ctx context.Context, path string, opts Options, encoding ...WAVEncoding) (Result, error) {
	enc := WAVPCM16
	if len(encoding) > 0 {
		enc = encoding[0]
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".mygo-rec-*.wav.tmp")
	if err != nil {
		return Result{}, err
	}
	tmpPath := tmp.Name()
	keepTmp := false
	defer func() {
		if !keepTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	res, recErr := RecordToWriter(ctx, tmp, opts, enc)
	closeErr := tmp.Close()
	if recErr != nil {
		return Result{}, recErr
	}
	if closeErr != nil {
		return Result{}, closeErr
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return Result{}, err
	}
	keepTmp = true
	res.Path = path
	return res, nil
}

// RecordToWriter records audio until ctx is canceled (or VADOptions.SilenceTimeout
// triggers) and streams it into w as a WAV file.
func RecordToWriter(ctx context.Context, w io.WriteSeeker, opts Options, encoding ...WAVEncoding) (Result, error) {
	enc := WAVPCM16
	if len(encoding) > 0 {
		enc = encoding[0]
	}
	rec, err := Open(opts)
	if err != nil {
		return Result{}, err
	}
	defer rec.Close()

	ww, err := NewWAVWriter(w, rec.Format(), enc)
	if err != nil {
		return Result{}, err
	}

	if err := rec.Start(); err != nil {
		return Result{}, err
	}

	// Stop the recorder when ctx finishes so the read loop below drains any
	// remaining buffered samples cleanly until io.EOF.
	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = rec.Stop()
		case <-stopWatch:
		}
	}()

	// Size read buffer from the clamped/normalized FrameDuration, never raw opts.
	buf := make([]float32, max(1024, rec.Format().FramesForDuration(rec.FrameDuration())*rec.Format().Channels))
	var writeErr error
	for {
		n, rerr := rec.ReadFloat32(context.Background(), buf)
		if n > 0 {
			if werr := ww.WriteFloat32(buf[:n]); werr != nil {
				writeErr = werr
				_ = rec.Stop()
				break
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				writeErr = rerr
			}
			break
		}
	}
	close(stopWatch)

	if cerr := ww.Close(); cerr != nil && writeErr == nil {
		writeErr = cerr
	}
	if writeErr != nil {
		return Result{}, writeErr
	}
	return Result{
		Format:           rec.Format(),
		Frames:           ww.FramesWritten(),
		Bytes:            ww.BytesWritten(),
		Duration:         ww.Duration(),
		DroppedFrames:    rec.DroppedFrames(),
		StoppedBySilence: rec.StoppedBySilence(),
	}, nil
}

// RecordToSound records audio into memory until ctx is canceled (or
// VADOptions.SilenceTimeout triggers) and returns an [*audio.Sound] ready for
// immediate playback via sound.Play() or export via sound.WriteWAV().
func RecordToSound(ctx context.Context, opts Options) (*audio.Sound, error) {
	rec, err := Open(opts)
	if err != nil {
		return nil, err
	}
	defer rec.Close()

	if err := rec.Start(); err != nil {
		return nil, err
	}

	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = rec.Stop()
		case <-stopWatch:
		}
	}()

	f := rec.Format()
	buf := make([]float32, max(1024, f.SampleRate/20*f.Channels))
	samples := make([]float32, 0, f.SampleRate*f.Channels)
	var readErr error
	for {
		n, rerr := rec.ReadFloat32(context.Background(), buf)
		if n > 0 {
			samples = append(samples, buf[:n]...)
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				readErr = rerr
			}
			break
		}
	}
	close(stopWatch)
	if readErr != nil {
		return nil, readErr
	}
	return audio.NewSound(f.SampleRate, f.Channels, samples), nil
}
