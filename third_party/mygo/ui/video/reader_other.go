//go:build !darwin && !(linux && !android && (amd64 || arm64)) && !(windows && (amd64 || arm64))

package video

import "errors"

func newFrameReader(string) (frameReader, error) {
	return nil, errors.Join(ErrUnsupported, errors.New("video: Reader reads videos on macOS, iOS, Windows and Linux"))
}
