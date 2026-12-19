// Package pq signs and checks the files of updates with post-quantum
// algorithms, besides the Ed25519 of package update: ML-DSA (FIPS 204) and
// SLH-DSA (FIPS 205), whose public keys an app is built with. Such an app
// installs a file only when each of those keys signed its Statement too, so
// that neither a forged Ed25519 signature nor a lattice scheme broken alone
// makes an update.
//
// It is a package of its own so that apps without updates link none of it:
// package mygo reaches it only in builds with the tag mygo_updates.
package pq

import (
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/egoist/mygo/internal/update"
)

// signatureContext is the context string of FIPS 204 and 205 that every
// update signature is made with, so that a key used for anything else
// signs nothing an update would take.
const signatureContext = "mygo-update"

// Algorithms returns the names of the algorithms, as mygo.config.ts'
// updates.publicKeys names them: ml-dsa-44, -65 and -87, then the twelve
// parameter sets of SLH-DSA, such as slh-dsa-sha2-128s.
func Algorithms() []string {
	names := []string{"ml-dsa-44", "ml-dsa-65", "ml-dsa-87"}
	for id := slhdsa.SHA2_128s; id.IsValid(); id++ {
		names = append(names, strings.ToLower(id.String()))
	}
	return names
}

// mldsaParameters returns the parameters of the ML-DSA algorithm name.
func mldsaParameters(name string) (mldsa.Parameters, bool) {
	switch name {
	case "ml-dsa-44":
		return mldsa.MLDSA44(), true
	case "ml-dsa-65":
		return mldsa.MLDSA65(), true
	case "ml-dsa-87":
		return mldsa.MLDSA87(), true
	}
	return mldsa.Parameters{}, false
}

// slhdsaID returns the parameter set of the SLH-DSA algorithm name.
func slhdsaID(name string) (slhdsa.ID, bool) {
	for id := slhdsa.SHA2_128s; id.IsValid(); id++ {
		if strings.ToLower(id.String()) == name {
			return id, true
		}
	}
	return 0, false
}

func unknown(algorithm string) error {
	return fmt.Errorf("unknown signature algorithm %q, not one of %s", algorithm, strings.Join(Algorithms(), ", "))
}

// PublicKey is a public key that updates are checked with.
type PublicKey struct {
	Algorithm string
	verify    func(message, signature []byte) bool
}

// ParsePublicKey decodes the public key text, in base64, of algorithm.
func ParsePublicKey(algorithm, text string) (PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		return PublicKey{}, fmt.Errorf("invalid %s public key: %w", algorithm, err)
	}
	if params, ok := mldsaParameters(algorithm); ok {
		pub, err := mldsa.NewPublicKey(params, b)
		if err != nil {
			return PublicKey{}, fmt.Errorf("invalid %s public key: %w", algorithm, err)
		}
		return PublicKey{algorithm, func(message, signature []byte) bool {
			return mldsa.Verify(pub, message, signature, &mldsa.Options{Context: signatureContext}) == nil
		}}, nil
	}
	if id, ok := slhdsaID(algorithm); ok {
		key, err := id.Scheme().UnmarshalBinaryPublicKey(b)
		if err != nil {
			return PublicKey{}, fmt.Errorf("invalid %s public key: %w", algorithm, err)
		}
		pub := key.(slhdsa.PublicKey)
		return PublicKey{algorithm, func(message, signature []byte) bool {
			return slhdsa.Verify(&pub, slhdsa.NewMessage(message), signature, []byte(signatureContext))
		}}, nil
	}
	return PublicKey{}, unknown(algorithm)
}

// PrivateKey is a private key that signs updates.
type PrivateKey struct {
	Algorithm string
	// Public is its public key in base64.
	Public string
	sign   func(message []byte) ([]byte, error)
}

// ParsePrivateKey decodes the private key text, in base64, of algorithm:
// the 32-byte seed of ML-DSA, the key of SLH-DSA.
func ParsePrivateKey(algorithm, text string) (PrivateKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		return PrivateKey{}, fmt.Errorf("invalid %s private key: %w", algorithm, err)
	}
	if params, ok := mldsaParameters(algorithm); ok {
		priv, err := mldsa.NewPrivateKey(params, b)
		if err != nil {
			return PrivateKey{}, fmt.Errorf("invalid %s private key: %w", algorithm, err)
		}
		public := base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes())
		return PrivateKey{algorithm, public, func(message []byte) ([]byte, error) {
			return priv.Sign(rand.Reader, message, &mldsa.Options{Context: signatureContext})
		}}, nil
	}
	if id, ok := slhdsaID(algorithm); ok {
		key, err := id.Scheme().UnmarshalBinaryPrivateKey(b)
		if err != nil {
			return PrivateKey{}, fmt.Errorf("invalid %s private key: %w", algorithm, err)
		}
		priv := key.(slhdsa.PrivateKey)
		pub, err := priv.PublicKey().MarshalBinary()
		if err != nil {
			return PrivateKey{}, err
		}
		return PrivateKey{algorithm, base64.StdEncoding.EncodeToString(pub), func(message []byte) ([]byte, error) {
			return slhdsa.SignRandomized(&priv, rand.Reader, slhdsa.NewMessage(message), []byte(signatureContext))
		}}, nil
	}
	return PrivateKey{}, unknown(algorithm)
}

// GenerateKey creates a key pair of algorithm, both in base64.
func GenerateKey(algorithm string) (public, private string, err error) {
	var b []byte
	if params, ok := mldsaParameters(algorithm); ok {
		priv, err := mldsa.GenerateKey(params)
		if err != nil {
			return "", "", err
		}
		b = priv.Bytes()
	} else if id, ok := slhdsaID(algorithm); ok {
		_, priv, err := id.Scheme().GenerateKey()
		if err != nil {
			return "", "", err
		}
		if b, err = priv.MarshalBinary(); err != nil {
			return "", "", err
		}
	} else {
		return "", "", unknown(algorithm)
	}
	private = base64.StdEncoding.EncodeToString(b)
	k, err := ParsePrivateKey(algorithm, private)
	if err != nil {
		return "", "", err
	}
	return k.Public, private, nil
}

// SignFile signs the statement of the file f of SHA-256 digest digest with
// each of keys.
func SignFile(keys []PrivateKey, f update.File, digest []byte) ([]update.Signature, error) {
	message := f.Statement(digest)
	var sigs []update.Signature
	for _, k := range keys {
		sig, err := k.sign(message)
		if err != nil {
			return nil, fmt.Errorf("signing with %s: %w", k.Algorithm, err)
		}
		sigs = append(sigs, update.Signature{Algorithm: k.Algorithm, Signature: base64.StdEncoding.EncodeToString(sig)})
	}
	return sigs, nil
}

// VerifyFile checks that each of keys signed the statement of the file f
// of SHA-256 digest digest: sigs must hold a signature of each key's
// algorithm, and the first of them must verify. Signatures of other
// algorithms are ignored, so that a release may add one before its apps
// check it.
func VerifyFile(keys []PublicKey, f update.File, digest []byte, sigs []update.Signature) error {
	message := f.Statement(digest)
	for _, k := range keys {
		i := slices.IndexFunc(sigs, func(s update.Signature) bool { return s.Algorithm == k.Algorithm })
		if i < 0 {
			return fmt.Errorf("the update has no %s signature as the %s of %s for %s", k.Algorithm, f.Kind, f.Version, f.Target)
		}
		sig, err := base64.StdEncoding.DecodeString(sigs[i].Signature)
		if err != nil || !k.verify(message, sig) {
			return fmt.Errorf("the update is not signed with the app's %s key as the %s of %s for %s", k.Algorithm, f.Kind, f.Version, f.Target)
		}
	}
	return nil
}

// FormatKeys returns the public keys of updates.publicKeys, by algorithm,
// as the string an app is built with: algorithm:key pairs, the keys in
// base64, separated by commas and sorted by algorithm.
func FormatKeys(keys map[string]string) string {
	var pairs []string
	for _, name := range slices.Sorted(maps.Keys(keys)) {
		pairs = append(pairs, name+":"+strings.TrimSpace(keys[name]))
	}
	return strings.Join(pairs, ",")
}

// ParseKeys decodes the keys of FormatKeys.
func ParseKeys(s string) ([]PublicKey, error) {
	if s == "" {
		return nil, nil
	}
	var keys []PublicKey
	for pair := range strings.SplitSeq(s, ",") {
		name, text, ok := strings.Cut(pair, ":")
		if !ok {
			return nil, errors.New("invalid post-quantum update keys")
		}
		k, err := ParsePublicKey(name, text)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, nil
}
