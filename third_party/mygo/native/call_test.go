package native

import (
	"context"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

// lateCall starts waiting for the result of a call nobody answered yet, as
// callAsync does once the platform started its task.
func lateCall(t *testing.T, ctx context.Context) (id uint64, canceled chan struct{}, late chan []byte, done chan error) {
	t.Helper()
	id = nextID.Add(1)
	w := newWaiter()
	pending.Store(id, w)
	t.Cleanup(func() { pending.Delete(id) })
	canceled, late, done = make(chan struct{}, 1), make(chan []byte, 1), make(chan error, 1)
	go func() {
		r, err := await(ctx, id, w, func() { canceled <- struct{}{} }, func(r reply) { late <- r.data })
		if err == nil && string(r.data) != "in time" {
			t.Errorf("await = %q, want the result in time", r.data)
		}
		done <- err
	}()
	return id, canceled, late, done
}

func TestAwaitResult(t *testing.T) {
	id, canceled, late, done := lateCall(t, t.Context())
	handle(kindResult, id, statusOK, []byte("in time"))
	if err := wait.For(t, "the call to return", done); err != nil {
		t.Fatalf("await = %v", err)
	}
	if _, ok := pending.Load(id); ok {
		t.Error("the call still waits once answered")
	}
	select {
	case <-canceled:
		t.Error("a call answered in time was canceled")
	case r := <-late:
		t.Errorf("a result in time went to late: %q", r)
	default:
	}
}

// A result that comes once ctx is done, as an object the platform made
// while Go stopped waiting, is not lost: late gets it, to close it.
func TestAwaitLateResult(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	id, canceled, late, done := lateCall(t, ctx)
	cancel()
	if err := wait.For(t, "the call to return", done); err != context.Canceled {
		t.Fatalf("await = %v, want context.Canceled", err)
	}
	wait.For(t, "the platform's task to be canceled", canceled)
	if _, ok := pending.Load(id); !ok {
		t.Fatal("a canceled call stopped waiting for the result the platform still sends")
	}
	handle(kindResult, id, statusOK, []byte("too late"))
	if r := wait.For(t, "the late result", late); string(r) != "too late" {
		t.Errorf("late got %q", r)
	}
	if _, ok := pending.Load(id); ok {
		t.Error("the call still waits once its late result came")
	}
}

// A result already come when ctx is done, which await's select may leave
// for ctx, goes to late too.
func TestAbandonResultCome(t *testing.T) {
	id := nextID.Add(1)
	w := newWaiter()
	pending.Store(id, w)
	t.Cleanup(func() { pending.Delete(id) })
	handle(kindResult, id, statusOK, []byte("come"))
	late := make(chan []byte, 1)
	w.abandon(id, func(r reply) { late <- r.data })
	if r := wait.For(t, "the result come", late); string(r) != "come" {
		t.Errorf("late got %q", r)
	}
	if _, ok := pending.Load(id); ok {
		t.Error("the call still waits once its result went to late")
	}
}

func TestLateResult(t *testing.T) {
	var got []string
	read := func(d *Decoder) { got = append(got, d.String()) }
	e := NewEncoder()
	e.String("object")
	lateResult(reply{status: statusOK, data: append([]byte(nil), e.bytes()...)}, read)
	e.release()
	lateResult(reply{status: statusError, data: []byte{0}}, read)
	lateResult(reply{status: statusOK}, nil)
	if len(got) != 1 || got[0] != "object" {
		t.Errorf("late read %q, want the result only", got)
	}
}

type wrapped struct{ o *Object }

func (w *wrapped) NativeObject() *Object { return w.o }

func TestDrop(t *testing.T) {
	// A module that loads nowhere: the object closes on Go's side alone.
	m := &Module{Name: "late"}
	o := m.object(1, 0)
	Drop(&wrapped{o})
	if !o.closed.Load() {
		t.Error("Drop left the object open")
	}
	Drop(nil)
	Drop(&wrapped{})
	Drop("not an object")
}
