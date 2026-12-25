// Package update holds what the updater of package mygo and `mygo build`
// share: the update manifest, signatures, versions, and the formats of
// archives and delta updates.
package update

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/internal/update/version"
)

// Manifest describes the latest version of an app for one target (such as
// darwin-arm64), published as update-<target>.json next to the archive.
type Manifest struct {
	Version string `json:"version"`
	// Notes are the release notes, in Markdown.
	Notes string `json:"notes,omitempty"`
	// Changelog holds notes of earlier releases, newest first.
	Changelog ReleaseHistory `json:"changelog,omitempty"`
	// Date is when the version was built, in RFC 3339 format.
	Date string `json:"date,omitempty"`
	// URL of the archive, its size in bytes and the Ed25519 signature of
	// its SHA-256 digest, in base64, which apps built before Signature2
	// check; Signature2 signs the archive's Statement, which apps check now.
	URL        string `json:"url"`
	Size       int64  `json:"size"`
	Signature  string `json:"signature"`
	Signature2 string `json:"signature2,omitempty"`
	// Signatures sign the archive's Statement too, with the post-quantum
	// algorithms of updates.publicKeys (package pq).
	Signatures []Signature `json:"signatures,omitempty"`
	// AppImage is the app as an AppImage, on Linux, which an app running
	// as one replaces itself with, when the release has one.
	AppImage *Image `json:"appImage,omitempty"`
	// Deltas update earlier versions with smaller downloads (delta.go).
	Deltas []Delta `json:"deltas,omitempty"`
	// Previous are the archives of the versions before, newest first,
	// which `mygo build` makes the deltas of the next version from.
	Previous []Archive `json:"previous,omitempty"`
}

// Delta is a delta update of the app of version From, signed like the
// archive.
type Delta struct {
	From       string      `json:"from"`
	URL        string      `json:"url"`
	Size       int64       `json:"size"`
	Signature  string      `json:"signature"`
	Signature2 string      `json:"signature2,omitempty"`
	Signatures []Signature `json:"signatures,omitempty"`
}

// Archive is the archive of an earlier version. Only `mygo build` reads it,
// checking Signature, so it carries no post-quantum Signatures, which would
// make manifests larger for nothing.
type Archive struct {
	Version    string `json:"version"`
	URL        string `json:"url"`
	Size       int64  `json:"size"`
	Signature  string `json:"signature"`
	Signature2 string `json:"signature2,omitempty"`
}

// Signature is a signature of a file's Statement with a post-quantum
// algorithm (package pq), in base64.
type Signature struct {
	Algorithm string `json:"algorithm"`
	Signature string `json:"signature"`
}

// Image is a file that replaces the app whole, as an AppImage does: its
// URL, its size in bytes and its signatures, as the manifest's archive
// has them.
type Image struct {
	URL        string      `json:"url"`
	Size       int64       `json:"size"`
	Signature  string      `json:"signature"`
	Signature2 string      `json:"signature2,omitempty"`
	Signatures []Signature `json:"signatures,omitempty"`
}

// MissingSignature returns the first algorithm of keys, the post-quantum
// public keys an app is built with (pq.FormatKeys), that sigs hold no
// signature of, or "".
func MissingSignature(keys string, sigs []Signature) string {
	if keys == "" {
		return ""
	}
	for pair := range strings.SplitSeq(keys, ",") {
		name, _, _ := strings.Cut(pair, ":")
		if !slices.ContainsFunc(sigs, func(s Signature) bool { return s.Algorithm == name }) {
			return name
		}
	}
	return ""
}

// Delta returns the delta update of version from, or nil.
func (m *Manifest) Delta(from string) *Delta {
	for i, d := range m.Deltas {
		if d.From == from {
			return &m.Deltas[i]
		}
	}
	return nil
}

// ManifestName is the file name of the manifest of target.
func ManifestName(target string) string { return "update-" + target + ".json" }

// Limits of what an app downloads.
const (
	MaxManifestSize = 1 << 20
	MaxArchiveSize  = 1 << 30
)

// Keys are stored in base64: the 32-byte public key and the 64-byte
// private key of Ed25519.

// ParsePublicKey decodes a public key.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("invalid update public key")
	}
	return ed25519.PublicKey(b), nil
}

// ParsePrivateKey decodes a private key.
func ParsePrivateKey(s string) (ed25519.PrivateKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(b) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid update private key")
	}
	return ed25519.PrivateKey(b), nil
}

// Sign signs the SHA-256 digest of an archive.
func Sign(key ed25519.PrivateKey, digest []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, digest))
}

// Verify checks the signature of the SHA-256 digest of an archive.
func Verify(key ed25519.PublicKey, digest []byte, signature string) error {
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil || !ed25519.Verify(key, digest, sig) {
		return errors.New("the update is not signed with the app's key")
	}
	return nil
}

// File is what a file of an update is, which Signature2 signs with its
// digest: the bare digest Signature signs says nothing of it, so a feed
// could serve, signed with the app's key, the archive of an older version,
// of another platform, of another app signed with the same key, or a delta
// as an archive.
type File struct {
	// App is the identifier of the app (mygo.config.ts' identifier): a
	// developer may sign the updates of several apps with one key.
	App string
	// Kind is "archive", "delta" or "appimage".
	Kind string
	// Target is the platform of the app, as darwin-arm64 or
	// darwin-universal, the name of its manifest has.
	Target string
	// Version is the version the file installs; From, a delta's, the
	// version it updates.
	Version, From string
}

// Statement is the message that signs the file f of SHA-256 digest digest:
// a line of the format, then one of each of f's fields and of the digest.
func (f File) Statement(digest []byte) []byte {
	return fmt.Appendf(nil, "mygo-update-file-2\napp %s\nkind %s\ntarget %s\nversion %s\nfrom %s\nsha256 %x\n", f.App, f.Kind, f.Target, f.Version, f.From, digest)
}

// SignFile signs the statement of the file f of SHA-256 digest digest.
func SignFile(key ed25519.PrivateKey, f File, digest []byte) string {
	return Sign(key, f.Statement(digest))
}

// VerifyFile checks the signature of the statement of the file f of
// SHA-256 digest digest.
func VerifyFile(key ed25519.PublicKey, f File, digest []byte, signature string) error {
	if Verify(key, f.Statement(digest), signature) != nil {
		what := f.Version
		if f.App != "" {
			what = f.App + " " + f.Version
		}
		return fmt.Errorf("the update is not signed with the app's key as the %s of %s for %s", f.Kind, what, f.Target)
	}
	return nil
}

// Compare compares versions such as 1.2.3 and 1.3.0-beta.1 like semantic
// versioning does: numbers numerically, a pre-release before its release.
func Compare(a, b string) int { return version.Compare(a, b) }

// archiveFileMode returns the permissions of a regular file in an archive or
// delta: 0755 for the named executables, 0644 for other files built on
// Windows (whose FileInfo carries 0666, which extracted files would keep),
// and mode as on disk otherwise.
func archiveFileMode(rel string, mode fs.FileMode, executables []string) fs.FileMode {
	if len(executables) == 0 {
		return mode
	}
	if slices.Contains(executables, rel) {
		return 0o755
	}
	if runtime.GOOS == "windows" {
		return 0o644
	}
	return mode
}

// WriteArchive writes the entries of dir (files, directories and symbolic
// links, with their permissions) as a gzip compressed tar archive. The
// names in executables are regular files that get mode 0755 whatever their
// mode on disk: a build on Windows leaves no executable bit on its files.
func WriteArchive(w io.Writer, dir string, entries []string, executables ...string) error {
	gz, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		err := filepath.WalkDir(filepath.Join(dir, entry), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			link := ""
			if info.Mode()&fs.ModeSymlink != 0 {
				if link, err = os.Readlink(p); err != nil {
					return err
				}
			}
			hdr, err := tar.FileInfoHeader(info, link)
			if err != nil {
				return err
			}
			hdr.Name = filepath.ToSlash(rel)
			if d.IsDir() {
				hdr.Name += "/"
			}
			if len(executables) > 0 {
				switch {
				case info.Mode().IsRegular():
					if m := archiveFileMode(filepath.ToSlash(rel), info.Mode().Perm(), executables); m != info.Mode().Perm() {
						hdr.Mode = int64(m)
					}
				case runtime.GOOS == "windows" && d.IsDir():
					hdr.Mode = 0o755
				}
			}
			hdr.Uid, hdr.Gid, hdr.Uname, hdr.Gname = 0, 0, "", ""
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if info.Mode().IsRegular() {
				f, err := os.Open(p)
				if err != nil {
					return err
				}
				_, err = io.Copy(tw, f)
				f.Close()
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// MaxUnpackedSize is the most an update archive may unpack to: more is
// refused, so that a small archive that inflates without end cannot fill
// the disk.
var MaxUnpackedSize int64 = 8 << 30

// ExtractArchive unpacks an archive of WriteArchive into dir. It refuses
// entries outside dir, links pointing out of it, anything but files,
// directories and symbolic links, and more than MaxUnpackedSize bytes.
// It writes through an os.Root of dir, so that no entry reaches outside it
// through a link another entry made, as a check of each link's text alone
// would let a chain of them do.
func ExtractArchive(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	tr := tar.NewReader(gz)
	var written int64
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := path.Clean(hdr.Name)
		if !fs.ValidPath(name) || name == "." {
			return fmt.Errorf("invalid path in update archive: %q", hdr.Name)
		}
		target := filepath.FromSlash(name)
		mode := fs.FileMode(hdr.Mode).Perm()
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := root.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := root.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := root.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o200)
			if err != nil {
				return err
			}
			n, err := io.Copy(f, io.LimitReader(tr, MaxUnpackedSize-written+1))
			written += n
			if err == nil && written > MaxUnpackedSize {
				err = fmt.Errorf("update archive unpacks to more than %d bytes", MaxUnpackedSize)
			}
			if err == nil {
				err = f.Chmod(mode)
			}
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			if !safeLinkTarget(name, hdr.Linkname) {
				return fmt.Errorf("update archive link %q points outside the app", hdr.Name)
			}
			if err := root.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := root.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported entry in update archive: %q", hdr.Name)
		}
	}
}

// safeLinkTarget reports whether a symlink at entryPath pointing to target
// stays within the app directory on both Unix and Windows.
func safeLinkTarget(entryPath, target string) bool {
	if target == "" || strings.Contains(target, "\\") || path.IsAbs(target) {
		return false
	}
	if len(target) >= 2 && target[1] == ':' && (target[0] >= 'a' && target[0] <= 'z' || target[0] >= 'A' && target[0] <= 'Z') {
		return false
	}
	return fs.ValidPath(path.Join(path.Dir(entryPath), target))
}
