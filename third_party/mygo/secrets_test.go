//go:build !js

package mygo

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestSecrets(t *testing.T) {
	const key = "test-token"
	t.Cleanup(func() { Secrets.Delete(key) })

	if _, err := Secrets.Get(key); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("Get of a missing secret: %v, want ErrSecretNotFound", err)
	}
	value := []byte("s3cr\x00t\xff")
	if err := Secrets.Set(key, value); err != nil {
		t.Fatal(err)
	}
	// Stored like keytar: the app's identifier as the service, the key as
	// the account.
	if v, ok := fb.StoredSecret(appID(), key); !ok || !bytes.Equal(v, value) {
		t.Fatalf("stored %q, %v; want %q", v, ok, value)
	}
	got, err := Secrets.Get(key)
	if err != nil || !bytes.Equal(got, value) {
		t.Fatalf("Get = %q, %v; want %q", got, err, value)
	}
	// The caller's slices are its own.
	value[0] = 'X'
	got[1] = 'X'
	if again, _ := Secrets.Get(key); string(again) != "s3cr\x00t\xff" {
		t.Fatalf("the stored secret changed with the caller's slices: %q", again)
	}

	if err := Secrets.Set(key, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got, _ := Secrets.Get(key); string(got) != "new" {
		t.Fatalf("after replacing, Get = %q", got)
	}
	if err := Secrets.Set(key, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := Secrets.Get(key); err != nil || len(got) != 0 {
		t.Fatalf("empty secret: Get = %q, %v", got, err)
	}

	if err := Secrets.Delete(key); err != nil {
		t.Fatal(err)
	}
	if _, err := Secrets.Get(key); !errors.Is(err, ErrSecretNotFound) {
		t.Fatalf("Get after Delete: %v, want ErrSecretNotFound", err)
	}
	if err := Secrets.Delete(key); err != nil {
		t.Fatalf("Delete of a missing secret: %v", err)
	}
}

func TestSecretsInvalid(t *testing.T) {
	for _, key := range []string{"", "a\x00b", strings.Repeat("k", maxSecretKeyLen+1)} {
		if err := Secrets.Set(key, []byte("x")); err == nil {
			t.Errorf("Set(%q) succeeded", key)
		}
		if _, err := Secrets.Get(key); err == nil || errors.Is(err, ErrSecretNotFound) {
			t.Errorf("Get(%q) = %v, want an invalid key error", key, err)
		}
		if err := Secrets.Delete(key); err == nil {
			t.Errorf("Delete(%q) succeeded", key)
		}
	}
	long := strings.Repeat("k", maxSecretKeyLen)
	if err := Secrets.Set(long, []byte("x")); err != nil {
		t.Errorf("Set with a key of %d bytes: %v", maxSecretKeyLen, err)
	}
	Secrets.Delete(long)
	if err := Secrets.Set("max", make([]byte, MaxSecretSize)); err != nil {
		t.Errorf("Set of MaxSecretSize bytes: %v", err)
	}
	Secrets.Delete("max")
	if err := Secrets.Set("big", make([]byte, MaxSecretSize+1)); err == nil || !strings.Contains(err.Error(), "MaxSecretSize") {
		t.Errorf("Set of MaxSecretSize+1 bytes: %v", err)
	}
	if _, ok := fb.StoredSecret(appID(), "big"); ok {
		t.Error("a too large secret was stored")
	}
}

func TestSecretsStoreError(t *testing.T) {
	fb.SetSecretError(errors.New("keyring locked"))
	t.Cleanup(func() { fb.SetSecretError(nil) })
	check := func(op string, err error) {
		t.Helper()
		if err == nil || err.Error() != "mygo: secrets: keyring locked" {
			t.Errorf("%s: %v, want mygo: secrets: keyring locked", op, err)
		}
	}
	check("Set", Secrets.Set("k", []byte("v")))
	_, err := Secrets.Get("k")
	check("Get", err)
	check("Delete", Secrets.Delete("k"))
}

// TestSecretsOnMainThread checks that the methods work from the main
// thread of the running app, where they run on another goroutine while
// the loop keeps handling events.
func TestSecretsOnMainThread(t *testing.T) {
	t.Cleanup(func() { Secrets.Delete("main") })
	var got []byte
	var err error
	onMain(func() {
		if err = Secrets.Set("main", []byte("thread")); err == nil {
			got, err = Secrets.Get("main")
		}
	})
	if err != nil || string(got) != "thread" {
		t.Fatalf("Get on the main thread = %q, %v", got, err)
	}
}

func TestSecretsConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 8 {
		key := "concurrent-" + string(rune('a'+i))
		t.Cleanup(func() { Secrets.Delete(key) })
		wg.Go(func() {
			for range 20 {
				if err := Secrets.Set(key, []byte(key)); err != nil {
					t.Error(err)
					return
				}
				if v, err := Secrets.Get(key); err != nil || string(v) != key {
					t.Errorf("Get(%q) = %q, %v", key, v, err)
					return
				}
			}
		})
	}
	wg.Wait()
}

// TestSecretsService checks that Service keeps secrets under another
// service than the app's, as keytar's service and account.
func TestSecretsService(t *testing.T) {
	cli := Secrets.Service("example-cli")
	t.Cleanup(func() { cli.Delete("token") })
	if err := cli.Set("token", []byte("shared")); err != nil {
		t.Fatal(err)
	}
	if v, ok := fb.StoredSecret("example-cli", "token"); !ok || string(v) != "shared" {
		t.Fatalf("stored %q, %v under the service", v, ok)
	}
	if _, err := Secrets.Get("token"); !errors.Is(err, ErrSecretNotFound) {
		t.Errorf("the app's Get found the other service's secret: %v", err)
	}
	if v, err := Secrets.Service("example-cli").Get("token"); err != nil || string(v) != "shared" {
		t.Errorf("Get = %q, %v", v, err)
	}
	// An empty service is the app's.
	if Secrets.Service("") != Secrets {
		t.Error(`Service("") is not the app's`)
	}
	for _, bad := range []string{"a\x00b", strings.Repeat("s", maxSecretKeyLen+1)} {
		if err := Secrets.Service(bad).Set("k", nil); err == nil {
			t.Errorf("Set with the service %q succeeded", bad)
		}
	}
}

// TestSecretsUnsupported checks that having no credential store is
// errors.ErrUnsupported, which an app checks to keep the secret
// elsewhere.
func TestSecretsUnsupported(t *testing.T) {
	fb.SetSecretError(platform.ErrUnsupported)
	t.Cleanup(func() { fb.SetSecretError(nil) })
	if _, err := Secrets.Get("k"); !errors.Is(err, errors.ErrUnsupported) || errors.Is(err, ErrSecretNotFound) {
		t.Errorf("Get without a store = %v, want errors.ErrUnsupported", err)
	}
	if err := Secrets.Set("k", []byte("v")); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Set without a store = %v, want errors.ErrUnsupported", err)
	}
}

// TestSecretOptions checks that Set stores a secret as its options say,
// a presence of this device only, and that Get asks for a presence with
// the app's prompt.
func TestSecretOptions(t *testing.T) {
	t.Cleanup(func() {
		Secrets.Delete("plain")
		Secrets.Delete("device")
		Secrets.Delete("bound")
		fb.OnSecretPrompt(nil)
	})
	for _, c := range []struct {
		key  string
		opts []SecretOptions
		want platform.SecretOptions
	}{
		{"plain", nil, platform.SecretOptions{}},
		{"device", []SecretOptions{{ThisDeviceOnly: true}}, platform.SecretOptions{ThisDeviceOnly: true}},
		{"bound", []SecretOptions{{Presence: SecretPresenceBiometry}}, platform.SecretOptions{ThisDeviceOnly: true, Presence: platform.SecretPresenceBiometry}},
	} {
		if err := Secrets.Set(c.key, []byte(c.key), c.opts...); err != nil {
			t.Fatal(err)
		}
		if got, ok := fb.StoredSecretOptions(appID(), c.key); !ok || got != c.want {
			t.Errorf("%s stored with %+v, want %+v", c.key, got, c.want)
		}
	}

	var prompts []string
	fb.OnSecretPrompt(func(service, account, prompt string) error {
		prompts = append(prompts, account+": "+prompt)
		return nil
	})
	if v, err := Secrets.Prompt("Sign in").Get("plain"); err != nil || string(v) != "plain" {
		t.Errorf("Get of a plain secret = %q, %v", v, err)
	}
	if v, err := Secrets.Prompt("Sign in").Get("bound"); err != nil || string(v) != "bound" {
		t.Errorf("Get of a bound secret = %q, %v", v, err)
	}
	if v, err := Secrets.Get("bound"); err != nil || string(v) != "bound" {
		t.Errorf("Get without a prompt = %q, %v", v, err)
	}
	if want := []string{"bound: Sign in", "bound: "}; !slices.Equal(prompts, want) {
		t.Errorf("prompts = %q, want %q", prompts, want)
	}

	// Setting it again replaces its options too.
	if err := Secrets.Set("bound", []byte("plain now")); err != nil {
		t.Fatal(err)
	}
	if got, _ := fb.StoredSecretOptions(appID(), "bound"); got != (platform.SecretOptions{}) {
		t.Errorf("after a plain Set the secret has %+v", got)
	}

	if err := Secrets.Set("odd", []byte("x"), SecretOptions{Presence: 7}); err == nil {
		t.Error("Set with an unknown presence succeeded")
	}
	if _, ok := fb.StoredSecret(appID(), "odd"); ok {
		t.Error("a secret with an unknown presence was stored")
	}
	// Prompt and Service go together.
	if s := Secrets.Prompt("p").Service("svc"); s.prompt != "p" || s.service != "svc" {
		t.Errorf("Prompt then Service = %+v", s)
	}
}

// TestSecretPromptErrors checks that the user's cancel and an item that
// can't be read anymore come back as the errors an app tells apart.
func TestSecretPromptErrors(t *testing.T) {
	t.Cleanup(func() {
		Secrets.Delete("bound")
		fb.OnSecretPrompt(nil)
	})
	if err := Secrets.Set("bound", []byte("x"), SecretOptions{Presence: SecretPresenceUser}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []error{ErrSecretCanceled, ErrSecretInvalidated} {
		fb.OnSecretPrompt(func(string, string, string) error { return want })
		if v, err := Secrets.Get("bound"); err != want || v != nil {
			t.Errorf("Get = %q, %v; want %v", v, err, want)
		}
	}
	// A presence the store can't keep is errors.ErrUnsupported.
	fb.SetSecretError(platform.Unsupported("no presence here"))
	t.Cleanup(func() { fb.SetSecretError(nil) })
	if err := Secrets.Set("bound", []byte("x"), SecretOptions{Presence: SecretPresenceUser}); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Set = %v, want errors.ErrUnsupported", err)
	}
}

func TestSecretsSetTwoOptions(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Set with two options values did not panic")
		}
	}()
	Secrets.Set("two", nil, SecretOptions{}, SecretOptions{})
}
