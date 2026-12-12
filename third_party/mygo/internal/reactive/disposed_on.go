//go:build !mygo_noinspector

package reactive

// DisposedMemoDiagnostics enables the optional disposed-memo reports.
const DisposedMemoDiagnostics = true

const memoReadFlags = dirty | disposed

type runner interface{ runs() any }

func (m *Memo[T]) runs() any    { return m.fn }
func (e *Effect) runs() any     { return e.fn }
func (b *Binding[T]) runs() any { return b.read }
func (c watchComputer[T]) runs() any {
	return c.w.compute
}

// NodeFunc returns the function n runs so reports can say where it was written.
func NodeFunc(n Node) any {
	if f, ok := n.n.self.(runner); ok {
		return f.runs()
	}
	return nil
}
