//go:build !(darwin && !ios) && !(windows && (amd64 || arm64)) && !(linux && !android && (amd64 || arm64 || loong64)) && !(js && wasm) && !ios && !android

package audiocapture

import "errors"

type unsupportedBackend struct{}

func defaultBackend() Backend { return unsupportedBackend{} }

func (unsupportedBackend) Devices() ([]Device, error) { return nil, errors.ErrUnsupported }

func (unsupportedBackend) Open(StreamRequest) (Stream, error) { return nil, errors.ErrUnsupported }
