package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSwapExecutable(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "new.bin")
	dst := filepath.Join(dir, "app")
	if err := os.WriteFile(src, []byte("new-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old-content"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := swapExecutable(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new-content" {
		t.Fatalf("content = %q", got)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("dst should remain executable, mode = %v", info.Mode())
	}
}

func TestExtractTarGzBinary(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "pkg.tar.gz")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	payload := []byte("#!/bin/sh\necho hi\n")
	if err := tw.WriteHeader(&tar.Header{Name: "pkg/quaver-astra", Mode: 0o755, Size: int64(len(payload)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(payload); err != nil {
		t.Fatal(err)
	}
	_ = tw.WriteHeader(&tar.Header{Name: "pkg/README.md", Mode: 0o644, Size: 3, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("hi\n"))
	tw.Close()
	gz.Close()
	f.Close()

	bin, err := extractTarGzBinary(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(bin)
	got, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("bin content = %q", got)
	}
}

func TestApplyWindowsZip(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "pkg.zip")
	zf, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	addZipFile(t, zw, "quaver-astra-1.2.3-windows-amd64/quaver-astra.exe", "new-exe")
	addZipFile(t, zw, "quaver-astra-1.2.3-windows-amd64/mpv/mpv.exe", "mpv")
	addZipFile(t, zw, "quaver-astra-1.2.3-windows-amd64/README.md", "readme")
	zw.Close()
	zf.Close()

	// 模拟已有的便携目录。
	install := filepath.Join(dir, "install")
	if err := os.MkdirAll(filepath.Join(install, "mpv"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(install, "quaver-astra.exe")
	if err := os.WriteFile(exe, []byte("old-exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(install, "mpv", "mpv.exe"), []byte("old-mpv"), 0o755); err != nil {
		t.Fatal(err)
	}

	a := Asset{Name: "Quaver-Astra-1.2.3-windows-amd64.zip"}
	if err := Apply(FormWindowsZip, exe, archive, a); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new-exe" {
		t.Fatalf("exe content = %q", got)
	}
	mpv, err := os.ReadFile(filepath.Join(install, "mpv", "mpv.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if string(mpv) != "mpv" {
		t.Fatalf("mpv content = %q", mpv)
	}
}

func TestApplyUnsupportedReturnsManual(t *testing.T) {
	err := Apply(FormDarwinApp, "/Applications/Quaver Astra.app/Contents/MacOS/quaver-astra", "/tmp/x", Asset{Name: "x.dmg"})
	if err != ErrManualInstall {
		t.Fatalf("err = %v, want ErrManualInstall", err)
	}
}

func TestApplySystemPackageRejectsUnknownAsset(t *testing.T) {
	err := Apply(FormSystemPackage, "/usr/bin/quaver-astra", "/tmp/x.tar.gz", Asset{Name: "x.tar.gz"})
	if err == nil || errors.Is(err, ErrManualInstall) {
		t.Fatalf("err = %v, want package format error", err)
	}
}

// TestDetectAppImage 守住「在别的 AppImage 里启动便携二进制」的回归：
// APPIMAGE/APPDIR 会被子进程继承，旧逻辑只看 APPIMAGE 非空，于是 12.60
// 便携版更新时把 OpenCode 的 AppImage 覆盖成 Quaver Astra，重启仍是 12.60
// 并反复提示更新。只有 exe 位于 APPDIR 挂载目录内时才能认作 AppImage。
func TestDetectAppImage(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "mount")
	if err := os.MkdirAll(filepath.Join(appDir, "usr", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(appDir, "usr", "bin", "quaver-astra")
	if err := os.WriteFile(inside, []byte("appimage payload"), 0o755); err != nil {
		t.Fatal(err)
	}
	img := filepath.Join(root, "Quaver-Astra.AppImage")
	if err := os.WriteFile(img, []byte("runtime"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "portable", "quaver-astra")
	if err := os.MkdirAll(filepath.Dir(outside), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("portable binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := func(img, dir string) func(string) string {
		return func(key string) string {
			switch key {
			case "APPIMAGE":
				return img
			case "APPDIR":
				return dir
			default:
				return ""
			}
		}
	}

	if form, exe := detect("linux", inside, env(img, appDir)); form != FormAppImage || exe != img {
		t.Fatalf("real AppImage detect = %v,%q want %v,%q", form, exe, FormAppImage, img)
	}
	// 继承自另一个 AppImage 的环境：exe 在挂载目录外，必须仍是便携二进制。
	if form, exe := detect("linux", outside, env(img, appDir)); form != FormBinary || exe != outside {
		t.Fatalf("inherited APPIMAGE detect = %v,%q want %v,%q", form, exe, FormBinary, outside)
	}
	if form, exe := detect("linux", outside, env(img, "")); form != FormBinary || exe != outside {
		t.Fatalf("missing APPDIR detect = %v,%q want %v,%q", form, exe, FormBinary, outside)
	}
	if form, exe := detect("linux", inside, env(filepath.Join(root, "missing.AppImage"), appDir)); form != FormBinary || exe != inside {
		t.Fatalf("missing image detect = %v,%q want %v,%q", form, exe, FormBinary, inside)
	}
	if got := appImageOf("relative.AppImage", appDir, inside); got != "" {
		t.Fatalf("relative APPIMAGE accepted: %q", got)
	}
}

func TestZipSlipRejected(t *testing.T) {
	dest := t.TempDir()
	if _, err := zipSafeJoin(dest, "../evil"); err == nil {
		t.Fatal("expected zip slip to be rejected")
	}
	if _, err := zipSafeJoin(dest, "ok/file"); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

func addZipFile(t *testing.T, zw *zip.Writer, name, content string) {
	t.Helper()
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
}
