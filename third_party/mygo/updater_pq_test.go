//go:build !js

package mygo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/update"
	"github.com/egoist/mygo/internal/update/pq"
)

// pqKeys makes key pairs of algorithms, which an app is built with as
// packageUpdateKeys, and links what checks them (verifyPostQuantum), as a
// build with the tag mygo_updates_pq does, until the test ends.
func pqKeys(t *testing.T, algorithms ...string) []pq.PrivateKey {
	t.Helper()
	public := map[string]string{}
	var privs []pq.PrivateKey
	for _, name := range algorithms {
		pub, privText, err := pq.GenerateKey(name)
		if err != nil {
			t.Fatal(err)
		}
		priv, _ := pq.ParsePrivateKey(name, privText)
		public[name], privs = pub, append(privs, priv)
	}
	oldKeys, oldVerify := packageUpdateKeys, verifyPostQuantum
	packageUpdateKeys, verifyPostQuantum = pq.FormatKeys(public), verifyFilePostQuantumForTest
	t.Cleanup(func() { packageUpdateKeys, verifyPostQuantum = oldKeys, oldVerify })
	return privs
}

// verifyFilePostQuantumForTest is updater_pq.go's verifyFilePostQuantum,
// which tests built without its tag lack.
func verifyFilePostQuantumForTest(keys string, f update.File, digest []byte, sigs []update.Signature) error {
	k, err := pq.ParseKeys(keys)
	if err != nil {
		return err
	}
	return pq.VerifyFile(k, f, digest, sigs)
}

// signedPQ returns the post-quantum signatures of the file f at url.
func signedPQ(t *testing.T, keys []pq.PrivateKey, url string, f update.File) []update.Signature {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	sum := sha256.Sum256(b)
	sigs, err := pq.SignFile(keys, f, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return sigs
}

// An app built with post-quantum keys installs an update signed with each
// of them too, from its archive or its delta, and refuses one that lacks
// any of their signatures or has a wrong one, with nothing changed.
func TestUpdaterPostQuantum(t *testing.T) {
	ctx := context.Background()
	keys := pqKeys(t, "ml-dsa-65", "slh-dsa-sha2-128f")
	srv, key, m, _ := updateServer(t, "1.2.0", "v2", "1.1.9")
	archive := update.File{App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: m.Version}
	delta := update.File{App: packageIdentifier, Kind: "delta", Target: updateTarget(), Version: m.Version, From: "1.1.9"}
	m.Signatures = signedPQ(t, keys, m.URL, archive)
	m.Deltas[0].Signatures = signedPQ(t, keys, m.Deltas[0].URL, delta)

	// Check offers no update that lacks a signature Install needs.
	src := &testSource{srv: srv, m: m}
	src.m.Signatures = m.Signatures[:1]
	if _, err := checkUpdate(ctx, src, key, "1.1.9", false); err == nil || !strings.Contains(err.Error(), "slh-dsa-sha2-128f") {
		t.Errorf("Check of a manifest without an SLH-DSA signature: %v", err)
	}
	src.m = m
	if up, err := checkUpdate(ctx, src, key, "1.1.9", false); err != nil || up == nil {
		t.Fatalf("Check = %+v, %v", up, err)
	}

	// Each file must carry a good signature of each key. Without the delta,
	// the archive is what installs.
	noDelta := m
	noDelta.Deltas = nil
	refused := map[string]update.Manifest{}
	for i, s := range m.Signatures {
		missing := noDelta
		missing.Signatures = slices.Delete(slices.Clone(m.Signatures), i, i+1)
		refused["archive without "+s.Algorithm] = missing
		forged := noDelta
		forged.Signatures = slices.Clone(m.Signatures)
		forged.Signatures[i].Signature = base64.StdEncoding.EncodeToString(make([]byte, 64))
		refused["archive with a forged "+s.Algorithm] = forged
	}
	// Signed for another version: a feed that relabels an older archive.
	relabeled := noDelta
	relabeled.Signatures = signedPQ(t, keys, m.URL, update.File{App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: "1.1.0"})
	refused["archive signed as 1.1.0"] = relabeled
	for name, bad := range refused {
		target, main := installedApp(t)
		if err := installUpdate(ctx, httpGet, bad, key, "1.1.9", target, nil); err == nil || !strings.Contains(err.Error(), "signature") && !strings.Contains(err.Error(), "signed") {
			t.Errorf("%s: %v", name, err)
		}
		if b, _ := os.ReadFile(main); string(b) != "v1" {
			t.Errorf("%s changed main to %q", name, b)
		}
	}

	// A delta without its signatures falls back to the archive, which has
	// them.
	unsignedDelta := m
	unsignedDelta.Deltas = slices.Clone(m.Deltas)
	unsignedDelta.Deltas[0].Signatures = nil
	for name, good := range map[string]update.Manifest{"from the delta": m, "from the archive": unsignedDelta} {
		target, main := installedApp(t)
		quit := runningApp(t)
		if err := installUpdate(ctx, httpGet, good, key, "1.1.9", target, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		quit()
		if b, _ := os.ReadFile(main); string(b) != "v2" {
			t.Errorf("%s: main = %q", name, b)
		}
	}

	// A build with the keys but without what checks them installs nothing.
	verifyPostQuantum = nil
	target, main := installedApp(t)
	if err := installUpdate(ctx, httpGet, noDelta, key, "1.1.9", target, nil); err == nil || !strings.Contains(err.Error(), "post-quantum") {
		t.Errorf("without the check: %v", err)
	}
	if b, _ := os.ReadFile(main); !bytes.Equal(b, []byte("v1")) {
		t.Errorf("without the check, main = %q", b)
	}
}
