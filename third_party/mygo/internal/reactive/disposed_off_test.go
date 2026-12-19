//go:build mygo_noinspector

package reactive

import "testing"

func TestDisposedMemoDisabled(t *testing.T) {
	DisposedRead = func(Node, bool) { t.Error("reported a disposed read") }
	DisposedDepended = func(Node, Node) { t.Error("reported a live dependent") }
	t.Cleanup(func() { DisposedRead, DisposedDepended = nil, nil })

	a, b := NewRoot(), NewRoot()
	defer b.Dispose()
	var memo *Memo[int]
	a.Run(func() { memo = NewMemo(func() int { return 7 }) })
	b.Run(func() { NewEffect(func() { memo.Get() }) })
	a.Dispose()
	if got, peek := memo.Get(), memo.Peek(); got != 7 || peek != 7 {
		t.Fatalf("disposed memo returned Get=%d, Peek=%d; want 7", got, peek)
	}
}
