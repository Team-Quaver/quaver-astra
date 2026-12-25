package main

import (
	"bufio"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/internal/update"
	"github.com/egoist/mygo/internal/update/pq"
	kflate "github.com/klauspost/compress/flate"
	kgzip "github.com/klauspost/compress/gzip"
)

func init() {
	update.NewFlateWriter = func(w io.Writer) update.FlateWriter {
		z, _ := kflate.NewWriter(w, kflate.BestCompression)
		return z
	}
}

// Signed updates (mygo.Updater): `mygo keygen` creates the key pair,
// `mygo build` signs an archive of each platform's app with the private key
// and writes update-<target>.json, which apps built with the public key
// check.

// Updates configures signed updates.
type Updates struct {
	// PublicKey is the contents of mygo-update.pub (mygo keygen). Installed
	// apps only accept updates signed with its private key.
	PublicKey string `json:"publicKey"`
	// GitHub is the public repository ("owner/name") whose releases hold
	// the updates: tagged TagPrefix+version, the latest release serving
	// the manifests. With a TagPrefix other than "v", the repository may
	// hold other releases, such as a CLI's, and the newest release tagged
	// TagPrefix serves them, found through the GitHub API.
	GitHub    string `json:"github"`
	TagPrefix string `json:"tagPrefix"`
	// URL is where the update files are served from instead, e.g.
	// "https://downloads.example.com/my-app", without a query or fragment.
	URL string `json:"url"`
	// S3 is the bucket that serves URL, which `mygo build -upload` uploads
	// to.
	S3 *S3 `json:"s3"`
	// PrivateKey is the path of mygo-update.key. MYGO_UPDATER_PRIVATE_KEY,
	// holding the key itself, takes precedence.
	PrivateKey string `json:"privateKey"`
	// PublicKeys are post-quantum public keys by algorithm, such as
	// "ml-dsa-65" or "slh-dsa-sha2-128s" (mygo keygen -algorithm): updates
	// are signed with each of them too, and apps built with them install
	// only updates that each signed.
	PublicKeys map[string]string `json:"publicKeys"`
	// PrivateKeys are the paths of their private keys, by algorithm.
	// MYGO_UPDATER_PRIVATE_KEY_<ALGORITHM>, as
	// MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65, holding the key itself, takes
	// precedence.
	PrivateKeys map[string]string `json:"privateKeys"`
	// Changelog is a Markdown file whose "## <version>" sections become
	// release notes (default CHANGELOG.md when it exists).
	Changelog string `json:"changelog"`
	// Deltas is how many earlier versions get a delta update: a smaller
	// download holding only what changed (default 3, 0 for none).
	Deltas *int `json:"deltas"`
}

// deltas returns how many earlier versions get a delta update.
func (u *Updates) deltas() int {
	if u.Deltas == nil {
		return 3
	}
	return *u.Deltas
}

// tagged reports whether the manifests are those of the newest release
// tagged TagPrefix on GitHub rather than of the latest release.
func (u *Updates) tagged() bool {
	return u.GitHub != "" && u.TagPrefix != "v"
}

func (u *Updates) validate() error {
	if u.PublicKey == "" {
		return errors.New("updates needs the publicKey of mygo keygen")
	}
	if _, err := update.ParsePublicKey(u.PublicKey); err != nil {
		return fmt.Errorf("updates.publicKey: %w", err)
	}
	for _, name := range slices.Sorted(maps.Keys(u.PublicKeys)) {
		if _, err := pq.ParsePublicKey(name, u.PublicKeys[name]); err != nil {
			return fmt.Errorf("updates.publicKeys: %w", err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(u.PrivateKeys)) {
		if _, ok := u.PublicKeys[name]; !ok {
			return fmt.Errorf("updates.privateKeys has a key of %s, which updates.publicKeys does not name", name)
		}
	}
	switch {
	case (u.GitHub == "") == (u.URL == ""):
		return errors.New("updates needs either github (owner/name) or url")
	case u.GitHub != "" && strings.Count(u.GitHub, "/") != 1:
		return fmt.Errorf("updates.github %q is not owner/name", u.GitHub)
	case u.URL != "":
		p, err := url.Parse(u.URL)
		if err != nil || p.Scheme != "https" || p.Host == "" {
			return fmt.Errorf("updates.url %q is not an https URL", u.URL)
		}
		if strings.ContainsAny(u.URL, "?#") {
			return fmt.Errorf("updates.url %q has a query or fragment: it is the URL of a directory, to which the names of the update files are appended", u.URL)
		}
	}
	if u.S3 != nil {
		if u.URL == "" {
			return errors.New("updates.s3 needs url, the HTTPS URL that serves the files of the bucket, in place of github")
		}
		if err := u.S3.validate(); err != nil {
			return err
		}
	}
	if u.Deltas != nil && *u.Deltas < 0 {
		return fmt.Errorf("updates.deltas is %d, not a number of versions", *u.Deltas)
	}
	if u.TagPrefix == "" {
		u.TagPrefix = "v"
	}
	return nil
}

// updateFeed returns the URL of the manifest of target.
func (c *Config) updateFeed(target string) string {
	return c.updateFile(update.ManifestName(target), true)
}

// updateFile returns the URL of a published update file; manifests come
// from the latest release on GitHub, or with a tag prefix from the newest
// release tagged with it (a feed that update.ResolveFeed resolves),
// archives from the release of this version.
func (c *Config) updateFile(name string, latest bool) string {
	u := c.Updates
	if u.GitHub == "" {
		return strings.TrimSuffix(u.URL, "/") + "/" + url.PathEscape(name)
	}
	if latest && u.tagged() {
		return update.TaggedFeed(u.GitHub, u.TagPrefix, name)
	}
	if latest {
		return "https://github.com/" + u.GitHub + "/releases/latest/download/" + url.PathEscape(name)
	}
	return "https://github.com/" + u.GitHub + "/releases/download/" + url.PathEscape(u.TagPrefix+c.Version) + "/" + url.PathEscape(name)
}

// updateFlags are the -ldflags that point the build for target at its
// manifest, and tell a Linux build that its releases have an AppImage, which
// it updates itself from when it runs as one.
func updateFlags(c *Config, target string) string {
	if c.Updates == nil {
		return ""
	}
	flags := " -X " + ldflagsQuote("github.com/egoist/mygo.packageUpdateFeed="+c.updateFeed(target)) +
		" -X github.com/egoist/mygo.packageUpdateKey=" + c.Updates.PublicKey +
		" -X github.com/egoist/mygo.packageUpdateTarget=" + target
	if len(c.Updates.PublicKeys) > 0 {
		flags += " -X " + ldflagsQuote("github.com/egoist/mygo.packageUpdateKeys="+pq.FormatKeys(c.Updates.PublicKeys))
	}
	if goarch, ok := strings.CutPrefix(target, "linux-"); ok && appImageArch[goarch] != "" && c.Linux.builds("appimage") {
		flags += " -X github.com/egoist/mygo.packageAppImage=1"
	}
	return flags
}

// updatesTag is the build tag of an app with updates, which judges the
// first start of an update at the app's start (the package's
// updater_start.go): apps without updates leave it out. updatesPQTag is
// that of an app with post-quantum keys, which links what checks their
// signatures (updater_pq.go).
const (
	updatesTag   = "mygo_updates"
	updatesPQTag = "mygo_updates_pq"
)

// updateTags returns the build tags of updates: updatesTag for an app with
// them, and updatesPQTag with post-quantum keys.
func updateTags(c *Config) []string {
	switch {
	case c.Updates == nil:
		return nil
	case len(c.Updates.PublicKeys) > 0:
		return []string{updatesTag, updatesPQTag}
	}
	return []string{updatesTag}
}

// signingKeys are the private keys that sign updates: that of
// updates.publicKey, and those of updates.publicKeys.
type signingKeys struct {
	ed25519 ed25519.PrivateKey
	pq      []pq.PrivateKey
}

// signingKeys returns the private keys that sign updates, or nil when that
// of updates.publicKey is not available. With it, each key of
// updates.publicKeys must be: apps built with them would refuse an update
// that one did not sign.
func (c *Config) signingKeys() (*signingKeys, error) {
	text, err := c.privateKeyText("MYGO_UPDATER_PRIVATE_KEY", c.Updates.PrivateKey)
	if err != nil || text == "" {
		return nil, err
	}
	key, err := update.ParsePrivateKey(text)
	if err != nil {
		return nil, err
	}
	if base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) != strings.TrimSpace(c.Updates.PublicKey) {
		return nil, fmt.Errorf("the update signing key does not match updates.publicKey in %s", c.configName())
	}
	keys := &signingKeys{ed25519: key}
	for _, name := range slices.Sorted(maps.Keys(c.Updates.PublicKeys)) {
		env := privateKeyEnv(name)
		text, err := c.privateKeyText(env, c.Updates.PrivateKeys[name])
		if err != nil {
			return nil, err
		}
		if text == "" {
			return nil, fmt.Errorf("updates.publicKeys has a %s key, but not its private key: set %s or updates.privateKeys", name, env)
		}
		k, err := pq.ParsePrivateKey(name, text)
		if err != nil {
			return nil, err
		}
		if k.Public != strings.TrimSpace(c.Updates.PublicKeys[name]) {
			return nil, fmt.Errorf("the %s update signing key does not match updates.publicKeys in %s", name, c.configName())
		}
		keys.pq = append(keys.pq, k)
	}
	return keys, nil
}

// privateKeyEnv returns the environment variable that holds the private key
// of the post-quantum algorithm name, as MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65.
func privateKeyEnv(name string) string {
	return "MYGO_UPDATER_PRIVATE_KEY_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}

// privateKeyText returns a private key: the environment variable env, else
// the contents of the file path, "" when neither is set.
func (c *Config) privateKeyText(env, path string) (string, error) {
	if text := os.Getenv(env); text != "" || path == "" {
		return text, nil
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, rest)
	}
	b, err := os.ReadFile(c.path(path))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// releaseNotes reads the changelog for this version and earlier releases.
func (c *Config) releaseNotes() (string, []update.ReleaseNote, error) {
	name := c.Updates.Changelog
	if name == "" {
		name = "CHANGELOG.md"
		if !fileExists(c.path(name)) {
			return "", nil, nil
		}
	}
	data, err := os.ReadFile(c.path(name))
	if err != nil {
		return "", nil, err
	}
	notes, history := update.ReleaseNotes(string(data), c.Version)
	if notes == "" {
		return "", nil, fmt.Errorf("%s has no notes for %s: add a \"## %s\" section", name, c.Version, c.Version)
	}
	return notes, history, nil
}

// writeArchive archives the entries of stage, the app of target: updates
// install the archive, and Linux users extract it (install.sh). With
// updates and their signing key, it signs the archive, makes delta updates
// from earlier versions and writes the manifest, which names appImage too,
// the app as an AppImage, when it is not "". It returns the files written,
// none but on Linux without the key.
func writeArchive(c *Config, stage, target string, entries []string, appImage string) ([]string, error) {
	var key *signingKeys
	if c.Updates != nil {
		var err error
		if key, err = c.signingKeys(); err != nil {
			return nil, fmt.Errorf("updates: %w", err)
		}
		if key == nil {
			warnf("Not signing an update: set MYGO_UPDATER_PRIVATE_KEY or updates.privateKey")
		}
	}
	if key == nil && !strings.HasPrefix(target, "linux-") {
		return nil, nil
	}
	if key != nil && strings.HasPrefix(target, "darwin-") && c.leavesAppUnsigned() {
		warnUnsignedUpdate(c, target, entries)
	}
	var notes string
	var history []update.ReleaseNote
	if key != nil {
		var err error
		if notes, history, err = c.releaseNotes(); err != nil {
			return nil, err
		}
	}
	name := c.slug() + "-" + c.Version + "-" + target + ".tar.gz"
	archive := filepath.Join(stage, name)
	executables := archiveExecutables(c, target, entries)
	size, sig, sig2, sigs, err := writeSigned(archive, key, update.File{App: c.Identifier, Kind: "archive", Target: target, Version: c.Version}, func(w io.Writer) error {
		return update.WriteArchive(w, stage, entries, executables...)
	})
	if err != nil {
		return nil, err
	}
	if key == nil {
		return []string{archive}, nil
	}
	m := update.Manifest{
		Version:    c.Version,
		Notes:      notes,
		Changelog:  history,
		Date:       time.Now().UTC().Format(time.RFC3339),
		URL:        c.updateFile(name, false),
		Size:       size,
		Signature:  sig,
		Signature2: sig2,
		Signatures: sigs,
	}
	if appImage != "" {
		file := update.File{App: c.Identifier, Kind: "appimage", Target: target, Version: c.Version}
		size, sig, sig2, sigs, err := signFile(appImage, key, file)
		if err != nil {
			return nil, err
		}
		m.AppImage = &update.Image{
			URL:        c.updateFile(filepath.Base(appImage), false),
			Size:       size,
			Signature:  sig,
			Signature2: sig2,
			Signatures: sigs,
		}
	}
	files := []string{archive}
	if n := c.Updates.deltas(); n > 0 {
		deltas, err := writeDeltas(c, key, stage, target, entries, &m, n)
		if err != nil {
			return nil, err
		}
		files = append(files, deltas...)
	}
	data, err := marshalUpdateManifest(m)
	if err != nil {
		return nil, err
	}
	manifest := filepath.Join(stage, update.ManifestName(target))
	if err := os.WriteFile(manifest, append(data, '\n'), 0o644); err != nil {
		return nil, err
	}
	return append(files, manifest), nil
}

// archiveExecutables returns the slash-separated paths in stage of the
// executables for target's archive, which WriteArchive gives mode 0755 even
// when built on Windows.
func archiveExecutables(c *Config, target string, entries []string) []string {
	switch {
	case strings.HasPrefix(target, "linux-"):
		return []string{c.slug()}
	case strings.HasPrefix(target, "darwin-") && len(entries) > 0 && strings.HasSuffix(entries[0], ".app"):
		return []string{filepath.ToSlash(bundleExecutable(entries[0]))}
	default:
		return nil
	}
}

// Keep the extra bytes small on each check. Count the encoded history
// after JSON escaping and leave room for the rest of the manifest.
const maxChangelogBytes = 64 << 10

func marshalUpdateManifest(m update.Manifest) ([]byte, error) {
	history := m.Changelog
	m.Changelog = nil
	base, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	available := update.MaxManifestSize - len(base) - 1 // trailing newline
	if available < 0 {
		return nil, fmt.Errorf("update manifest exceeds %d bytes", update.MaxManifestSize)
	}
	budget := min(available, maxChangelogBytes)
	left := budget
	// The strings alone give a lower bound before allocating the JSON.
	for i, note := range history {
		left -= len(note.Version) + len(note.Notes)
		if left < 0 {
			history = history[:i]
			break
		}
	}
	limit := len(base) + budget
	for len(history) > 0 {
		m.Changelog = history
		data, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return nil, err
		}
		if len(data) <= limit {
			return data, nil
		}
		history = history[:len(history)-1]
	}
	return base, nil
}

// warnUnsignedUpdate says that the update of a macOS build holds a bundle
// that `mygo build` did not sign: the apps it updates would not open, so a
// bundle signed elsewhere afterwards must not ship as this update.
func warnUnsignedUpdate(c *Config, target string, entries []string) {
	app := c.executableName() + ".app"
	if len(entries) > 0 {
		app = entries[0]
	}
	warnf("%s", bold("The update for "+target+" holds "+app+" unsigned: installed copies that update to it will refuse to open")+"\n"+
		"Code signing needs macOS, and this build runs on "+buildHost+", so signing the app afterwards leaves the update unsigned.\n"+
		"Set macos.signCommand to a command that signs the app, e.g. with rcodesign, and mygo build signs it before writing the update:\n"+
		`  "macos": { "signCommand": "scripts/sign-macos.sh %1" }`)
}

// writeSigned writes the update file file with write and returns its size,
// the signature of its digest, that of its statement and those of its
// statement with the post-quantum keys, none without keys.
func writeSigned(path string, keys *signingKeys, file update.File, write func(io.Writer) error) (size int64, sig, sig2 string, sigs []update.Signature, err error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, "", "", nil, err
	}
	sum := sha256.New()
	err = write(io.MultiWriter(f, sum))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, "", "", nil, err
	}
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return 0, "", "", nil, err
	case keys == nil:
		return info.Size(), "", "", nil, nil
	}
	digest := sum.Sum(nil)
	if sigs, err = pq.SignFile(keys.pq, file, digest); err != nil {
		return 0, "", "", nil, err
	}
	return info.Size(), update.Sign(keys.ed25519, digest), update.SignFile(keys.ed25519, file, digest), sigs, nil
}

// signFile returns the size and signatures of the file at path: that of
// its digest, that of its statement and those of its statement with the
// post-quantum keys.
func signFile(path string, keys *signingKeys, file update.File) (size int64, sig, sig2 string, sigs []update.Signature, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", "", nil, err
	}
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, f)
	if err != nil {
		return 0, "", "", nil, err
	}
	digest := sum.Sum(nil)
	if sigs, err = pq.SignFile(keys.pq, file, digest); err != nil {
		return 0, "", "", nil, err
	}
	return n, update.Sign(keys.ed25519, digest), update.SignFile(keys.ed25519, file, digest), sigs, nil
}

// writeDeltas makes delta updates to the app of target in stage from the
// n versions before it, as Sparkle does: the version of the published
// manifest of target and those it lists as previous, whose archives it
// downloads. It adds them to m, with the archives the next version makes
// deltas from, and returns the files written. Deltas only save downloads,
// so a version without one is skipped with a message.
func writeDeltas(c *Config, key *signingKeys, stage, target string, entries []string, m *update.Manifest, n int) ([]string, error) {
	published, err := fetchDeltaManifest(c, target)
	if err != nil {
		if errors.Is(err, errNotPublished) {
			logf("No delta updates for %s: no version is published yet", target)
		} else {
			warnf("No delta updates for %s: %v", target, err)
		}
		return nil, nil
	}
	var bases []update.Archive
	for _, a := range append([]update.Archive{{Version: published.Version, URL: published.URL, Size: published.Size, Signature: published.Signature, Signature2: published.Signature2}}, published.Previous...) {
		if versionBad(a.Version) {
			// The manifest is not signed (only its archives are, and
			// a replayed archive verifies): a version that is not a
			// version never names a delta file.
			warnf("Skipping the delta base %q for %s: not a version", a.Version, target)
			continue
		}
		if update.Compare(a.Version, c.Version) < 0 && !slices.ContainsFunc(bases, func(b update.Archive) bool { return b.Version == a.Version }) {
			bases = append(bases, a)
		}
	}
	if len(bases) == 0 {
		logf("No delta updates for %s: the published version is %q", target, published.Version)
		return nil, nil
	}
	bases = bases[:min(len(bases), n)]
	m.Previous = bases[:min(len(bases), n-1)]

	// The app as the delta has it: inside the bundle on macOS.
	newDir, newEntries := stage, entries
	var executables []string
	switch {
	case strings.HasPrefix(target, "linux-"):
		executables = []string{c.slug()}
	case strings.HasPrefix(target, "darwin-"):
		newDir, newEntries = filepath.Join(stage, entries[0]), nil
		if strings.HasSuffix(entries[0], ".app") {
			name := strings.TrimSuffix(filepath.Base(entries[0]), ".app")
			executables = []string{"Contents/MacOS/" + name}
		}
	}

	app, err := update.LoadDeltaTarget(c.Version, newDir, newEntries, executables...)
	if err != nil {
		return nil, err
	}
	// Keep the downloads under the stage. The same path checks the size and
	// signature of every archive before the first byte is decompressed.
	work, err := os.MkdirTemp(stage, ".delta-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	// Build up to the usual three deltas at once, even when the manifest
	// lists many more. Collect files and diagnostics in manifest order.
	type result struct {
		name, path string
		delta      update.Delta
		err        error
	}
	results := make([]result, len(bases))
	get := c.archiveGetter()
	file := update.File{App: c.Identifier, Target: target, Version: c.Version}
	slots := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i, base := range bases {
		r := &results[i]
		r.name = c.slug() + "-" + base.Version + "-to-" + c.Version + "-" + target + ".delta"
		var inside bool
		r.path, inside = deltaPath(stage, r.name)
		if !inside {
			r.err = errors.New("its delta path escapes the staging directory")
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			archive := filepath.Join(work, strconv.Itoa(i))
			defer os.Remove(archive)
			r.delta, r.err = writeDelta(get, key, base, archive, r.path, file, app)
		})
	}
	wg.Wait()

	var files []string
	for i, r := range results {
		d := r.delta
		switch {
		case r.err != nil:
			warnf("No delta update from %s for %s: %v", bases[i].Version, target, r.err)
			continue
		case d.Size >= m.Size:
			os.Remove(r.path)
			logf("No delta update from %s for %s: it is not smaller than the archive", d.From, target)
			continue
		}
		d.URL = c.updateFile(r.name, false)
		m.Deltas = append(m.Deltas, d)
		files = append(files, r.path)
		logf("Made the delta update from %s for %s: %s, instead of %s", d.From, target, formatSize(d.Size), formatSize(m.Size))
	}
	return files, nil
}

// deltaPath joins name into stage, reporting false when the joined
// path escapes it: a version from an unauthenticated manifest (or a
// config) must never name a file outside the staging directory.
func deltaPath(stage, name string) (string, bool) {
	path := filepath.Join(stage, name)
	rel, err := filepath.Rel(stage, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return path, true
}

// writeDelta downloads and verifies base, then writes the signed delta
// from its archive to app. Only the compressed archive goes to disk.
func writeDelta(get archiveGetter, key *signingKeys, base update.Archive, archive, path string, file update.File, app *update.DeltaTarget) (update.Delta, error) {
	pub := key.ed25519.Public().(ed25519.PublicKey)
	if err := fetchSigned(get, base.URL, base.Size, base.Signature, pub, archive); err != nil {
		return update.Delta{}, err
	}
	f, err := os.Open(archive)
	if err != nil {
		return update.Delta{}, err
	}
	defer f.Close()
	gz, err := kgzip.NewReader(bufio.NewReaderSize(f, 256<<10))
	if err != nil {
		return update.Delta{}, err
	}
	defer gz.Close()

	file.Kind, file.From = "delta", base.Version
	size, sig, sig2, sigs, err := writeSigned(path, key, file, func(w io.Writer) error {
		return app.WriteDeltaFromTar(w, base.Version, gz, strings.HasPrefix(file.Target, "darwin-"))
	})
	if err != nil {
		os.Remove(path)
		return update.Delta{}, err
	}
	return update.Delta{From: base.Version, Size: size, Signature: sig, Signature2: sig2, Signatures: sigs}, nil
}

var errNotPublished = errors.New("not published")

// fetchManifest downloads a published manifest, from its feed.
func fetchManifest(feed string) (*update.Manifest, error) {
	u, err := update.ResolveFeed(context.Background(), feed, func(_ context.Context, u string) (io.ReadCloser, error) {
		resp, err := updateGet(u, 30*time.Second)
		if err != nil {
			return nil, err
		}
		return resp.Body, nil
	})
	if errors.Is(err, update.ErrNotPublished) {
		return nil, errNotPublished
	}
	if err != nil {
		return nil, err
	}
	resp, err := updateGet(u, 30*time.Second)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var m update.Manifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, update.MaxManifestSize)).Decode(&m); err != nil {
		return nil, fmt.Errorf("reading %s: %w", u, err)
	}
	return &m, nil
}

// fetchDeltaManifest reads the published manifest as usual. If a GitHub
// release has no manifest for target, an earlier release of that platform
// can still supply the delta bases, without changing what installed apps
// check for updates.
func fetchDeltaManifest(c *Config, target string) (*update.Manifest, error) {
	published, err := fetchManifest(c.updateFeed(target))
	if !errors.Is(err, errNotPublished) || c.Updates.GitHub == "" {
		return published, err
	}
	name := update.ManifestName(target)
	type asset struct {
		Name string `json:"name"`
	}
	// Match the bound used to resolve tagged feeds: at most 1,000 releases.
	const perPage, maxPages = 100, 10
	for page := 1; page <= maxPages; page++ {
		u := fmt.Sprintf("%s/repos/%s/releases?per_page=%d&page=%d", update.GitHubAPI, c.Updates.GitHub, perPage, page)
		resp, err := updateGet(u, 30*time.Second)
		if err != nil {
			return nil, err
		}
		var releases []struct {
			TagName    string  `json:"tag_name"`
			Draft      bool    `json:"draft"`
			Prerelease bool    `json:"prerelease"`
			Assets     []asset `json:"assets"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&releases)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", u, err)
		}
		for _, r := range releases {
			v, ok := strings.CutPrefix(r.TagName, c.Updates.TagPrefix)
			if r.Draft || r.Prerelease || !ok || v == "" || v[0] < '0' || v[0] > '9' || update.Compare(v, c.Version) >= 0 {
				continue
			}
			if !slices.ContainsFunc(r.Assets, func(a asset) bool { return a.Name == name }) {
				continue
			}
			feed := "https://github.com/" + c.Updates.GitHub + "/releases/download/" + url.PathEscape(r.TagName) + "/" + url.PathEscape(name)
			published, err := fetchManifest(feed)
			if errors.Is(err, errNotPublished) {
				continue // The asset may have been removed since the API listed it.
			}
			if err != nil {
				return nil, err
			}
			if published.Version != "" && update.Compare(published.Version, c.Version) < 0 {
				return published, nil
			}
		}
		if len(releases) < perPage {
			break
		}
	}
	return nil, errNotPublished
}

// archiveGetter requests a published file of an update by its URL, with
// ctx.
type archiveGetter func(ctx context.Context, u string) (*http.Response, error)

// archiveGetter returns how writeDeltas downloads the archives of earlier
// versions: from the bucket of updates.s3 when its credentials are set, as
// a CDN in front of it, serving updates.url, can stall on a file it has
// not cached, else from their URLs.
func (c *Config) archiveGetter() archiveGetter {
	get := func(ctx context.Context, u string) (*http.Response, error) {
		return updateGetContext(ctx, u, 0)
	}
	if c.Updates.S3 == nil {
		return get
	}
	bucket, err := newS3Client(c.Updates.S3)
	if err != nil {
		logf("Downloading the archives of earlier versions from updates.url, not updates.s3: %v", err)
		return get
	}
	prefix := strings.TrimSuffix(c.Updates.URL, "/") + "/"
	return func(ctx context.Context, u string) (*http.Response, error) {
		rest, ok := strings.CutPrefix(u, prefix)
		name, err := url.PathUnescape(rest)
		if !ok || err != nil || name == "" {
			return get(ctx, u) // served from elsewhere
		}
		return bucket.get(ctx, bucket.key(name))
	}
}

// Downloads of archives are retried when their body stalls: no byte for
// fetchStall, as when a CDN hangs on a file. Each attempt, its request
// included, takes at most fetchTimeout.
var (
	fetchAttempts = 3
	fetchStall    = 30 * time.Second
	fetchTimeout  = 10 * time.Minute
)

var errStalled = errors.New("no data")

// fetchSigned downloads a file of an update to path with get, and checks
// its size and signature. A download that stalls or loses its connection
// is tried again; get retries its request itself.
func fetchSigned(get archiveGetter, u string, size int64, signature string, pub ed25519.PublicKey, path string) error {
	for attempt := 1; ; attempt++ {
		sum, retry, err := fetchOnce(get, u, size, path)
		switch {
		case err == nil && update.Verify(pub, sum, signature) != nil:
			return fmt.Errorf("%s is not signed with the key of updates.publicKey", u)
		case err == nil || !retry || attempt == fetchAttempts:
			return err
		}
		delay := time.Duration(attempt) * time.Second
		warnf("Retrying %s in %s: %v", u, delay, err)
		updateRetryWait(delay)
	}
}

// fetchOnce downloads the size bytes of u to path, giving up when they
// stall once the response has come, and returns their SHA-256, or whether trying again may succeed.
func fetchOnce(get archiveGetter, u string, size int64, path string) ([]byte, bool, error) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	ctx, stop := context.WithTimeout(ctx, fetchTimeout)
	defer stop()
	resp, err := get(ctx, u)
	if err != nil {
		return nil, false, downloadError(u, false, err) // get retried it
	}
	defer resp.Body.Close()
	// Armed only now, so it does not run through the waits of get's retries.
	stall := time.AfterFunc(fetchStall, func() { cancel(errStalled) })
	defer stall.Stop()
	stalled := func() bool { return errors.Is(context.Cause(ctx), errStalled) }
	f, err := os.Create(path)
	if err != nil {
		return nil, false, err
	}
	sum := sha256.New()
	body := &progressReader{io.LimitReader(resp.Body, size+1), func() { stall.Reset(fetchStall) }}
	n, err := io.Copy(io.MultiWriter(f, sum), body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		return nil, stalled() || networkError(ctx, err), downloadError(u, stalled(), err)
	case n != size:
		return nil, false, fmt.Errorf("%s has %d bytes, not %d", u, n, size)
	}
	return sum.Sum(nil), false, nil
}

// downloadError describes err, of downloading u.
func downloadError(u string, stalled bool, err error) error {
	if stalled {
		return fmt.Errorf("downloading %s: %w for %v", u, errStalled, fetchStall)
	}
	return fmt.Errorf("downloading %s: %w", u, err)
}

// progressReader calls progress after each read of r that returns bytes.
type progressReader struct {
	r        io.Reader
	progress func()
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.progress()
	}
	return n, err
}

// updateRetryWait is replaced by tests so retries need not sleep.
var updateRetryWait = time.Sleep

// updateGet requests a published file of an update, trying at most three
// times for network errors, 429 and 5xx responses. Each attempt takes at
// most timeout.
func updateGet(u string, timeout time.Duration) (*http.Response, error) {
	return updateGetContext(context.Background(), u, timeout)
}

// updateGetContext is updateGet with ctx; a timeout of 0 sets none.
func updateGetContext(ctx context.Context, u string, timeout time.Duration) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mygo/"+version)
	// A token, as CI has one, lifts the GitHub API's limit on requests.
	if token := cmp.Or(os.Getenv("GH_TOKEN"), os.Getenv("GITHUB_TOKEN")); token != "" && req.URL.Host == "api.github.com" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := retryGet(&http.Client{Timeout: timeout}, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotPublished
	}
	return nil, fmt.Errorf("GET %s: %s", u, resp.Status)
}

// retryGet sends req, which has no body, with client, trying at most three
// times for network errors, 429 and 5xx responses. It returns the last
// response, whatever its status.
func retryGet(client *http.Client, req *http.Request) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		resp, err := client.Do(req)
		switch {
		case err != nil && !networkError(req.Context(), err):
			return nil, err
		case err == nil && resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode/100 != 5:
			return resp, nil
		case attempt == 2:
			return resp, err
		}
		delay := time.Duration(attempt+1) * time.Second
		if resp != nil {
			// Retry-After may be seconds or an HTTP date. Cap it before
			// converting seconds to a duration, which could overflow.
			after := resp.Header.Get("Retry-After")
			if seconds, err := strconv.ParseInt(after, 10, 64); err == nil && seconds > 0 {
				delay = max(delay, time.Duration(min(seconds, 30))*time.Second)
			} else if at, err := http.ParseTime(after); err == nil {
				delay = max(delay, min(time.Until(at), 30*time.Second))
			}
			resp.Body.Close()
			err = errors.New(resp.Status)
		}
		warnf("Retrying %s in %s: %v", req.URL, delay, err)
		updateRetryWait(delay)
	}
}

// networkError reports whether err, of a request with ctx, is a failure of
// the network, which may pass, rather than of the request or of ctx.
func networkError(ctx context.Context, err error) bool {
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return false
	}
	// url.Error wraps every client error, even one that is not a network
	// failure, and itself implements net.Error.
	cause := err
	if e, ok := errors.AsType[*url.Error](err); ok {
		cause = e.Err
	}
	_, ok := errors.AsType[net.Error](cause)
	return ok || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func runKeygen(args []string) error {
	config, _ := os.UserConfigDir()
	flags := newFlags("keygen", "[flags]", `Creates the Ed25519 key pair that signs updates: mygo-update.key, the secret,
and mygo-update.pub. Put the contents of mygo-update.pub in updates.publicKey
of mygo.json, and keep mygo-update.key out of the repository, e.g. in a
password manager or as the MYGO_UPDATER_PRIVATE_KEY secret of CI: installed
apps only accept updates signed with it, so losing it strands them.

With -algorithm, it creates the key pair of a post-quantum algorithm
instead, such as ml-dsa-65 or slh-dsa-sha2-128s: mygo-update-<algorithm>.key
and .pub, for updates.publicKeys, which sign updates besides Ed25519.`)
	out := flags.String("o", filepath.Join(config, "mygo", "update-keys"), "directory to write the keys to")
	force := flags.Bool("force", false, "overwrite existing keys")
	var algorithms []string
	flags.Func("algorithm", "the algorithm of the keys, ed25519 (default) or one of "+strings.Join(pq.Algorithms(), ", ")+"; repeat it for several", func(name string) error {
		if name != "ed25519" && !slices.Contains(pq.Algorithms(), name) {
			return fmt.Errorf("unknown algorithm %q", name)
		}
		algorithms = append(algorithms, name)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return err
	}
	if len(algorithms) == 0 {
		algorithms = []string{"ed25519"}
	}
	slices.Sort(algorithms)
	algorithms = slices.Compact(algorithms)
	type pair struct{ algorithm, secret, public, secretText, publicText string }
	var pairs []pair
	for _, name := range algorithms {
		base := "mygo-update"
		if name != "ed25519" {
			base += "-" + name
		}
		p := pair{algorithm: name, secret: filepath.Join(*out, base+".key"), public: filepath.Join(*out, base+".pub")}
		if !*force && (fileExists(p.secret) || fileExists(p.public)) {
			return fmt.Errorf("%s already holds %s keys; pass -force to replace them", *out, name)
		}
		if name == "ed25519" {
			pub, priv, err := ed25519.GenerateKey(nil)
			if err != nil {
				return err
			}
			p.secretText, p.publicText = base64.StdEncoding.EncodeToString(priv), base64.StdEncoding.EncodeToString(pub)
		} else {
			var err error
			if p.publicText, p.secretText, err = pq.GenerateKey(name); err != nil {
				return err
			}
		}
		pairs = append(pairs, p)
	}
	if err := os.MkdirAll(*out, 0o700); err != nil {
		return err
	}
	var pqKeys []string
	for _, p := range pairs {
		if err := os.WriteFile(p.secret, []byte(p.secretText+"\n"), 0o600); err != nil {
			return err
		}
		if err := os.WriteFile(p.public, []byte(p.publicText+"\n"), 0o644); err != nil {
			return err
		}
		logf("Wrote %s (secret) and %s", p.secret, p.public)
		if p.algorithm == "ed25519" {
			fmt.Printf("Add to mygo.json, or mygo.config.ts:\n\n  \"updates\": {\n    \"publicKey\": %q,\n    \"github\": \"owner/name\"\n  }\n", p.publicText)
		} else {
			pqKeys = append(pqKeys, fmt.Sprintf("      %q: %q", p.algorithm, p.publicText))
		}
	}
	if len(pqKeys) > 0 {
		fmt.Printf("Add to updates in mygo.json, or mygo.config.ts:\n\n    \"publicKeys\": {\n%s\n    }\n", strings.Join(pqKeys, ",\n"))
	}
	return nil
}
