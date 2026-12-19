package pq

import (
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/cloudflare/circl/sign/slhdsa"
	"github.com/egoist/mygo/internal/update"
)

// Each algorithm signs a file's statement and verifies it as that file
// alone: not as another version, not with another key of its algorithm.
func TestSignVerify(t *testing.T) {
	digest := make([]byte, 32)
	f := update.File{Kind: "delta", Target: "darwin-arm64", Version: "1.1.0", From: "1.0.0"}
	for _, name := range Algorithms() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pubText, privText, err := GenerateKey(name)
			if err != nil {
				t.Fatal(err)
			}
			priv, err := ParsePrivateKey(name, privText)
			if err != nil {
				t.Fatal(err)
			}
			if priv.Public != pubText {
				t.Fatal("the private key's public key is not the one generated with it")
			}
			pub, err := ParsePublicKey(name, pubText)
			if err != nil {
				t.Fatal(err)
			}
			sigs, err := SignFile([]PrivateKey{priv}, f, digest)
			if err != nil {
				t.Fatal(err)
			}
			if len(sigs) != 1 || sigs[0].Algorithm != name {
				t.Fatalf("signatures %+v", sigs)
			}
			if err := VerifyFile([]PublicKey{pub}, f, digest, sigs); err != nil {
				t.Fatal(err)
			}
			other := f
			other.Version = "1.2.0"
			if VerifyFile([]PublicKey{pub}, other, digest, sigs) == nil {
				t.Error("verified as another version")
			}
			otherText, _, _ := GenerateKey(name)
			otherKey, _ := ParsePublicKey(name, otherText)
			if VerifyFile([]PublicKey{otherKey}, f, digest, sigs) == nil {
				t.Error("verified with another key")
			}
			if VerifyFile([]PublicKey{pub}, f, digest, nil) == nil {
				t.Error("verified without a signature")
			}
		})
	}
}

// Signatures are made with the context mygo-update: one of the same key
// over the same statement without it, as a key used for something else
// would make, is refused.
func TestContext(t *testing.T) {
	f := update.File{Kind: "archive", Target: "linux-amd64", Version: "1.0.0"}
	digest := make([]byte, 32)
	message := f.Statement(digest)

	sk, _ := mldsa.GenerateKey(mldsa.MLDSA44())
	pub, _ := ParsePublicKey("ml-dsa-44", base64.StdEncoding.EncodeToString(sk.PublicKey().Bytes()))
	bare, err := sk.Sign(rand.Reader, message, &mldsa.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if VerifyFile([]PublicKey{pub}, f, digest, []update.Signature{{Algorithm: "ml-dsa-44", Signature: base64.StdEncoding.EncodeToString(bare)}}) == nil {
		t.Error("ML-DSA: a signature without the context verified")
	}

	spub, spriv, _ := slhdsa.GenerateKey(rand.Reader, slhdsa.SHA2_128f)
	b, _ := spub.MarshalBinary()
	pub, _ = ParsePublicKey("slh-dsa-sha2-128f", base64.StdEncoding.EncodeToString(b))
	bare, err = slhdsa.SignRandomized(&spriv, rand.Reader, slhdsa.NewMessage(message), nil)
	if err != nil {
		t.Fatal(err)
	}
	if VerifyFile([]PublicKey{pub}, f, digest, []update.Signature{{Algorithm: "slh-dsa-sha2-128f", Signature: base64.StdEncoding.EncodeToString(bare)}}) == nil {
		t.Error("SLH-DSA: a signature without the context verified")
	}
}

// With several keys, a file must be signed with each; a signature of an
// algorithm the app has no key of is ignored.
func TestVerifyEachKey(t *testing.T) {
	f := update.File{Kind: "archive", Target: "windows-amd64", Version: "2.0.0"}
	digest := make([]byte, 32)
	var pubs []PublicKey
	var privs []PrivateKey
	for _, name := range []string{"ml-dsa-65", "slh-dsa-sha2-128f", "ml-dsa-44"} {
		pubText, privText, err := GenerateKey(name)
		if err != nil {
			t.Fatal(err)
		}
		pub, _ := ParsePublicKey(name, pubText)
		priv, _ := ParsePrivateKey(name, privText)
		pubs, privs = append(pubs, pub), append(privs, priv)
	}
	sigs, err := SignFile(privs, f, digest)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(pubs[:2], f, digest, sigs); err != nil {
		t.Errorf("with a signature of an algorithm the app has no key of: %v", err)
	}
	for i := range sigs[:2] {
		missing := slices.Delete(slices.Clone(sigs), i, i+1)
		if err := VerifyFile(pubs[:2], f, digest, missing); err == nil || !strings.Contains(err.Error(), "no "+sigs[i].Algorithm) {
			t.Errorf("without the %s signature: %v", sigs[i].Algorithm, err)
		}
		forged := slices.Clone(sigs)
		forged[i].Signature = base64.StdEncoding.EncodeToString(make([]byte, 64))
		if VerifyFile(pubs[:2], f, digest, forged) == nil {
			t.Errorf("with a forged %s signature", sigs[i].Algorithm)
		}
	}
}

func TestKeys(t *testing.T) {
	for _, name := range []string{"ed25519", "ml-dsa-66", "slh-dsa-sha2-128"} {
		if _, err := ParsePublicKey(name, "AAAA"); err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ParsePublicKey("ml-dsa-65", base64.StdEncoding.EncodeToString(make([]byte, 32))); err == nil {
		t.Error("a short ML-DSA key parsed")
	}
	if _, err := ParsePublicKey("slh-dsa-sha2-128s", base64.StdEncoding.EncodeToString(make([]byte, 64))); err == nil {
		t.Error("an SLH-DSA key of another size parsed")
	}
	a, _, _ := GenerateKey("ml-dsa-44")
	b, _, _ := GenerateKey("slh-dsa-shake-128f")
	s := FormatKeys(map[string]string{"slh-dsa-shake-128f": b + "\n", "ml-dsa-44": a})
	if s != "ml-dsa-44:"+a+",slh-dsa-shake-128f:"+b {
		t.Errorf("FormatKeys = %q", s)
	}
	keys, err := ParseKeys(s)
	if err != nil || len(keys) != 2 || keys[0].Algorithm != "ml-dsa-44" || keys[1].Algorithm != "slh-dsa-shake-128f" {
		t.Errorf("ParseKeys = %+v, %v", keys, err)
	}
	if keys, err := ParseKeys(""); keys != nil || err != nil {
		t.Errorf("ParseKeys of none = %+v, %v", keys, err)
	}
	if update.MissingSignature(s, []update.Signature{{Algorithm: "ml-dsa-44"}}) != "slh-dsa-shake-128f" ||
		update.MissingSignature(s, []update.Signature{{Algorithm: "slh-dsa-shake-128f"}, {Algorithm: "ml-dsa-44"}}) != "" ||
		update.MissingSignature("", nil) != "" {
		t.Error("MissingSignature")
	}
}
