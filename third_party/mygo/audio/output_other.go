//go:build !(darwin && !ios) && !(linux && !android && (amd64 || arm64 || loong64)) && !(windows && (amd64 || arm64)) && !js && !ios && !android

package audio

import "time"

func openDevice(ahead time.Duration, rate int) (device, int, int, error) {
	return nil, 0, 0, errUnsupported
}
