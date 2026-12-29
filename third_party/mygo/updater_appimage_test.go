//go:build !js

package mygo

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/update"
)

// appImageUpdate serves image as the AppImage of version 99.0.0 and
// returns its manifest, public key and private key.
func appImageUpdate(t *testing.T, image string) (update.Manifest, string, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(image))
	}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256([]byte(image))
	sig := update.Sign(priv, sum[:])
	archiveFile := update.File{App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: "99.0.0"}
	imgFile := update.File{App: packageIdentifier, Kind: "appimage", Target: updateTarget(), Version: "99.0.0"}
	return update.Manifest{
		Version:    "99.0.0",
		URL:        srv.URL + "/app.tar.gz",
		Size:       1,
		Signature:  sig,
		Signature2: update.SignFile(priv, archiveFile, sum[:]),
		AppImage: &update.Image{
			URL:        srv.URL + "/app.AppImage",
			Size:       int64(len(image)),
			Signature:  sig,
			Signature2: update.SignFile(priv, imgFile, sum[:]),
		},
	}, base64.StdEncoding.EncodeToString(pub), priv
}

// elfImage is the start of an AppImage, an executable for machine, then
// what tells it apart.
func elfImage(machine uint16, rest string) string {
	h := make([]byte, 20)
	copy(h, "\x7fELF")
	h[18], h[19] = byte(machine), byte(machine>>8)
	return string(h) + rest
}

// newImage is an AppImage for this machine.
var newImage = elfImage(elfMachine(runtime.GOARCH), "new image")

// An AppImage is replaced whole by the update's, at its path, still
// executable, keeping the previous AppImage beside it for rollback; a bad
// signature, a statement of another kind/version/target, a short download,
// an image that is no ELF of this machine, or none, leaves it as it was.
// Nothing but the previous version (on success) is left next to it.
func TestInstallAppImage(t *testing.T) {
	if runtime.GOOS == "windows" || elfMachine(runtime.GOARCH) == 0 {
		t.Skip("AppImages are Linux's, on amd64 and arm64")
	}
	ctx := context.Background()
	m, key, priv := appImageUpdate(t, newImage)
	dir := t.TempDir()
	target := filepath.Join(dir, "my-app-1.0.0-linux-x86_64.AppImage")
	write := func() {
		t.Helper()
		os.RemoveAll(previousDir(target))
		if err := os.WriteFile(target, []byte("old image"), 0o750); err != nil {
			t.Fatal(err)
		}
		os.Chmod(target, 0o750)
	}
	noWorkLeft := func(what string) {
		t.Helper()
		if left := leftoversBeside(target); len(left) > 0 {
			t.Errorf("%s left behind: %q", what, left)
		}
	}
	unchanged := func(what string) {
		t.Helper()
		if b, _ := os.ReadFile(target); string(b) != "old image" {
			t.Errorf("%s changed the AppImage to %q", what, b)
		}
		if _, err := os.Stat(previousDir(target)); err == nil {
			t.Errorf("%s wrote previousDir", what)
		}
		noWorkLeft(what)
	}

	write()
	if err := installAppImage(ctx, httpGet, m, key, "1.0.0", target, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(target); string(b) != newImage {
		t.Errorf("after the update %q", b)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o751 {
		t.Errorf("mode %v %v, want the old one, executable by all", info.Mode(), err)
	}
	if b, err := os.ReadFile(filepath.Join(previousDir(target), filepath.Base(target))); err != nil || string(b) != "old image" {
		t.Errorf("previous AppImage = %q, %v", b, err)
	}
	noWorkLeft("an update")
	// Another one before the app restarts keeps the version that runs.
	if err := installAppImage(ctx, httpGet, m, key, "1.0.0", target, nil); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(previousDir(target), filepath.Base(target))); err != nil || string(b) != "old image" {
		t.Errorf("previous AppImage after another update = %q, %v", b, err)
	}
	noWorkLeft("another update")

	write()
	bad := m
	bad.AppImage = &update.Image{URL: m.AppImage.URL, Size: m.AppImage.Size, Signature: m.AppImage.Signature, Signature2: base64.StdEncoding.EncodeToString(make([]byte, 64))}
	if err := installAppImage(ctx, httpGet, bad, key, "1.0.0", target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
		t.Errorf("bad signature2: %v", err)
	}
	unchanged("a bad signature2")

	// Signed as an archive, or for another version or target: refused.
	sum := sha256.Sum256([]byte(newImage))
	for what, f := range map[string]update.File{
		"signed as archive": {App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: "99.0.0"},
		"wrong version":     {App: packageIdentifier, Kind: "appimage", Target: updateTarget(), Version: "98.0.0"},
		"wrong target":      {App: packageIdentifier, Kind: "appimage", Target: "linux-other", Version: "99.0.0"},
	} {
		write()
		wrong := m
		wrong.AppImage = &update.Image{URL: m.AppImage.URL, Size: m.AppImage.Size, Signature: m.AppImage.Signature, Signature2: update.SignFile(priv, f, sum[:])}
		if err := installAppImage(ctx, httpGet, wrong, key, "1.0.0", target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
			t.Errorf("%s: %v", what, err)
		}
		unchanged(what)
	}

	write()
	short := m
	short.AppImage = &update.Image{URL: m.AppImage.URL, Size: m.AppImage.Size + 1, Signature: m.AppImage.Signature, Signature2: m.AppImage.Signature2}
	if err := installAppImage(ctx, httpGet, short, key, "1.0.0", target, nil); err == nil {
		t.Error("an AppImage shorter than the manifest says was installed")
	}
	unchanged("a short download")

	// Signed with the app's key as an AppImage, but not an ELF of this
	// machine: refused by checkAppImage.
	other := elfMachine("amd64")
	if runtime.GOARCH == "amd64" {
		other = elfMachine("arm64")
	}
	for what, image := range map[string]string{"an archive": "\x1f\x8b gzip", "another machine's AppImage": elfImage(other, "")} {
		write()
		wrong, wrongKey, _ := appImageUpdate(t, image)
		if err := installAppImage(ctx, httpGet, wrong, wrongKey, "1.0.0", target, nil); err == nil {
			t.Errorf("%s was installed", what)
		}
		unchanged(what)
	}

	write()
	none := m
	none.AppImage = nil
	if err := installAppImage(ctx, httpGet, none, key, "1.0.0", target, nil); err == nil {
		t.Error("an update without an AppImage was installed")
	}
	unchanged("an update without an AppImage")

	// Canceled before commit leaves the AppImage untouched.
	write()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := installAppImage(canceled, httpGet, m, key, "1.0.0", target, nil); err == nil {
		t.Error("a canceled update was installed")
	}
	unchanged("a canceled update")
}

// An AppImage built with post-quantum keys checks them on Check and
// Install, refusing missing, forged or relabeled signatures.
func TestInstallAppImagePostQuantum(t *testing.T) {
	if runtime.GOOS == "windows" || elfMachine(runtime.GOARCH) == 0 {
		t.Skip("AppImages are Linux's, on amd64 and arm64")
	}
	ctx := context.Background()
	keys := pqKeys(t, "ml-dsa-65", "slh-dsa-sha2-128f")
	m, key, _ := appImageUpdate(t, newImage)
	imgFile := update.File{App: packageIdentifier, Kind: "appimage", Target: updateTarget(), Version: m.Version}
	m.AppImage.Signatures = signedPQ(t, keys, m.AppImage.URL, imgFile)

	dir := t.TempDir()
	target := filepath.Join(dir, "my-app.AppImage")
	write := func() {
		t.Helper()
		os.RemoveAll(previousDir(target))
		if err := os.WriteFile(target, []byte("old image"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Missing, forged, or relabeled PQ signatures are refused.
	for i, s := range m.AppImage.Signatures {
		write()
		missing := m
		img := *m.AppImage
		img.Signatures = slices.Delete(slices.Clone(m.AppImage.Signatures), i, i+1)
		missing.AppImage = &img
		if err := installAppImage(ctx, httpGet, missing, key, "1.0.0", target, nil); err == nil {
			t.Errorf("without %s: installed", s.Algorithm)
		}
		if b, _ := os.ReadFile(target); string(b) != "old image" {
			t.Errorf("without %s: changed target", s.Algorithm)
		}

		write()
		forged := m
		img2 := *m.AppImage
		img2.Signatures = slices.Clone(m.AppImage.Signatures)
		img2.Signatures[i].Signature = base64.StdEncoding.EncodeToString(make([]byte, 64))
		forged.AppImage = &img2
		if err := installAppImage(ctx, httpGet, forged, key, "1.0.0", target, nil); err == nil {
			t.Errorf("forged %s: installed", s.Algorithm)
		}
	}

	write()
	relabeled := m
	img := *m.AppImage
	img.Signatures = signedPQ(t, keys, m.AppImage.URL, update.File{App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: m.Version})
	relabeled.AppImage = &img
	if err := installAppImage(ctx, httpGet, relabeled, key, "1.0.0", target, nil); err == nil {
		t.Error("PQ signature of kind archive accepted for appimage")
	}

	// Valid PQ signatures succeed.
	write()
	if err := installAppImage(ctx, httpGet, m, key, "1.0.0", target, nil); err != nil {
		t.Fatalf("with valid PQ signatures: %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != newImage {
		t.Errorf("after valid PQ update: %q", b)
	}
}

// An app running as an AppImage checks for and installs updates when its
// releases have AppImages, through the link it may have been started by,
// which stays a link; an app whose releases have none keeps updates off,
// a release without a signed AppImage is refused, rollback restores the
// previous AppImage and skipsUpdate skips the rolled-back version.
func TestUpdaterAppImage(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("APPIMAGE is set by the runtime of AppImages, on Linux")
	}
	ctx := context.Background()
	m, key, _ := appImageUpdate(t, newImage)
	saved := [...]string{packageUpdateFeed, packageUpdateKey, packageAppImage}
	t.Cleanup(func() {
		packageUpdateFeed, packageUpdateKey, packageAppImage = saved[0], saved[1], saved[2]
		Updater.SetSource(nil)
	})
	packageUpdateFeed, packageUpdateKey = "https://example.com/update.json", key
	t.Setenv("MYGO_ENV", "production")
	dir := t.TempDir()
	real := filepath.Join(dir, "my-app-1.0.0-linux-x86_64.AppImage")
	if err := os.WriteFile(real, []byte("old image"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "my-app.AppImage")
	if err := os.Symlink(filepath.Base(real), link); err != nil {
		t.Fatal(err)
	}
	rolledBack := filepath.Join(t.TempDir(), "mygo-rolled-back")
	oldFile := rolledBackFile
	rolledBackFile = func() (string, error) { return rolledBack, nil }
	t.Cleanup(func() { rolledBackFile = oldFile })
	var started []string
	oldStart := startRestored
	startRestored = func(target string) bool { started = append(started, target); return true }
	t.Cleanup(func() { startRestored = oldStart })

	t.Setenv("APPIMAGE", link)
	src := &testSource{m: m}
	Updater.SetSource(src)

	// Set for an app the AppImage started, which runs from elsewhere, or
	// with relative paths or APPDIR == exe: not the app's AppImage.
	t.Setenv("APPDIR", t.TempDir())
	packageAppImage = "1"
	if p := appImage(); p != "" {
		t.Errorf("an AppImage that started the app taken for its own: %s", p)
	}
	t.Setenv("APPDIR", startExe)
	if p := appImage(); p != "" {
		t.Errorf("APPDIR equal to executable taken for AppImage: %s", p)
	}
	// The runtime's mount, which the test binary stands for.
	t.Setenv("APPDIR", filepath.Dir(startExe))
	if appImage() != link {
		t.Fatal("the AppImage the app runs from not found")
	}

	packageAppImage = ""
	if Updater.Enabled() {
		t.Error("updates on in an AppImage of an app whose releases have none")
	}
	if _, err := Updater.Check(ctx); !errors.Is(err, ErrUpdatesDisabled) {
		t.Errorf("Check: %v", err)
	}

	packageAppImage = "1"
	if !Updater.Enabled() {
		t.Fatal("updates off in an AppImage of an app whose releases have one")
	}
	src.m.AppImage = nil
	if up, err := Updater.Check(ctx); err == nil || up != nil {
		t.Errorf("a release without an AppImage: %+v, %v", up, err)
	}
	noSig2 := *m.AppImage
	noSig2.Signature2 = ""
	src.m.AppImage = &noSig2
	if up, err := Updater.Check(ctx); err == nil || up != nil || !strings.Contains(err.Error(), "signature2") {
		t.Errorf("an AppImage without signature2: %+v, %v", up, err)
	}
	src.m = m
	up, err := Updater.Check(ctx)
	if err != nil || up == nil || up.Version != "99.0.0" {
		t.Fatalf("Check = %+v, %v", up, err)
	}
	// The source's Open downloads only service: URLs; the feed's through
	// httpGet, as this one.
	up.source = nil
	if err := up.Install(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(real); string(b) != newImage {
		t.Errorf("after the update %q", b)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link the app started by is no longer one: %v %v", info, err)
	}

	// Rollback: first start of 99.0.0 fails without proving itself, so the
	// next start puts the old AppImage back and Check skips 99.0.0.
	prev := previousDir(real)
	if filepath.Dir(prev) != dir {
		t.Fatalf("previousDir = %s, want it beside %s", prev, real)
	}
	if checkUpdatedStart(real, "99.0.0") {
		t.Fatal("the first start was rolled back")
	}
	firstStart.Lock()
	firstStart.lock.Close()
	firstStart.lock = nil
	firstStart.Unlock()
	if !checkUpdatedStart(real, "99.0.0") || len(started) != 1 || started[0] != real {
		t.Fatalf("second start after failed first start: started %q", started)
	}
	if b, _ := os.ReadFile(real); string(b) != "old image" {
		t.Errorf("after rollback AppImage = %q, want old image", b)
	}
	if _, err := os.Stat(prev); err == nil {
		t.Error("previousDir stayed after rollback")
	}
	if v := Updater.RolledBack(); v != "99.0.0" {
		t.Errorf("RolledBack = %q, want 99.0.0", v)
	}
	if up, err := Updater.Check(ctx); err != nil || up != nil {
		t.Errorf("Check offered rolled-back version: %+v, %v", up, err)
	}

	// Re-install and prove start: ConfirmStart deletes previousDir.
	os.Remove(rolledBack)
	up, err = Updater.Check(ctx)
	if err != nil || up == nil {
		t.Fatalf("Check after clearing rollback = %+v, %v", up, err)
	}
	up.source = nil
	if err := up.Install(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if checkUpdatedStart(real, "99.0.0") {
		t.Fatal("first start was rolled back")
	}
	Updater.ConfirmStart()
	deletingPrevious.Wait()
	if _, err := os.Stat(prev); err == nil {
		t.Error("previousDir stayed after ConfirmStart")
	}

	// What an update stopped in the middle left is removed at launch, and
	// nothing else.
	left := filepath.Join(dir, workPattern(real)+"123")
	os.MkdirAll(left, 0o755)
	os.WriteFile(filepath.Join(left, filepath.Base(real)), []byte("half"), 0o644)
	cleanUpdateLeftovers()
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Errorf("the leftover of an update stays: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("%d entries next to the AppImage, want it and its link", len(entries))
	}
}
