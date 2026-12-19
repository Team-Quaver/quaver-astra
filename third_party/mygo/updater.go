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
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/internal/update"
	"github.com/egoist/mygo/netproxy"
)

// Set by `mygo build` with -ldflags -X when mygo.config.ts configures updates:
// the manifest of this build's target, or with a tag prefix on GitHub its
// feed in the newest tagged release (update.TaggedFeed), the public key
// updates must be signed with, the post-quantum public keys of
// updates.publicKeys, which must have signed them too
// (pq.FormatKeys), and the target the build is of, as
// darwin-universal, which its updates are signed for.
var (
	packageUpdateFeed   string
	packageUpdateKey    string
	packageUpdateKeys   string
	packageUpdateTarget string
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

// customUpdateClient is the client of SetHTTPClient, copied with the
// updater's redirect policy installed; nil selects the default client.
var customUpdateClient atomic.Pointer[http.Client]

// SetHTTPClient makes the updater fetch the feed of mygo.config.ts and the
// files it names through client instead of its own, as for a corporate
// proxy, the app's own CA roots, or a RoundTripper of the app's policy;
// nil restores the default client. It may be called from any goroutine,
// and applies to the requests that start after it, including the download
// of an Update that Check already returned. It does not apply to an
// UpdateSource (SetSource), which makes its own requests.
//
// The updater keeps its rules over the client: it still requires HTTPS
// (but from the loopback interface) and refuses a redirect to anything
// else, before and after the client's own CheckRedirect, which it calls
// too. It keeps its own deadlines, for the headers of a response and for a
// body that stops arriving, and ignores Client.Timeout, which would end the
// download of a large archive. It takes a copy of client: changing client
// later changes nothing. The Transport and Jar must be safe for concurrent
// use.
//
// The default client goes through the system's proxy (package netproxy);
// a client of the app's replaces that, so a transport built from
// netproxy.Transport().Clone() keeps it. Requests carry the User-Agent
// mygo-updater: a transport that rewrites it with bytes outside ASCII gets
// 400 from GitHub's store of release assets.
//
// Builds for browsers have no updater, nor net/http, and no SetHTTPClient.
func (u *UpdaterModule) SetHTTPClient(client *http.Client) {
	if client == nil {
		customUpdateClient.Store(nil)
		return
	}
	c := *client
	c.Timeout = 0
	policy := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := checkRedirect(req, via); err != nil {
			return err
		}
		if policy != nil {
			if err := policy(req, via); err != nil {
				// Not tried again, as the updater's refusals are not.
				return fmt.Errorf("%w: %w", errRedirect, err)
			}
		}
		return checkRedirect(req, via)
	}
	customUpdateClient.Store(&c)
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
	if packageUpdateFeed == "" || packageUpdateKey == "" || IsDev() {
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
func (up *Update) Install(ctx context.Context, progress func(downloaded, total int64)) error {
	target, err := installTarget()
	if err != nil {
		return err
	}
	get := httpGet
	if up.source != nil {
		get = up.source.Open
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
	if os.Getenv("APPIMAGE") != "" {
		return "", errors.New("mygo: AppImages cannot update themselves")
	}
	return filepath.Dir(exe), nil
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
		if err := os.RemoveAll(prev); err != nil {
			return err
		}
		if err := swapFiles(dir, target, prev); err != nil {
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
// the Dock gives the new version the app's tile.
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
if [ -n "$relaunch" ]; then exec /usr/bin/open "$@"; fi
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
	entries, err := os.ReadDir(dir)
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
	// replaced.
	cmd := exec.Command(startExe, args...)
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
	olds, _ := filepath.Glob(filepath.Join(filepath.Dir(startExe), ".*.old-*"))
	for _, p := range olds {
		if isUpdateLeftover(filepath.Base(p), os.Getpid()) {
			_ = os.RemoveAll(p)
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

// httpGet fetches a URL over HTTPS (or plain HTTP from the loopback
// interface, for tests), through the system's proxy (package netproxy) or
// the app's client (SetHTTPClient).
// A failure that a moment may mend, as a gateway timing out in front of
// the store of a release's assets, is tried again (httpRetries).
//
// The deadlines of the request are these, whatever the client's transport:
// the headers must arrive within httpHeaderTimeout, and a body that sends
// nothing for httpStallTimeout is given up. Without them a connection that
// the network dropped without a reset holds the caller until the socket
// times out, which keepalive may never do, and a check in the background
// has no window to cancel it from and keeps the updater from scheduling
// the next one.
func httpGet(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, fmt.Errorf("refusing to download %s: updates need HTTPS", rawURL)
	}
	client := httpClient()
	for try := 0; ; try++ {
		// Canceled when the body closes, or when nothing arrives: the one
		// cancels the request of a body that stopped, the other ends a
		// request whose response was refused.
		reqCtx, cancel := context.WithCancel(ctx)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
		if err != nil {
			cancel()
			return nil, err
		}
		// Not the app's name: GitHub's release assets come from a store that
		// answers 400 to a User-Agent with bytes outside ASCII, as 云音乐, for
		// every file its CDN has not cached yet.
		req.Header.Set("User-Agent", "mygo-updater")
		// The deadline of the headers is here rather than in the transport,
		// so that it holds for the app's transport too. A response that
		// arrives as it fires had its request canceled: it is late too.
		headers := time.AfterFunc(httpHeaderTimeout, cancel)
		resp, err := client.Do(req)
		if !headers.Stop() && ctx.Err() == nil {
			if err == nil {
				resp.Body.Close()
			}
			err = fmt.Errorf("GET %s: no response within %v", rawURL, httpHeaderTimeout)
		}
		var wait time.Duration
		switch {
		case err != nil:
			cancel()
			if ctx.Err() != nil || try >= len(httpRetries) || errors.Is(err, errRedirect) {
				return nil, err
			}
		case resp.StatusCode == http.StatusOK:
			return newStalledBody(resp.Body, cancel), nil
		default:
			resp.Body.Close()
			cancel()
			if !transientStatus(resp.StatusCode) || try >= len(httpRetries) {
				return nil, fmt.Errorf("GET %s: %s", rawURL, resp.Status)
			}
			wait = retryAfter(resp.Header.Get("Retry-After"))
		}
		wait = max(wait, httpRetries[try])
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// httpHeaderTimeout is how long the headers of a response may take to
// arrive (httpGet): the client has no deadline above the socket. Five
// minutes of a check in the background would be five minutes without the
// next check.
var httpHeaderTimeout = 30 * time.Second

// httpStallTimeout is how long a body may send nothing before the download
// is given up. A slow download is fine, however long it takes; one that
// stopped is not, and its reads never return.
var httpStallTimeout = time.Minute

// httpClient is the client of the updater's requests: the app's
// (SetHTTPClient), or by default the transport of package netproxy, so
// that the system's proxy settings apply.
var updateHTTPClient struct {
	once   sync.Once
	client *http.Client
}

func httpClient() *http.Client {
	if client := customUpdateClient.Load(); client != nil {
		return client
	}
	updateHTTPClient.once.Do(func() { updateHTTPClient.client = newHTTPClient() })
	return updateHTTPClient.client
}

func newHTTPClient() *http.Client {
	return &http.Client{Transport: netproxy.Transport().Clone(), CheckRedirect: checkRedirect}
}

// checkRedirect follows a redirect of an update's request only to HTTPS,
// as httpGet asks of the address it starts from: a feed or an archive
// served over HTTPS that redirects to plain HTTP would otherwise be read
// from anyone on the way. A test's server on the loopback may redirect over
// HTTP, as it may serve over it.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("%w: stopped after 10", errRedirect)
	}
	if req.URL.Scheme != "https" && !(req.URL.Scheme == "http" && isLoopback(req.URL.Hostname())) {
		return fmt.Errorf("%w to %s: updates need HTTPS", errRedirect, req.URL.Redacted())
	}
	return nil
}

// errRedirect is the error of a redirect checkRedirect refuses, which
// httpGet does not try again: the server would only redirect again.
var errRedirect = errors.New("refusing the redirect")

// stalledBody cancels the request of a body that stops arriving, and says
// so instead of the canceled request it would otherwise be read as.
type stalledBody struct {
	body   io.ReadCloser
	cancel context.CancelFunc
	// d is the timeout it was made with, which the watch reads in its own
	// goroutine: reading the setting there would race with a test's change.
	d time.Duration
	// last is when the last byte arrived, in Unix nanoseconds; stalled is
	// set once cancel was called, so that the error can say why; done ends
	// the watch when the body closes.
	last    atomic.Int64
	stalled atomic.Bool
	done    atomic.Bool
	timer   *time.Timer
}

func newStalledBody(body io.ReadCloser, cancel context.CancelFunc) *stalledBody {
	b := &stalledBody{body: body, cancel: cancel, d: httpStallTimeout}
	b.last.Store(time.Now().UnixNano())
	// Publish the timer before its callback can read it to rearm it.
	b.timer = time.AfterFunc(1<<63-1, b.check)
	b.timer.Stop()
	b.timer.Reset(b.d / 4)
	return b
}

// check cancels the request when nothing arrived for its timeout, and looks
// again a quarter of that later otherwise: often enough to stop a download
// soon after it stops, rarely enough to cost nothing while it runs.
func (b *stalledBody) check() {
	if b.done.Load() {
		return
	}
	if time.Since(time.Unix(0, b.last.Load())) >= b.d {
		b.stalled.Store(true)
		b.cancel()
		return
	}
	b.timer.Reset(b.d / 4)
}

func (b *stalledBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if n > 0 {
		b.last.Store(time.Now().UnixNano())
	}
	if err != nil && b.stalled.Load() {
		return n, errors.New("the download stalled: the connection sent nothing")
	}
	return n, err
}

func (b *stalledBody) Close() error {
	b.done.Store(true)
	b.timer.Stop()
	b.cancel()
	return b.body.Close()
}

// httpRetries are how long httpGet waits before each try after the first
// of a request that failed for a while: three tries in all.
var httpRetries = []time.Duration{time.Second, 3 * time.Second}

// transientStatus reports whether a response of status code may succeed
// when asked again: too many requests, or a server or gateway failing for
// now.
func transientStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// retryAfter is the wait of a Retry-After header in seconds, up to 30
// seconds; 0 for none, or for a date.
func retryAfter(h string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || n <= 0 {
		return 0
	}
	return min(time.Duration(n)*time.Second, 30*time.Second)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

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
