package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/internal/update"
)

// BenchmarkWriteDeltas measures creating 3 delta updates (v1.1.0, v1.2.0,
// v1.3.0 -> v1.4.0) through writeDeltas, using real binaries in
// MYGO_DELTA_BENCH_DIR (real-v1..real-v4) when set, or a 16 MB synthetic
// app binary otherwise.
func BenchmarkWriteDeltas(b *testing.B) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Setenv("MYGO_UPDATER_PRIVATE_KEY", base64.StdEncoding.EncodeToString(priv))

	bins := make([][]byte, 4)
	if dir := os.Getenv("MYGO_DELTA_BENCH_DIR"); dir != "" {
		for i := range 4 {
			data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("real-v%d", i+1)))
			if err != nil {
				b.Fatal(err)
			}
			bins[i] = data
		}
	} else {
		// Deterministic 16 MB binary-like payload with realistic edits & shifts.
		const sz = 16 << 20
		base := make([]byte, sz)
		x := uint64(0x9e3779b97f4a7c15)
		for i := 0; i < sz; i += 8 {
			x ^= x << 13
			x ^= x >> 7
			x ^= x << 17
			binary.LittleEndian.PutUint64(base[i:], x)
		}
		bins[0] = base
		for v := 1; v < 4; v++ {
			next := append([]byte(nil), bins[v-1]...)
			// Insert a 16 KB block in the middle and tweak 4000 scattered addresses.
			ins := make([]byte, 16<<10)
			for i := range ins {
				ins[i] = byte(i*31 + v*17)
			}
			mid := len(next) / 2
			next = append(next[:mid:mid], append(ins, next[mid:]...)...)
			for j := range 4000 {
				idx := (j*4099 + v*131) % len(next)
				next[idx] ^= byte(v + 1)
			}
			bins[v] = next
		}
	}

	versions := []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0"}
	serve := b.TempDir()
	srv := httptest.NewServer(http.FileServer(http.Dir(serve)))
	defer srv.Close()

	// Build published archives for v1..v3 (newest first in manifest: 1.3.0, 1.2.0, 1.1.0).
	writeApp := func(dir string, vIdx int) []string {
		if err := os.MkdirAll(filepath.Join(dir, "App.app", "Contents", "MacOS"), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "App.app", "Contents", "Resources"), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "App.app", "Contents", "MacOS", "App"), bins[vIdx], 0o755); err != nil {
			b.Fatal(err)
		}
		plist := fmt.Sprintf(`<?xml version="1.0"?><plist><dict><key>CFBundleVersion</key><string>%s</string></dict></plist>`, versions[vIdx])
		if err := os.WriteFile(filepath.Join(dir, "App.app", "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "App.app", "Contents", "Resources", "static.dat"), bytes.Repeat([]byte("asset-unchanged-"), 1024), 0o644); err != nil {
			b.Fatal(err)
		}
		return []string{"App.app"}
	}

	published := update.Manifest{Version: versions[2]}
	var archives [3]update.Archive
	for idx, vIdx := range []int{2, 1, 0} {
		dir := filepath.Join(b.TempDir(), versions[vIdx])
		entries := writeApp(dir, vIdx)
		var buf bytes.Buffer
		if err := update.WriteArchive(&buf, dir, entries, "App.app/Contents/MacOS/App"); err != nil {
			b.Fatal(err)
		}
		name := fmt.Sprintf("app-%s-darwin-arm64.tar.gz", versions[vIdx])
		if err := os.WriteFile(filepath.Join(serve, name), buf.Bytes(), 0o644); err != nil {
			b.Fatal(err)
		}
		sum := sha256.Sum256(buf.Bytes())
		archives[idx] = update.Archive{
			Version:   versions[vIdx],
			URL:       srv.URL + "/" + name,
			Size:      int64(buf.Len()),
			Signature: update.Sign(priv, sum[:]),
		}
	}
	published.URL = archives[0].URL
	published.Size = archives[0].Size
	published.Signature = archives[0].Signature
	published.Previous = []update.Archive{archives[1], archives[2]}
	manifestBytes, err := json.Marshal(published)
	if err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serve, update.ManifestName("darwin-arm64")), manifestBytes, 0o644); err != nil {
		b.Fatal(err)
	}

	// Stage the new version (v1.4.0) once and compute its archive size for m.Size.
	newStageBase := b.TempDir()
	entries := writeApp(newStageBase, 3)
	var newArc bytes.Buffer
	if err := update.WriteArchive(&newArc, newStageBase, entries, "App.app/Contents/MacOS/App"); err != nil {
		b.Fatal(err)
	}
	newArcSize := int64(newArc.Len())

	deltas := 3
	c := &Config{
		root:       b.TempDir(),
		Name:       "App",
		Identifier: "com.example.bench",
		Version:    versions[3],
		Updates:    &Updates{PublicKey: base64.StdEncoding.EncodeToString(pub), URL: srv.URL, Deltas: &deltas},
	}
	key, err := c.signingKeys()
	if err != nil {
		b.Fatal(err)
	}

	// Silence console logs during benchmark.
	con.mu.Lock()
	oldConW := con.w
	con.w = io.Discard
	con.mu.Unlock()
	b.Cleanup(func() {
		con.mu.Lock()
		con.w = oldConW
		con.mu.Unlock()
	})

	var last []update.Delta
	var files []string
	for b.Loop() {
		for _, f := range files {
			if err := os.Remove(f); err != nil {
				b.Fatal(err)
			}
		}
		m := update.Manifest{Version: c.Version, Size: newArcSize}
		files, err = writeDeltas(c, key, newStageBase, "darwin-arm64", entries, &m, 3)
		if err != nil {
			b.Fatal(err)
		}
		if len(m.Deltas) != 3 {
			b.Fatalf("got %d deltas, want 3", len(m.Deltas))
		}
		// The same key signs the digest on every iteration. Check that
		// scheduling never changes a delta or its place in the manifest.
		for i, d := range m.Deltas {
			if d.From != archives[i].Version || last != nil && d.Signature != last[i].Signature {
				b.Fatalf("delta %d from %s changed between runs or is out of order", i, d.From)
			}
		}
		last = m.Deltas
	}

	// Apply the last set outside the timed loop.
	var totalDeltaBytes int64
	for i, d := range last {
		totalDeltaBytes += d.Size
		oldDir := filepath.Join(b.TempDir(), "old-"+d.From)
		writeApp(oldDir, 2-i)
		f, err := os.Open(filepath.Join(newStageBase, filepath.Base(d.URL)))
		if err != nil {
			b.Fatal(err)
		}
		outDir := filepath.Join(b.TempDir(), "out-"+d.From)
		err = update.ApplyDelta(f, d.Size, d.From, c.Version, filepath.Join(oldDir, "App.app"), outDir)
		f.Close()
		if err != nil {
			b.Fatalf("ApplyDelta from %s failed: %v", d.From, err)
		}
		got, err := os.ReadFile(filepath.Join(outDir, "Contents", "MacOS", "App"))
		if err != nil || !bytes.Equal(got, bins[3]) {
			b.Fatalf("ApplyDelta from %s produced mismatched binary (len=%d, want %d, err=%v)", d.From, len(got), len(bins[3]), err)
		}
	}
	b.ReportMetric(float64(totalDeltaBytes), "3-deltas-bytes")
	b.ReportMetric(float64(newArcSize), "archive-bytes")
}
