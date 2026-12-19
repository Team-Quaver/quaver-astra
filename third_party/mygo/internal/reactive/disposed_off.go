//go:build mygo_noinspector

package reactive

const DisposedMemoDiagnostics = false

const memoReadFlags = dirty

func NodeFunc(Node) any { return nil }
