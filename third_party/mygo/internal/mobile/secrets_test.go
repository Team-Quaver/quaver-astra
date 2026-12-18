package mobile

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// TestSecretOptions checks that a secret's options reach the host, and
// that the host's codes come back as the platform's errors.
func TestSecretOptions(t *testing.T) {
	b, h := startBackend(t)
	var got wire.SecretSet
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op != wire.CallSecretSet {
			return nil
		}
		got = wire.SecretSet{Service: r.String(), Account: r.String(), Value: r.Bytes(), ThisDeviceOnly: r.Bool(), Presence: r.Int()}
		var w wire.Writer
		w.String("needs Android 11")
		w.Int(3)
		w.Bool(false)
		return w.Buf
	}
	err := b.Secrets().SetSecret("app", "key", []byte("v"), platform.SecretOptions{ThisDeviceOnly: true, Presence: platform.SecretPresenceBiometry})
	if !errors.Is(err, errors.ErrUnsupported) || err.Error() != "needs Android 11" {
		t.Errorf("SetSecret = %v, want the host's ErrUnsupported", err)
	}
	if got.Service != "app" || got.Account != "key" || string(got.Value) != "v" || !got.ThisDeviceOnly || got.Presence != 2 {
		t.Errorf("the host got %+v", got)
	}
}

// TestSecretPending checks that a read the host answers later, as it asks
// the user, waits for its SecretResult, which comes on another thread.
func TestSecretPending(t *testing.T) {
	b, h := startBackend(t)
	for _, c := range []struct {
		name    string
		pending bool
		code    int
		value   string
		want    error
	}{
		{name: "at once", value: "plain"},
		{name: "after the prompt", pending: true, value: "bound"},
		{name: "canceled", pending: true, code: 1, want: platform.ErrSecretCanceled},
		{name: "invalidated", pending: true, code: 2, want: platform.ErrSecretInvalidated},
	} {
		var prompt string
		h.answer = func(op uint64, r *wire.Reader) []byte {
			if op != wire.CallSecretGet {
				return nil
			}
			_, _ = r.String(), r.String() // the service and account
			req := r.Int()
			prompt = r.String()
			var w wire.Writer
			if !c.pending {
				w.Bytes([]byte(c.value))
				w.Bool(true)
				w.String("")
				w.Int(0)
				w.Bool(false)
				return w.Buf
			}
			w.Bytes(nil)
			w.Bool(false)
			w.String("")
			w.Int(0)
			w.Bool(true)
			// The user answers later, on another thread.
			go deliver(encodeEvent(func(w *wire.Writer) {
				w.Uvarint(wire.EventSecretResult)
				w.Int(req)
				w.Bytes([]byte(c.value))
				w.Bool(c.code == 0)
				w.String("")
				w.Int(c.code)
			}), false)
			return w.Buf
		}
		v, err := b.Secrets().Secret("app", "key", "Sign in")
		if c.want != nil {
			if err != c.want {
				t.Errorf("%s: Secret = %q, %v; want %v", c.name, v, err, c.want)
			}
		} else if err != nil || string(v) != c.value {
			t.Errorf("%s: Secret = %q, %v; want %q", c.name, v, err, c.value)
		}
		if prompt != "Sign in" {
			t.Errorf("%s: the host got the prompt %q", c.name, prompt)
		}
	}
	b.secretMu.Lock()
	defer b.secretMu.Unlock()
	if len(b.secretReads) != 0 {
		t.Errorf("%d reads are still waiting", len(b.secretReads))
	}
}

// TestSecretSetPending checks that a Set the host stores later, off its UI
// thread, waits for its SecretResult, which comes on another thread.
func TestSecretSetPending(t *testing.T) {
	b, h := startBackend(t)
	for _, c := range []struct {
		name    string
		pending bool
		error   string
		code    int
	}{
		{name: "at once"},
		{name: "later", pending: true},
		{name: "failed later", pending: true, error: "can't confirm the user"},
		{name: "unsupported later", pending: true, error: "needs Android 11", code: 3},
	} {
		h.answer = func(op uint64, r *wire.Reader) []byte {
			if op != wire.CallSecretSet {
				return nil
			}
			call := wire.SecretSet{Service: r.String(), Account: r.String(), Value: r.Bytes(), ThisDeviceOnly: r.Bool(), Presence: r.Int(), Req: r.Int()}
			var w wire.Writer
			if !c.pending {
				w.String(c.error)
				w.Int(c.code)
				w.Bool(false)
				return w.Buf
			}
			w.String("")
			w.Int(0)
			w.Bool(true)
			go deliver(encodeEvent(func(w *wire.Writer) {
				w.Uvarint(wire.EventSecretResult)
				w.Int(call.Req)
				w.Bytes(nil)
				w.Bool(false)
				w.String(c.error)
				w.Int(c.code)
			}), false)
			return w.Buf
		}
		err := b.Secrets().SetSecret("app", "key", []byte("v"), platform.SecretOptions{Presence: platform.SecretPresenceUser})
		switch {
		case c.error == "" && err != nil:
			t.Errorf("%s: SetSecret = %v", c.name, err)
		case c.error != "" && (err == nil || err.Error() != c.error):
			t.Errorf("%s: SetSecret = %v, want %q", c.name, err, c.error)
		case c.code == 3 && !errors.Is(err, errors.ErrUnsupported):
			t.Errorf("%s: SetSecret = %v, want ErrUnsupported", c.name, err)
		}
	}
	b.secretMu.Lock()
	defer b.secretMu.Unlock()
	if len(b.secretReads) != 0 {
		t.Errorf("%d calls are still waiting", len(b.secretReads))
	}
}
