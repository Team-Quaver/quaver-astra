//go:build !(darwin && !ios) && !windows && !(linux && !android) && !js

package main

import "errors"

func compile(string) (compiled string, code []byte, err error) {
	return "", nil, errors.New("the glass's shaders compile on macOS, Windows and Linux")
}
