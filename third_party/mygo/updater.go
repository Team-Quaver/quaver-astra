//go:build !js

package mygo

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/internal/update"
)

// Set by `mygo build` with -ldflags -X when mygo.config.ts configures updates:
// the manifest of this build's target, or with a tag prefix on GitHub its
// feed in the newest tagged release (update.TaggedFeed), the public key
// updates must be signed with, the post-quantum public keys of
// updates.publicKeys, which must have signed them too
// (pq.FormatKeys), the target the build is of, as darwin-universal, which
// its updates are signed for, and packageAppImage in Linux builds whose
// releases have an AppImage (linux.formats), which an app running as one
// updates itself from.
var (
	packageUpdateFeed   string
	packageUpdateKey    string
	packageUpdateKeys   string
	packageUpdateTarget string
	packageAppImage     string
)

// updateTarget is the target the app's updates are signed for: the one of
// its build, or the platform it runs on.
func updateTarget() string {
	if packageUpdateTarget != "" {
		return packageUpdateTarget
	}
	return runtime.GOOS + "-" + runtime.GOARCH
}

// startExe is the executable the app started from. On Linux, os.Executable
// reports the old file once an update replaced it.
var startExe, _ = os.Executable()

// UpdaterModule installs new versions of the app, which `mygo build`
// publishes when mygo.config.ts configures updates: signed archives and a
// manifest per platform. Use the Updater singleton:
//
//	update, err := mygo.Updater.Check(ctx)
//	if err == nil && update != nil {
//		if err := update.Install(ctx, nil); err == nil {
//			mygo.App.Relaunch()
//		}
//	}
type UpdaterModule struct{}

// Updater installs new versions of the app.
var Updater = &UpdaterModule{}

// prereleases is set while Check offers prereleases (SetPrereleases).
var prereleases atomic.Bool

// updateSource is the source of SetSource, nil for the feed of
// mygo.config.ts.
var updateSource atomic.Pointer[UpdateSource]

// UpdateSource is where Updater gets updates from instead of the feed that
// mygo.config.ts configures (SetSource): an update service the app already
// has, an endpoint that needs the user's credentials, or a channel the app
// chooses while it runs. It serves what `mygo build` publishes, from
// wherever the app keeps it, and Updater checks it as it checks the feed's:
// the archive and deltas must be signed with the key of updates.publicKey
// that the app was built with, or they are not installed.
type UpdateSource interface {
	// Manifest returns the manifest of the running platform: the JSON that
	// `mygo build` writes as update-<target>.json, such as
	// update-darwin-arm64.json, of at most 1 MiB.
	// prereleases reports whether the app offers them (SetPrereleases).
	Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error)
	// Open returns the file at url, which the manifest names: the archive
	// of the update or one of its deltas. The URL is the manifest's, so it
	// may be anything the source understands, such as an id of its own.
	Open(ctx context.Context, url string) (io.ReadCloser, error)
}

// SetSource makes Check read the manifest from s, and Install download the
// files it names through s, instead of from the feed of mygo.config.ts; nil
// restores the feed. Updates are still enabled only in builds with updates
// in mygo.config.ts (Enabled), which give the key that updates are checked
// with. An Update that Check returned keeps downloading from the source it
// came from. It may be called from any goroutine.
func (u *UpdaterModule) SetSource(s UpdateSource) {
	if s == nil {
		updateSource.Store(nil)
		return
	}
	updateSource.Store(&s)
}

// ErrUpdatesDisabled is returned by Check for builds without updates:
// development builds, and builds of apps without updates in mygo.config.ts.
var ErrUpdatesDisabled = errors.New("mygo: updates are not enabled for this build")

// Update is a newer version of the app, found by Updater.Check.
type Update struct {
	// Version of the update, and its release notes in Markdown. Notes can
	// include the releases between the running version and this update.
	Version string
	Notes   string
	// Date is when the update was built.
	Date time.Time

	manifest update.Manifest
	key      string
	// source is where the manifest came from, which serves its files.
	source UpdateSource
	// current is the version that Check compared with, which delta updates
	// update.
	current string
}

// Enabled reports whether the app can update itself: it was built with
// updates and can write where it is installed. Apps installed by a package
// manager, such as a .deb in /opt, are updated by it instead.
func (u *UpdaterModule) Enabled() bool {
	if packageUpdateFeed == "" || packageUpdateKey == "" || httpGet == nil || IsDev() {
		return false
	}
	target, err := installTarget()
	if err != nil {
		return false
	}
	probe, err := os.MkdirTemp(filepath.Dir(target), ".mygo-update-")
	if err != nil {
		return false
	}
	os.Remove(probe)
	return true
}

// Check asks the update feed, or the source of SetSource, for a version
// newer than the running one and returns it, or nil when the app is up to
// date.
func (u *UpdaterModule) Check(ctx context.Context) (*Update, error) {
	if !u.Enabled() {
		return nil, ErrUpdatesDisabled
	}
	var src UpdateSource = feedSource(packageUpdateFeed)
	if s := updateSource.Load(); s != nil {
		src = *s
	}
	up, err := checkUpdate(ctx, src, packageUpdateKey, App.Version(), prereleases.Load())
	if up != nil && skipsUpdate(up.Version) {
		return nil, nil // it was put back after its first start failed
	}
	if up != nil && appImage() != "" {
		if up.manifest.AppImage == nil {
			// Offered, it could not be installed.
			return nil, fmt.Errorf("mygo: checking for updates: %s has no AppImage", up.Version)
		}
		if up.manifest.AppImage.Signature2 == "" {
			return nil, fmt.Errorf("mygo: checking for updates: the AppImage of %s has no signature2: build it with this MyGo", up.Version)
		}
		if name := update.MissingSignature(packageUpdateKeys, up.manifest.AppImage.Signatures); name != "" {
			return nil, fmt.Errorf("mygo: checking for updates: the AppImage of %s has no %s signature", up.Version, name)
		}
	}
	return up, err
}

// SetPrereleases makes Check offer prereleases too, such as 1.3.0-beta.1,
// for the users of an app who chose its beta: with updates on GitHub,
// Check then reads the release of the highest version that is not a
// draft, through the GitHub API (usually one request a check), so that a
// release newer than the prereleases is offered too. Check never offers a
// version older than the running one, so turning it off waits for the
// release after the prerelease the app runs. Updates of updates.url are
// the manifest the server has, whichever is set. It is off at launch; the
// app keeps the user's choice and sets it again. It may be called from
// any goroutine.
func (u *UpdaterModule) SetPrereleases(on bool) { prereleases.Store(on) }

// Prereleases reports whether Check offers prereleases (SetPrereleases).
func (u *UpdaterModule) Prereleases() bool { return prereleases.Load() }

// RolledBack returns the version of an update that was undone, the first
// time it is called after that, so that the app can tell the user once:
// its first start ended before it showed a window, as when it crashed, and
// the next start put the version before back. Check offers that version no
// more, only a newer one. Empty otherwise.
func (u *UpdaterModule) RolledBack() string { return rolledBackOnce() }

// ConfirmStart tells that the first start of an update went well, so that
// the version it replaced, which is kept until then, is deleted. An app
// that shows a window has no need: its first window confirms it, and so
// does a normal quit. An app without windows, as one of the menu bar's,
// calls it once it is up.
func (u *UpdaterModule) ConfirmStart() { proveStart() }

// feedSource is the update feed that mygo.config.ts configures, the URL of
// a manifest or a feed that update.ResolveFeed resolves.
type feedSource string

func (f feedSource) Manifest(ctx context.Context, pre bool) (io.ReadCloser, error) {
	resolve := update.ResolveFeed
	if pre {
		resolve = update.ResolvePrereleaseFeed
	}
	feed, err := resolve(ctx, string(f), httpGet)
	if err != nil {
		return nil, err
	}
	return httpGet(ctx, feed)
}

func (f feedSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	return httpGet(ctx, url)
}

func checkUpdate(ctx context.Context, src UpdateSource, key, current string, pre bool) (*Update, error) {
	body, err := src.Manifest(ctx, pre)
	if err != nil {
		return nil, fmt.Errorf("mygo: checking for updates: %w", err)
	}
	defer body.Close()
	var m update.Manifest
	if err := json.UnmarshalRead(io.LimitReader(body, update.MaxManifestSize), &m); err != nil {
		return nil, fmt.Errorf("mygo: checking for updates: %w", err)
	}
	if m.Version == "" || m.URL == "" {
		return nil, errors.New("mygo: checking for updates: incomplete manifest")
	}
	if CompareUpdateVersions(m.Version, current) <= 0 {
		// Nothing newer, as the feed still has the release of an earlier
		// MyGo, signed without signature2, which offers nothing to check.
		return nil, nil
	}
	if m.Signature2 == "" {
		return nil, fmt.Errorf("mygo: checking for updates: the manifest of %s has no signature2: build it with this MyGo", m.Version)
	}
	// Not offered when Install would refuse it for want of a signature.
	if name := update.MissingSignature(packageUpdateKeys, m.Signatures); name != "" {
		return nil, fmt.Errorf("mygo: checking for updates: the manifest of %s has no %s signature", m.Version, name)
	}
	notes := m.NotesSince(current)
	m.Changelog = nil // The installer only needs the archive and delta metadata.
	up := &Update{Version: m.Version, Notes: notes, manifest: m, key: key, current: current, source: src}
	up.Date, _ = time.Parse(time.RFC3339, m.Date)
	return up, nil
}

// Install downloads the update, checks that it is signed with the app's
// key and replaces the app with it; progress, when not nil, is called with
// the bytes downloaded so far. When the update has a delta for the running
// version, only the delta is downloaded, unless it fails to make the new
// version: the whole update is downloaded then, and the progress starts
// over. The running app is not affected: the new version runs after
// App.Relaunch, or at the next launch.
//
// The app must be able to write where it is installed: a bundle in
// /Applications of an administrator, or an app directory the user owns on
// Linux and Windows. Apps installed by a package manager are updated by it.
// An app running as an AppImage replaces the AppImage file, at the same
// path, with the new version's (linux.formats).
func (up *Update) Install(ctx context.Context, progress func(downloaded, total int64)) error {
	target, err := installTarget()
	if err != nil {
		return err
	}
	get := httpGet
	if up.source != nil {
		get = up.source.Open
	}
	if appImage() != "" {
		if err := installAppImage(ctx, get, up.manifest, up.key, up.current, target, progress); err != nil {
			return fmt.Errorf("mygo: installing the update: %w", err)
		}
		return nil
	}
	if err := installUpdate(ctx, get, up.manifest, up.key, up.current, target, progress); err != nil {
		return fmt.Errorf("mygo: installing the update: %w", err)
	}
	switch runtime.GOOS {
	case "linux":
		// install.sh registered the desktop entry of the version it installed.
		if err := update.RefreshDesktopEntry(target, filepath.Base(startExe)); err != nil {
			log.Printf("mygo: registering the desktop entry of the update: %v", err)
		}
	case "windows":
		// The installer registered the version it installed in Settings > Apps.
		info, _ := packageInfo()
		if err := update.RefreshUninstallEntry(target, info.Identifier, up.Version); err != nil {
			log.Printf("mygo: registering the version of the update in Settings > Apps: %v", err)
		}
	}
	return nil
}

// installTarget returns what an update replaces: the app bundle on macOS,
// the directory of the executable elsewhere.
func installTarget() (string, error) {
	exe := startExe
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if runtime.GOOS == "darwin" {
		bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
		if !strings.HasSuffix(bundle, ".app") {
			return "", errors.New("mygo: only app bundles can update themselves")
		}
		return bundle, nil
	}
	if p := appImage(); p != "" {
		// The directory of the executable is the image the runtime
		// mounted, which cannot be written: the update replaces the
		// AppImage, of releases that have one.
		if packageAppImage == "" {
			return "", errors.New("mygo: this app is not published as an AppImage, which could update itself")
		}
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		return p, nil
	}
	return filepath.Dir(exe), nil
}

// elfMachine is the ELF machine of the architectures AppImages are made
// for, by GOARCH, or 0 for others.
func elfMachine(goarch string) uint16 {
	switch goarch {
	case "amd64":
		return 62
	case "arm64":
		return 183
	}
	return 0
}

// checkAppImage checks that the file at path is an executable of this
// machine's architecture: the manifest that names the AppImage is not
// signed, and a file signed with the app's key that is not one, as the
// archive, would leave nothing that runs in its place.
func checkAppImage(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var h [20]byte
	if _, err := io.ReadFull(f, h[:]); err != nil || string(h[:4]) != "\x7fELF" {
		return errors.New("the AppImage is not an executable")
	}
	machine := uint16(h[18]) | uint16(h[19])<<8 // little-endian, as both are
	if want := elfMachine(runtime.GOARCH); want == 0 || machine != want {
		return fmt.Errorf("the AppImage is not for %s", runtime.GOARCH)
	}
	return nil
}

// installAppImage downloads the AppImage of m next to target, the
// AppImage the app runs from, checks its size and signatures, keeps the
// previous AppImage for rollback and renames the new one onto target,
// which keeps its path for the shortcuts and menus that name it. The
// running app goes on reading the file it started from, which the runtime
// mounted, until it exits.
func installAppImage(ctx context.Context, get update.Getter, m update.Manifest, key, current, target string, progress func(downloaded, total int64)) error {
	img := m.AppImage
	if img == nil {
		return errors.New("the update has no AppImage")
	}
	if img.Size <= 0 || img.Size > update.MaxArchiveSize {
		return fmt.Errorf("invalid size %d", img.Size)
	}
	pub, err := update.ParsePublicKey(key)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(filepath.Dir(target), workPattern(target))
	if err != nil {
		return fmt.Errorf("cannot write next to the app: %w", err)
	}
	defer os.RemoveAll(work)
	path := filepath.Join(work, filepath.Base(target))
	file := update.File{App: packageIdentifier, Kind: "appimage", Target: updateTarget(), Version: m.Version}
	if err := download(ctx, get, img.URL, img.Size, file, img.Signature2, img.Signatures, pub, path, progress); err != nil {
		return err
	}
	if err := checkAppImage(path); err != nil {
		return err
	}
	mode := fs.FileMode(0o755)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm() | 0o111
	}
	if err := os.Chmod(path, mode); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	prev := previousDir(target)
	running := keepsVersion(prev, current)
	kept := running
	if !running {
		if err := os.RemoveAll(prev); err != nil {
			return err
		}
		kept = keepPreviousAppImage(prev, target)
	}
	if err := os.Rename(path, target); err != nil {
		if kept && !running {
			_ = os.RemoveAll(prev)
		}
		return err
	}
	if kept {
		markPrevious(prev, m.Version, current)
	}
	return nil
}

// installUpdate installs the version of m in place of target, the app of
// version current: from its delta for current when there is one, else, or
// when the delta fails, from its archive, both downloaded with get.
func installUpdate(ctx context.Context, get update.Getter, m update.Manifest, key, current, target string, progress func(downloaded, total int64)) error {
	pub, err := update.ParsePublicKey(key)
	if err != nil {
		return err
	}
	// Next to the app, so that it can be renamed into place.
	work, err := os.MkdirTemp(filepath.Dir(target), workPattern(target))
	if err != nil {
		return fmt.Errorf("cannot write next to the app: %w", err)
	}
	staged := false
	defer func() {
		if !staged {
			os.RemoveAll(work)
		}
	}()
	unpacked := filepath.Join(work, "app")
	swap := func(dir, target string) error {
		prev := previousDir(target)
		keep := prev
		if keepsVersion(prev, current) {
			keep = "" // for the version installed since, which never started
		} else if err := os.RemoveAll(prev); err != nil {
			return err
		}
		if err := swapFiles(dir, target, keep); err != nil {
			return err
		}
		markPrevious(prev, m.Version, current)
		return nil
	}
	if runtime.GOOS == "darwin" {
		swap = func(dir, target string) error {
			err := stageBundle(work, dir, target, m.Version)
			staged = err == nil
			return err
		}
	}

	if d := m.Delta(current); d != nil {
		err := applyDelta(ctx, get, *d, pub, m.Version, target, work, unpacked, progress)
		if err == nil {
			if err := ctx.Err(); err != nil {
				return err
			}
			return swap(unpacked, target)
		}
		if ctx.Err() != nil {
			return err
		}
		log.Printf("mygo: downloading the whole update, as its delta update failed: %v", err)
		if err := os.RemoveAll(unpacked); err != nil {
			return err
		}
	}

	if m.Size <= 0 || m.Size > update.MaxArchiveSize {
		return fmt.Errorf("invalid size %d", m.Size)
	}
	archive := filepath.Join(work, "update.tar.gz")
	file := update.File{App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: m.Version}
	if err := download(ctx, get, m.URL, m.Size, file, m.Signature2, m.Signatures, pub, archive, progress); err != nil {
		return err
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	err = update.ExtractArchive(f, unpacked)
	f.Close()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return swap(unpacked, target)
}

// workPattern returns the pattern of the directory an update of the app
// at target is unpacked in, next to it: named after the app, or after no
// name where target is the root of a drive or share, as D:\ (#1529),
// whose base name is a separator, which os.MkdirTemp rejects.
func workPattern(target string) string {
	name := filepath.Base(target)
	if name == "." || strings.ContainsFunc(name, func(r rune) bool { return r < 0x80 && os.IsPathSeparator(uint8(r)) }) {
		name = "app"
	}
	return "." + name + ".update-"
}

// applyDelta downloads the delta d into work and makes the new version of
// the app at target from it, in dir: its bundle on macOS, in dir too, as
// the bundle of an archive is.
func applyDelta(ctx context.Context, get update.Getter, d update.Delta, pub ed25519.PublicKey, version, target, work, dir string, progress func(downloaded, total int64)) error {
	if d.Size <= 0 || d.Size > update.MaxArchiveSize {
		return fmt.Errorf("invalid size %d", d.Size)
	}
	path := filepath.Join(work, "update.delta")
	file := update.File{App: packageIdentifier, Kind: "delta", Target: updateTarget(), Version: version, From: d.From}
	if err := download(ctx, get, d.URL, d.Size, file, d.Signature2, d.Signatures, pub, path, progress); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if runtime.GOOS == "darwin" {
		if err := os.Mkdir(dir, 0o755); err != nil {
			return err
		}
		dir = filepath.Join(dir, filepath.Base(target))
	}
	return update.ApplyDelta(f, d.Size, d.From, version, target, dir)
}

// download fetches url, the update file file, with get into the file path
// and checks its size and the signatures of its statement: signature, with
// pub, and sigs, with the post-quantum keys the app was built with.
func download(ctx context.Context, get update.Getter, url string, size int64, file update.File, signature string, sigs []update.Signature, pub ed25519.PublicKey, path string, progress func(downloaded, total int64)) error {
	body, err := get(ctx, url)
	if err != nil {
		return err
	}
	defer body.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), &progressReader{r: io.LimitReader(body, size+1), total: size, fn: progress})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("downloading: %w", err)
	}
	if n != size {
		return fmt.Errorf("downloaded %d bytes, want %d", n, size)
	}
	digest := sum.Sum(nil)
	if err := update.VerifyFile(pub, file, digest, signature); err != nil {
		return err
	}
	if packageUpdateKeys == "" {
		return nil
	}
	if verifyPostQuantum == nil {
		// Built with the keys but without the tag mygo build gives them:
		// what would check them is missing, and nothing installs unchecked.
		return errors.New("this build cannot check the post-quantum signatures of its updates: build it with mygo build")
	}
	return verifyPostQuantum(packageUpdateKeys, file, digest, sigs)
}

// verifyPostQuantum checks that the post-quantum public keys keys
// (pq.FormatKeys) signed the statement of the file f of SHA-256 digest
// digest, with sigs. Set in the builds of apps with post-quantum keys alone
// (the build tag mygo_updates_pq of updater_pq.go), so that other apps link
// no post-quantum cryptography.
var verifyPostQuantum func(keys string, f update.File, digest []byte, sigs []update.Signature) error

// stagedUpdate is a new version of the app bundle target, at bundle in
// work, a directory next to target that the update was made in, and the
// helper process that installs it once the app has exited.
type stagedUpdate struct {
	work, bundle, target string
	helper               *exec.Cmd
}

// pendingUpdate is the update that Install staged on macOS. It replaces the
// app's bundle once the app has exited, however it exits: replacing it
// while the app runs moved the bundle of the running app away, the Dock's
// tile of the app followed it, and the new version, opened where the app
// was, got a second tile.
var pendingUpdate atomic.Pointer[stagedUpdate]

// appPid is the process whose exit a staged update waits for: the app's,
// which tests replace.
var appPid = os.Getpid()

// stageBundle leaves the bundle that dir holds, of version, to replace
// target once the app has exited, in place of an update staged before.
func stageBundle(work, dir, target, version string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".app") {
		return errors.New("the update holds no app bundle")
	}
	p := &stagedUpdate{work: work, bundle: filepath.Join(dir, entries[0].Name()), target: target}
	p.helper = exec.Command("/bin/sh", "-c", installAfterExit, "mygo-update", strconv.Itoa(appPid), p.target, p.bundle, p.work, previousDir(target), version)
	if err := p.helper.Start(); err != nil {
		return err
	}
	if old := pendingUpdate.Swap(p); old != nil {
		_ = old.helper.Process.Kill()
		_ = old.helper.Wait()
		_ = os.RemoveAll(old.work)
	}
	return nil
}

// installAfterExit is the script of /bin/sh that installs a staged update:
// with the pid of the app, the target, bundle and work of the update, the
// directory that keeps the previous version and the update's version, it
// waits for the app to exit, swaps the bundles, putting the old one back
// if the new one cannot be moved in, keeps the old one with the version
// (keepPrevious), and opens the app again when Relaunch
// asked for it (relaunchUpdated), with the arguments of open that
// work/relaunch sets: Relaunch's arguments are known only then. Through
// Launch Services, as openBundle, but without -n: the app has exited, and
// the Dock gives the new version the app's tile. For an app that has just
// exited, open sometimes reports success and starts nothing (#4637): when
// no process of the bundle shows within some 3 s, it opens the app once
// more, which only brings forward an app that started since. Without a
// locale, as in an app the Dock started, ps escapes what is not ASCII.
const installAfterExit = `pid=$1 target=$2 new=$3 work=$4 prev=$5 version=$6
trap '' HUP
while kill -0 "$pid" 2>/dev/null; do sleep 0.05; done
if mv "$target" "$work/old"; then
	if mv "$new" "$target"; then
		rm -rf "$prev"
		if mkdir "$prev" && mv "$work/old" "$prev/${target##*/}"; then
			printf '%s\n' "$version" >"$prev/update"
		fi
	else
		mv "$work/old" "$target"
	fi
fi
relaunch=
if [ -e "$work/relaunch" ]; then relaunch=1; . "$work/relaunch"; fi
rm -rf "$work"
if [ -z "$relaunch" ]; then exit; fi
/usr/bin/open "$@"
n=0
while [ $n -lt 20 ]; do
	if LC_ALL=en_US.UTF-8 /bin/ps -xww -o comm= | grep -Fq -- "$target/Contents/MacOS/"; then exit; fi
	sleep 0.1
	n=$((n+1))
done
exec /usr/bin/open "$@"
`

// relaunchUpdated asks the helper of a staged update to open the app once
// it has installed the update, with args, reporting whether there is one.
func relaunchUpdated(args []string) bool {
	p := pendingUpdate.Load()
	return p != nil && os.WriteFile(filepath.Join(p.work, "relaunch"), []byte(setArgs(openArgs(p.target, args))), 0o644) == nil
}

// openArgs returns the arguments of /usr/bin/open that open the app bundle
// with the arguments args.
func openArgs(bundle string, args []string) []string {
	if len(args) == 0 {
		return []string{bundle}
	}
	return append([]string{bundle, "--args"}, args...)
}

// setArgs returns the command of /bin/sh that makes args its positional
// parameters.
func setArgs(args []string) string {
	var b strings.Builder
	b.WriteString("set --")
	for _, a := range args {
		b.WriteString(" '")
		b.WriteString(strings.ReplaceAll(a, "'", `'\''`))
		b.WriteString("'")
	}
	b.WriteString("\n")
	return b.String()
}

// swapFiles replaces the entries of the app directory target with those in
// dir, and removes those that the version it replaces installed and dir
// lacks, which target's update.FileList names. Entries that no list names
// stay, as the data of a portable copy, and so do all the entries of an
// app installed before versions had a list: they cannot be told from the
// user's. Replaced and removed entries are renamed aside, and deleted once
// every entry of dir is in place; if one cannot be, dir's go back and the
// others are put back. The running executable is renamed away, which
// Windows allows, and removed at the next launch (cleanUpdateLeftovers).
// dir gets the list of its entries, which moves into target with them.
// With keep, the replaced and removed entries move there instead of being
// deleted, the list of the version they were among them (keepPrevious).
func swapFiles(dir, target, keep string) error {
	entries, err := readDirBounded(dir)
	if err != nil {
		return err
	}
	var names []string
	ours := map[string]bool{}
	for _, e := range entries {
		if e.Name() != update.FileList {
			names = append(names, e.Name())
			ours[e.Name()] = true
		}
	}
	if len(names) == 0 {
		return errors.New("the update is empty")
	}
	suffix := ".old-" + strconv.Itoa(os.Getpid())
	var moved, placed [][2]string // renamed: old name, new name
	undo := func(cause error) error {
		for i := len(placed) - 1; i >= 0; i-- {
			if err := rename(placed[i][1], placed[i][0]); err != nil {
				cause = errors.Join(cause, fmt.Errorf("returning installed update %q: %w", placed[i][1], err))
				if err := os.RemoveAll(placed[i][1]); err != nil {
					cause = errors.Join(cause, fmt.Errorf("removing installed update %q: %w", placed[i][1], err))
				}
			}
		}
		for i := len(moved) - 1; i >= 0; i-- {
			if err := rename(moved[i][1], moved[i][0]); err != nil {
				cause = errors.Join(cause, fmt.Errorf("restoring update backup %q: %w", moved[i][1], err))
			}
		}
		return cause
	}
	moveAside := func(dst string) error {
		aside := filepath.Join(target, "."+filepath.Base(dst)+suffix)
		if err := rename(dst, aside); err != nil {
			return err
		}
		moved = append(moved, [2]string{dst, aside})
		return nil
	}

	// The entries that the replaced version installed and dir lacks go
	// first, so that one that dir has under another case, which is the same
	// entry on Windows and macOS, is moved aside before dir's takes its
	// place. The executable the app runs from stays, whatever the new
	// version calls its own: shortcuts, the desktop entry and Relaunch start
	// it. One that cannot be moved stays listed, for the next update to
	// remove.
	running := runningEntry(target)
	var left []string
	for _, name := range installedEntries(target) {
		dst := filepath.Join(target, name)
		if ours[name] || name == running {
			continue
		}
		if _, err := os.Lstat(dst); err != nil {
			continue
		}
		if err := moveAside(dst); err != nil {
			log.Printf("mygo: leaving %s, which the update no longer has: %v", dst, err)
			left = append(left, name)
		}
	}
	if err := update.WriteFileList(dir, append(names, left...)); err != nil {
		return undo(err)
	}

	for _, name := range append(names, update.FileList) {
		src, dst := filepath.Join(dir, name), filepath.Join(target, name)
		if _, err := os.Lstat(dst); err == nil {
			if err := moveAside(dst); err != nil {
				return undo(err)
			}
		}
		if err := rename(src, dst); err != nil {
			return undo(err)
		}
		placed = append(placed, [2]string{src, dst})
	}
	if keep != "" {
		if err := os.Mkdir(keep, 0o755); err != nil {
			log.Printf("mygo: not keeping the previous version: %v", err)
			keep = ""
		}
	}
	for _, m := range moved {
		if keep != "" && rename(m[1], filepath.Join(keep, filepath.Base(m[0]))) == nil {
			continue
		}
		_ = os.RemoveAll(m[1])
	}
	return nil
}

// installedEntries returns the entries of the app directory target that
// its version installed, which its update.FileList names: none without
// one.
func installedEntries(target string) []string {
	b, err := readAppFile(filepath.Join(target, update.FileList))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("mygo: removing none of the files that the update no longer has: %v", err)
		}
		return nil
	}
	return update.ParseFileList(b)
}

// runningEntry returns the entry of the app directory target that the app
// runs from, or "" when it runs from elsewhere.
func runningEntry(target string) string {
	if startExe == "" {
		return ""
	}
	exe, dir := startExe, target
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if filepath.Dir(exe) != filepath.Clean(dir) {
		return ""
	}
	return filepath.Base(exe)
}

// relaunchNow starts the app again; it runs after the quit sequence.
func relaunchNow() {
	args := relaunchArguments()
	if launchedByDev() {
		devRelaunch(App.relaunchArgs)
	}
	if runtime.GOOS == "darwin" && (relaunchUpdated(args) || openBundle(args)) {
		return
	}
	// The executable the app started from, which an update may have
	// replaced; of an AppImage, the AppImage, as the image it was mounted
	// from goes once the app exits, and an update replaced the file.
	exe := startExe
	if p := appImage(); p != "" {
		exe = p
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = startDir
	if runtime.GOOS != "windows" {
		// GUI executables on Windows have no standard streams to pass on.
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

// devRelaunch exits for `mygo dev` to start the build again, with args
// unless they are nil, which it reads from the file that
// MYGO_DEV_RELAUNCH names.
func devRelaunch(args []string) {
	if args != nil {
		if devRelaunchFile == "" {
			log.Print("mygo: this mygo dev cannot pass Relaunch's arguments to the build; update it")
		} else if err := os.WriteFile(devRelaunchFile, devRelaunchData(args), 0o600); err != nil {
			log.Printf("mygo: cannot pass Relaunch's arguments to mygo dev: %v", err)
		}
	}
	os.Exit(devRelaunchCode)
}

// devRelaunchData is what devRelaunch writes: each argument, ended with
// a NUL byte, which no argument holds.
func devRelaunchData(args []string) []byte {
	var b []byte
	for _, a := range args {
		b = append(append(b, a...), 0)
	}
	return b
}

// openBundle starts the app bundle again through Launch Services, as the
// Dock does, with args, reporting whether it did. A child of this process would stay
// in this instance's coalition, which has no app once this instance exits:
// when an app that the new instance started quits, as one a terminal's
// shell ran, loginwindow takes the coalition's other processes for that
// app's and ends them with SIGTERM.
func openBundle(args []string) bool {
	bundle, err := installTarget()
	if err != nil {
		return false
	}
	// -n: this instance still runs, and would only be brought forward.
	return exec.Command("/usr/bin/open", append([]string{"-n"}, openArgs(bundle, args)...)...).Run() == nil
}

// cleanUpdateLeftovers removes what an update could not remove while the
// previous version ran (Windows keeps running executables). Only a build
// with updates can own such entries — they are made by swapFiles during an
// update — so a build without updates touches nothing: matching names
// beside its executable belong to whoever made them. Even then only the
// names swapFiles gives are removed, and not those of this process, which
// may be updating.
func cleanUpdateLeftovers() {
	if packageUpdateFeed == "" || packageUpdateKey == "" {
		return
	}
	if runtime.GOOS == "darwin" || startExe == "" {
		return
	}
	// What an update of the AppImage left next to it when the app was
	// stopped in the middle of it.
	if p := appImage(); p != "" {
		if packageAppImage == "" {
			return
		}
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		// By prefix, not a pattern: the user names the AppImage.
		dir, prefix := filepath.Dir(p), workPattern(p)
		entries, _ := readDirBounded(dir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), prefix) {
				_ = os.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
		return
	}
	// Not filepath.Glob, which reads the whole folder however long its
	// listing goes on (readDirBounded).
	dir := filepath.Dir(startExe)
	entries, _ := readDirBounded(dir)
	for _, e := range entries {
		if isUpdateLeftover(e.Name(), os.Getpid()) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// isUpdateLeftover reports whether name is one that swapFiles gives an
// entry it moves aside, .<name>.old-<pid>, of a process other than pid.
func isUpdateLeftover(name string, pid int) bool {
	i := strings.LastIndex(name, ".old-")
	if i < 2 || name[0] != '.' {
		return false
	}
	digits := name[i+len(".old-"):]
	if digits == "" || len(digits) > 10 {
		return false
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return false
		}
	}
	return digits != strconv.Itoa(pid)
}

// httpGet fetches the update feed and the files it names: package
// updatehttp's Get in builds with updates (updater_start.go), which link
// net/http for it, and nil in others, which have no update to fetch, so
// that they link no net/http.
var httpGet update.Getter

// progressReader reports how much of a download was read.
type progressReader struct {
	r     io.Reader
	n     int64
	total int64
	fn    func(downloaded, total int64)
	last  time.Time
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.n += int64(n)
	if p.fn != nil && (err != nil || p.n == p.total || time.Since(p.last) > 100*time.Millisecond) {
		p.last = time.Now()
		p.fn(p.n, p.total)
	}
	return n, err
}
