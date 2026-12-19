package mygo

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/internal/platform"
)

// SecretsModule keeps small secrets, such as access tokens and API keys,
// in the system's credential store. Use the Secrets singleton, or
// Secrets.Service for the secrets of another service.
type SecretsModule struct {
	// service is the store's service, "" for the app's identifier.
	service string
	// prompt is what the system's prompt of a secret stored with a
	// presence says (Prompt).
	prompt string
}

// Secrets keeps small secrets in the system's credential store: the
// login Keychain on macOS, the Secret Service on Linux (GNOME Keyring,
// KWallet, KeePassXC…, through libsecret) and the Credential Manager on
// Windows. The system encrypts them for the user, unlike a file in
// PathUserData:
//
//	if err := mygo.Secrets.Set("github-token", []byte(token)); err != nil { … }
//
//	token, err := mygo.Secrets.Get("github-token")
//	if errors.Is(err, mygo.ErrSecretNotFound) { … ask the user to sign in }
//
// A store keeps a secret under a service and an account, which Secrets
// takes the key for. The service is the app's identifier (identifier of
// mygo.config.ts); under `mygo dev`, whose app is "<identifier>.dev", the
// development app's, so it keeps secrets apart from the installed app;
// and without an identifier, as with `go run`, the app's name
// (App.Name). Service chooses another. Other apps of the user may still
// read them, on Linux without asking.
//
// Where there is no credential store, the methods fail with an error for
// which errors.Is(err, errors.ErrUnsupported) holds: in browsers, and on
// Linux without libsecret, a session bus or a Secret Service on it, as on
// many servers and minimal desktops. An app can then keep the secret
// elsewhere, or ask for it each time.
//
// A secret may be kept from backups and other devices, and be read only
// once the user confirmed they are there, with SecretOptions:
//
//	err := mygo.Secrets.Set("signing-key", key, mygo.SecretOptions{Presence: mygo.SecretPresenceBiometry})
//
//	key, err := mygo.Secrets.Prompt("Sign the release").Get("signing-key") // Face ID, Touch ID, a fingerprint
//	if errors.Is(err, mygo.ErrSecretCanceled) { … }
//
// The methods are safe from any goroutine and work before Run. They may
// block while the system asks the user, e.g. to unlock the keyring or,
// on macOS, to let a rebuilt app read what it stored; on the main thread
// the app keeps handling events meanwhile.
var Secrets SecretsModule

// ErrSecretNotFound is what Secrets.Get fails with when no secret is
// stored for the key.
var ErrSecretNotFound = platform.ErrSecretNotFound

// ErrSecretCanceled is what Secrets.Get fails with when the user dismissed
// the system's prompt of a secret stored with a presence, or the system
// took it away (on Android, as the app leaves the screen). Asking again
// may succeed.
var ErrSecretCanceled = platform.ErrSecretCanceled

// ErrSecretInvalidated is what Secrets.Get fails with when the secret is
// still stored but can no longer be read: it was stored with
// SecretPresenceBiometry and the device's enrolled fingers or face
// changed, or, on Android, the screen lock was removed or it came from
// another device's backup. No one can read it again: delete it, or
// store it again once the user signed in another way.
var ErrSecretInvalidated = platform.ErrSecretInvalidated

// SecretPresence is who must confirm they are there, and how, for a
// secret to be read: Get then shows the system's prompt, Face ID, Touch
// ID, a fingerprint or the device's passcode, and returns the secret once
// the user passed it.
//
// iOS, macOS and Android keep the secret so that the system itself
// releases it only after the prompt: on iOS and macOS an item of the
// Keychain with an access control, on Android encrypted with a key of
// Android's keystore that is usable only after the user authenticated.
// Other code of the app, and a copy of the store, can't read it without
// the user. macOS needs a signed app with a keychain access group (see
// SecretOptions.ThisDeviceOnly). Android needs Android 11 and the
// USE_BIOMETRIC permission (android.permissions of mygo.config.ts); iOS
// asks with Face ID only with NSFaceIDUsageDescription (ios.infoPlist).
// Linux, Windows and browsers have no such store: Set fails with
// errors.ErrUnsupported.
//
// Where the device can't confirm the user, with no passcode (on Android,
// no screen lock), or for SecretPresenceBiometry no biometry enrolled,
// Set of a presence fails with an error that says it "can't confirm the
// user", none of ErrSecretCanceled, ErrSecretInvalidated and
// errors.ErrUnsupported, and the secret stored before stays.
type SecretPresence int

const (
	// SecretPresenceNone is the default: the secret is read without
	// asking the user, as any other.
	SecretPresenceNone = SecretPresence(platform.SecretPresenceNone)
	// SecretPresenceUser asks the user for biometry, or the device's
	// passcode (on a Mac, the user's password) in its place.
	SecretPresenceUser = SecretPresence(platform.SecretPresenceUser)
	// SecretPresenceBiometry asks the user for biometry alone, as
	// enrolled when the secret was stored: once fingers or faces are
	// added or removed, Get fails with ErrSecretInvalidated. Set fails
	// where no biometry is enrolled.
	SecretPresenceBiometry = SecretPresence(platform.SecretPresenceBiometry)
)

// SecretOptions is how Secrets.Set stores a secret. The zero value
// stores it as Set without options does.
type SecretOptions struct {
	// ThisDeviceOnly keeps the secret on this device: it is never synced
	// to the user's other devices. On iOS, macOS and Android it is not
	// restored onto another device either, from a backup or by migrating
	// to a new one. On iOS the item is accessible "this device only"; on
	// macOS that takes the data protection keychain, which only an app
	// signed with a keychain access group can use (macos.entitlements and
	// macos.provisioningProfile of mygo.config.ts), so that elsewhere, as
	// with go run or an ad hoc signature, Set fails with
	// errors.ErrUnsupported. Android's secrets are encrypted with a key
	// that never leaves the device, so that a copy restored from a backup
	// elsewhere can't be read (ErrSecretInvalidated): it keeps them so
	// anyway. On Linux and Windows the secret stays on this computer, but
	// can follow a backup of the user's profile restored onto another
	// (the keyring's file, the credentials DPAPI protects): on Windows the
	// credential doesn't roam with the user's profile on a domain, and
	// Linux's Secret Service syncs nothing. A presence implies it.
	ThisDeviceOnly bool
	// Presence is who must be there for Get to read the secret.
	Presence SecretPresence
}

// MaxSecretSize is the largest secret Secrets.Set stores, in bytes: the
// most the Windows Credential Manager keeps, so that an app behaves the
// same everywhere. To keep more, encrypt it into a file of PathUserData
// with a key kept in Secrets.
const MaxSecretSize = 2560

// maxSecretKeyLen is the longest key and service, in bytes, well within
// the Credential Manager's 513 characters for the user name.
const maxSecretKeyLen = 256

// Service returns Secrets for the secrets of service, in place of the
// app's identifier: to share them with another program of the app, such
// as a command line tool, or to read those an Electron app stored with
// keytar, which takes the same service and account and stores them as
// Secrets does, under the service the app passed to it. An empty service
// is the app's.
//
//	token, err := mygo.Secrets.Service("MyApp").Get("refresh-token") // keytar.getPassword("MyApp", "refresh-token")
func (s SecretsModule) Service(service string) SecretsModule {
	s.service = service
	return s
}

// Prompt returns Secrets whose Get, when the secret was stored with a
// presence, shows the system's prompt with reason, what the app reads the
// secret for:
//
//	key, err := mygo.Secrets.Prompt("Sign the release").Get("signing-key")
//
// iOS and macOS show it under the system's own words; Android shows it
// as the prompt's title. Without one, iOS and macOS say only that the app
// asks, and Android shows the app's name.
func (s SecretsModule) Prompt(reason string) SecretsModule {
	s.prompt = reason
	return s
}

// serviceName returns the store's service, after checking it.
func (s SecretsModule) serviceName() (string, error) {
	if s.service == "" {
		return appID(), nil
	}
	return s.service, checkSecretName("service", s.service)
}

// Set stores value under key, replacing what it had, as options say, or
// as a plain secret without them. The key must not be empty or longer
// than 256 bytes; the value may be at most MaxSecretSize bytes, or empty,
// which Get returns empty. On macOS a plain empty value replaces the
// login keychain's item, deleting it and adding it again without its
// other attributes: another app the old item let read it is asked again,
// and a Set that fails meanwhile leaves key without a secret, or with the
// one stored with options before. Set never shows the prompt of a
// presence, the one it stores included; on macOS it may ask the user, as
// Get may, to let the app change what another app, or a build not signed
// with the same identity, stored in the login keychain. At most one
// options value is allowed.
func (s SecretsModule) Set(key string, value []byte, options ...SecretOptions) error {
	if len(options) > 1 {
		panic("mygo: Secrets.Set accepts at most one options value")
	}
	service, err := s.check(key)
	if err != nil {
		return err
	}
	if len(value) > MaxSecretSize {
		return fmt.Errorf("mygo: secret %q has %d bytes, more than MaxSecretSize (%d)", key, len(value), MaxSecretSize)
	}
	var o platform.SecretOptions
	if len(options) > 0 {
		o = platform.SecretOptions{ThisDeviceOnly: options[0].ThisDeviceOnly, Presence: platform.SecretPresence(options[0].Presence)}
	}
	switch o.Presence {
	case platform.SecretPresenceNone:
	case platform.SecretPresenceUser, platform.SecretPresenceBiometry:
		// A secret only this device's user can read is no use elsewhere.
		o.ThisDeviceOnly = true
	default:
		return fmt.Errorf("mygo: secret %q: unknown SecretPresence %d", key, o.Presence)
	}
	return offMain(func() error { return wrapSecretErr(backend().Secrets().SetSecret(service, key, value, o)) })
}

// Get returns the secret stored under key, or ErrSecretNotFound. For a
// secret stored with a presence it shows the system's prompt (see Prompt)
// and waits for the user, failing with ErrSecretCanceled when they
// dismiss it, and ErrSecretInvalidated when the secret can no longer be
// read. Read such a secret off the main goroutine, as the user takes
// their time: on Android, a read in the handler of a key or of another
// event the system waits for holds its UI thread until they answer, and
// Android reports the app as not responding after 5 seconds.
func (s SecretsModule) Get(key string) ([]byte, error) {
	service, err := s.check(key)
	if err != nil {
		return nil, err
	}
	type result struct {
		v   []byte
		err error
	}
	r := offMain(func() result {
		v, err := backend().Secrets().Secret(service, key, s.prompt)
		return result{v, wrapSecretErr(err)}
	})
	return r.v, r.err
}

// Delete removes the secret stored under key. Deleting a key without a
// secret is not an error.
func (s SecretsModule) Delete(key string) error {
	service, err := s.check(key)
	if err != nil {
		return err
	}
	return offMain(func() error { return wrapSecretErr(backend().Secrets().DeleteSecret(service, key)) })
}

// check checks key and returns the service.
func (s SecretsModule) check(key string) (string, error) {
	if err := checkSecretName("key", key); err != nil {
		return "", err
	}
	return s.serviceName()
}

func checkSecretName(what, name string) error {
	switch {
	case name == "":
		return fmt.Errorf("mygo: empty secret %s", what)
	case len(name) > maxSecretKeyLen:
		return fmt.Errorf("mygo: secret %s has %d bytes, more than %d", what, len(name), maxSecretKeyLen)
	case strings.ContainsRune(name, 0):
		return fmt.Errorf("mygo: secret %s %q contains NUL", what, name)
	}
	return nil
}

// wrapSecretErr names the store in the errors of the backend, which keep
// what they wrap (errors.ErrUnsupported), and leaves ErrSecretNotFound,
// ErrSecretCanceled and ErrSecretInvalidated, which need no more words,
// as they are.
func wrapSecretErr(err error) error {
	if err == nil || errors.Is(err, ErrSecretNotFound) || errors.Is(err, ErrSecretCanceled) || errors.Is(err, ErrSecretInvalidated) {
		return err
	}
	return fmt.Errorf("mygo: secrets: %w", err)
}

// offMain runs fn, which may block for long, e.g. while the system asks
// the user something, without blocking the event loop: on the main thread
// of a running app fn runs on another goroutine while await handles
// native events. Elsewhere, before Run and after the loop stopped, it
// runs fn directly.
func offMain[T any](fn func() T) T {
	if !isMainThread() || !App.initialized || loop.stopped() {
		return fn()
	}
	ch := make(chan T, 1)
	go func() { deliver(ch, fn()) }()
	return await(ch)
}
