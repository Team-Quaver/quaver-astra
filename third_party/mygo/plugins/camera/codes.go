package camera

import (
	"context"
	"errors"
	"strings"
)

// ErrBadImage is what ReadCodes's error wraps where the system can't read the
// bytes as an image.
var ErrBadImage = errors.New("camera: not an image the system reads")

// The bounds of an image ReadCodes reads, the same on every platform. It is
// read at most codeSide pixels a side: a larger one is decoded 2, 4 or 8
// times smaller, never whole, so that a photo's 48 megapixels, or a small
// file that claims 20,000 pixels a side, costs the reader no more than 16
// megapixels. One larger than sideMax a side (8 times codeSide) or pixelsMax,
// or larger than wholeMax in a format the system can't decode smaller, is
// refused.
const (
	codeSide  = 4096
	sideMax   = 8 * codeSide
	pixelsMax = 256 << 20
	wholeMax  = 16 << 20
)

// errTooLarge is ErrBadImage for an image past the bounds.
var errTooLarge error = tooLarge{}

type tooLarge struct{}

func (tooLarge) Error() string { return ErrBadImage.Error() + ": too large to read" }
func (tooLarge) Unwrap() error { return ErrBadImage }

// ReadCodes reads the QR codes in an image: the bytes of a PNG or a JPEG (or
// another format the system reads, such as HEIC), as a file, the clipboard or
// imagepicker gives them. It returns each code's text once, in the order the
// system's reader found them; none, and no error, where the image holds no
// code; and an error wrapping ErrBadImage where the system can't read the
// image. A code that doesn't name its character set (ECI) is read as the
// system's reader guesses: UTF-8 where its bytes are UTF-8, else Shift_JIS
// or ISO-8859-1 (so "CAFÉ" in ISO-8859-1 may read as half-width katakana);
// one whose bytes are none of them is left out. A text ends at a NUL. It
// needs no camera and asks the user for nothing.
//
// An image is read at most 4,096 pixels a side: a larger one is decoded 2, 4
// or 8 times smaller (so at 2,048 to 4,096 pixels a side), never whole. One
// more than 32,768 pixels a side or 256 megapixels, or more than 16
// megapixels in a format the system can't decode smaller (such as a GIF, an
// interlaced PNG or a WebP), is refused, with an error wrapping ErrBadImage.
//
// It uses the system's reader: Vision on macOS and iOS, ZXing on Android (as
// Options.OnCode does). On Windows, Linux and in browsers it reports
// errors.ErrUnsupported.
//
// It waits for the reader, so don't call it on the main goroutine. A context
// done ends the wait, while the reader finishes the image in the background.
// Images are read one at a time: a call waits for the one before it, even one
// whose context is done, to finish.
func ReadCodes(ctx context.Context, data []byte) ([]Code, error) {
	if !supported {
		return nil, errors.ErrUnsupported
	}
	if len(data) == 0 {
		return nil, ErrBadImage
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The image is copied before ReadCodes returns: the reader may outlive
	// the call, never data.
	j, err := prepare(data)
	if err != nil {
		return nil, err
	}
	if testWaiting != nil {
		testWaiting()
	}
	select {
	case reading <- struct{}{}:
	case <-ctx.Done():
		j.drop()
		return nil, ctx.Err()
	}
	type result struct {
		texts []string
		err   error
	}
	done := make(chan result, 1)
	go func() {
		defer func() { <-reading }()
		if testHook != nil {
			testHook()
		}
		texts, err := j.run()
		done <- result{texts, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return codesOf(r.texts), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// reading holds the one image being read.
var reading = make(chan struct{}, 1)

// testHook, when a test sets it, runs before an image is read, holding its
// turn; testWaiting runs as a call waits for its turn.
var testHook, testWaiting func()

// job is an image ready to read, its bytes copied: run reads it and lets it
// go, drop lets it go unread.
type job interface {
	run() ([]string, error)
	drop()
}

// codesOf makes the codes of the texts a reader found, each text, up to a
// NUL, once.
func codesOf(texts []string) []Code {
	var codes []Code
	seen := make(map[string]bool, len(texts))
	for _, t := range texts {
		if i := strings.IndexByte(t, 0); i >= 0 {
			t = t[:i]
		}
		if seen[t] {
			continue
		}
		seen[t] = true
		codes = append(codes, Code{Text: t})
	}
	return codes
}
