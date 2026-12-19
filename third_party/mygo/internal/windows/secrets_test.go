//go:build windows && (amd64 || arm64)

package windows

import (
	"bytes"
	"testing"
)

// TestCredSecret checks that the secret a read returns is a copy, and that
// the credential's, which CredFree frees, is zeroed.
func TestCredSecret(t *testing.T) {
	blob := []byte("a secret")
	c := credential{CredentialBlob: &blob[0], CredentialBlobSize: uint32(len(blob))}
	if got := credSecret(&c); string(got) != "a secret" {
		t.Errorf("credSecret = %q, want %q", got, "a secret")
	}
	if !bytes.Equal(blob, make([]byte, len(blob))) {
		t.Errorf("the credential's secret after credSecret = %q, want zeroes", blob)
	}
	if got := credSecret(&credential{}); got == nil || len(got) != 0 {
		t.Errorf("credSecret of an empty credential = %#v, want empty", got)
	}
}
