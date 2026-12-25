package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

func runDev(args []string) error {
	flags := newFlags("dev", "[flags] [dir]", `Develops the app with live reload. It writes the TypeScript client of a
frontend, runs devCommand from mygo.json (such as a Vite dev server),
waits for devUrl to answer, then builds a development app, which loads
devUrl in place of its built frontend, and launches it. Without devUrl,
the app serves frontendDist from disk. The development app is "<name> Dev" with the
identifier "<identifier>.dev", in .mygo/dev: a real bundle on macOS, and
on Windows an executable with the icon, manifest and version information
that mygo build embeds.

On macOS it signs the development app with an Apple Development identity
of the user's keychains, as Xcode signs Debug builds. Its signature stays
the same from build to build, so macOS keeps what the user allowed the app,
such as Accessibility, Screen Recording or reading its Keychain items; ad
hoc signatures, which it falls back to without one, change with every
build. -sign signs with another identity; -sign - signs ad hoc.

Changes to the Go code, mygo.json or mygo.config.ts, the icon, the
resources or the catalogs of messages rebuild the app, regenerate the
TypeScript client and the accessors of the catalogs, and relaunch it. A build that fails to compile keeps the previous one running; the next
change tries again. Frontend changes are left to the dev server. Quitting the app ends mygo dev.
Each build's windows come back where the previous build's were, unless
their code asks for another position or size.

The app also serves its frontend to web browsers, at the address mygo dev
prints, with the bridge its windows have: the pages call Go methods,
stream channels and hear events in any browser, with its developer tools
and extensions, and reload as the app is rebuilt. -browser=false turns it
off; -browser-port keeps its port.

On a terminal, type r and Enter to rebuild and restart the app, c to clear
the console, q to quit, h for help.

With -web, it develops an app of native UI in browsers instead: it builds
the app for them (GOOS=js GOARCH=wasm), serves it at http://localhost:<port>,
opens it, and rebuilds it as its code changes, which reloads the page; the
page shows why a build failed.

With -lang, the app runs in that language, a BCP 47 tag such as de or
zh-Hant, or a pseudo locale: en-XA (accented and longer text) or ar-XB
(right to left), which test layouts without translations. It does not
keep it: the app's own setting is left as it is.`)
	skipDevCommand := flags.Bool("skip-dev-command", false, "do not run devCommand")
	sign := flags.String("sign", "", `macOS signing identity for the development app (default: an Apple Development identity, which keeps permissions and Keychain access across builds, else "-", ad hoc)`)
	web := flags.Bool("web", false, "develop the app in browsers")
	port := flags.Int("port", 5174, "with -web, the port to serve the app at, or the next free one")
	openPage := flags.Bool("open", true, "with -web, open the app in the browser")
	lang := flags.String("lang", "", "run the app in this language (as de, or the pseudo locales en-XA and ar-XB), without keeping it")
	platform := flags.String("platform", "", "develop the app on a phone: ios (the simulator) or android (a device or an emulator)")
	device := flags.String("device", "", "with -platform, what to run on (mygo devices lists them): an iOS simulator or device (name or UDID), an Android device (adb serial) or emulator, which it starts")
	background := flags.Bool("background", false, "start the app, and again after each rebuild, without bringing it to the front")
	browser := flags.Bool("browser", true, "also serve the app's frontend to web browsers, with its Go methods")
	browserPort := flags.Int("browser-port", 0, "with -browser, the port browsers open (default: a free one, kept while mygo dev runs)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(dirArg(flags.Args()))
	if err != nil {
		return err
	}
	locale, err := devLocale(*lang)
	if err != nil {
		return err
	}
	if *web {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		con.startBanner("dev")
		return runWebDev(ctx, c, *port, *openPage, locale)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	con.startBanner("dev")
	s := &devSession{root: c.root, sign: *sign, name: devConfig(c).Name, env: []string{"MYGO_ENV=development"}}
	switch *platform {
	case "":
		s.sign = devSign(c, *sign)
		// Each build's windows come back where the last one's were
		// (mygo's window_state_dev.go), from the session's start.
		_ = os.Remove(s.windowsFile())
		s.env = append(s.env, "MYGO_DEV_WINDOWS="+s.windowsFile())
	case "ios":
		if s.device, err = iosRunTarget(*device); err != nil {
			return err
		}
	case "android":
		if s.device, err = androidDevice(ctx, *device); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	default:
		return fmt.Errorf("unknown platform %q: dev takes ios or android", *platform)
	}
	if *background {
		s.env = append(s.env, "MYGO_DEV_BACKGROUND=1")
	}
	if locale != "" {
		// The app reads it as it starts, over the language it keeps.
		s.env = append(s.env, "MYGO_LOCALE="+locale)
	}
	var server atomic.Pointer[exec.Cmd] // the dev command
	go func() {
		// Ctrl+C again does not wait for the app to quit.
		<-ctx.Done()
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		s.killLive()
		kill(server.Load())
		con.interrupted()
		os.Exit(130)
	}()

	// The accessors of the catalogs and the TypeScript client come first:
	// the app and the frontend import them.
	if err := generateI18n(c); err != nil {
		return err
	}
	if err := writeClient(ctx, c, false); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	var starting *task
	var exited chan error // the dev command's
	var quitting atomic.Bool
	if c.DevCommand != "" && !*skipDevCommand {
		starting = con.start("Starting the dev server")
		cmd := shellCommand(c.root, c.DevCommand)
		out, errOut := labeledOutput(cmd, "web")
		if err := cmd.Start(); err != nil {
			starting.fail()
			return err
		}
		server.Store(cmd)
		// Stopping the command makes script runners complain; that is
		// noise.
		context.AfterFunc(ctx, func() {
			quitting.Store(true)
			out.close()
			errOut.close()
		})
		defer func() {
			quitting.Store(true)
			out.close()
			errOut.close()
			terminate(cmd)
		}()
		exited = make(chan error, 1)
		go func() {
			err := waited(cmd.Wait())
			out.flush()
			errOut.flush()
			exited <- err
		}()
	}
	switch {
	case c.DevURL != "":
		if starting == nil {
			starting = con.start("Waiting for the dev server")
		}
		starting.set(c.DevURL)
		wait, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := waitForURL(wait, c.DevURL, exited)
		cancel()
		if errors.Is(err, context.Canceled) {
			starting.stop()
			return nil
		}
		if err := starting.end(err, "Dev server ready at "+cyan(c.DevURL)); err != nil {
			return err
		}
		devURL := c.DevURL
		if s.device != nil {
			if devURL, err = s.device.reachDevURL(devURL); err != nil {
				return err
			}
		}
		s.env = append(s.env, "MYGO_DEV_URL="+devURL)
	case starting != nil:
		starting.done("Started " + c.DevCommand)
	}
	if exited != nil {
		// From now on, the dev server exiting is news, unless Ctrl+C,
		// which it gets too, stopped it.
		go func() {
			err := <-exited
			select {
			case <-ctx.Done():
				return
			case <-time.After(250 * time.Millisecond):
			}
			if !quitting.Load() {
				msg := "The dev server exited"
				if err != nil {
					msg += " (" + err.Error() + ")"
				}
				warnf("%s", msg)
			}
		}()
	}
	if c.DevURL == "" && c.FrontendDist != "" && s.device == nil {
		s.env = append(s.env, "MYGO_FRONTEND_DIST="+c.path(c.FrontendDist))
	}
	if *browser && s.device == nil && (c.DevURL != "" || c.FrontendDist != "") {
		addr, err := browserAddr(*browserPort)
		if err != nil {
			return err
		}
		s.browser = true
		s.env = append(s.env, "MYGO_DEV_BROWSER="+addr)
		_, port, _ := net.SplitHostPort(addr)
		logf("In a browser: %s", cyan("http://localhost:"+port+"/"))
	}
	return s.run(ctx, c)
}

// devBrowserTag builds the server of browser tabs into the development
// app (package mygo's devbrowser.go), which other builds leave out.
const devBrowserTag = "mygo_devbrowser"

// browserAddr returns the loopback address the app serves browsers at:
// port, or a free one, which every build of the session keeps, so that
// tabs come back after a rebuild.
func browserAddr(port int) (string, error) {
	if port != 0 {
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("no free port for browsers: %w", err)
	}
	defer ln.Close()
	return ln.Addr().String(), nil
}

// devSign returns the identity that signs the development app: sign, when
// given, else on macOS a development identity of the user's keychains
// (developmentIdentity), as Xcode signs Debug builds, and ad hoc without
// one. A provisioning profile needs the identity it names, which -sign
// gives; without it, ad hoc signing leads to the error that says so.
func devSign(c *Config, sign string) string {
	if sign != "" {
		return sign
	}
	if runtime.GOOS != "darwin" || c.MacOS.ProvisioningProfile != "" {
		return "-"
	}
	t := con.start("Finding the signing identity")
	out, _ := exec.Command("security", "find-identity", "-v", "-p", "codesigning").Output()
	team := signingTeam(c.MacOS.SigningIdentity)
	var teams map[string]string
	if team != "" {
		certs, _ := exec.Command("security", "find-certificate", "-a", "-p").Output()
		teams = certificateTeams(certs)
	}
	hash, name := developmentIdentity(string(out), teams, team)
	if hash == "" {
		t.stop()
		warnf("Signing the development app ad hoc: macOS asks again for its permissions and Keychain items after each build. An Apple Development certificate keeps them; Xcode makes one for an Apple ID, free, in Settings > Accounts > Manage Certificates")
		return "-"
	}
	t.done("Signing the development app as " + identityKind(name))
	return hash
}

// devSession builds and runs development builds of an app.
type devSession struct {
	root   string
	device *mobileDevice // the phone it runs on, nil for this computer
	sign   string
	name   string   // of the development app, for messages
	env    []string // for the app
	// browser builds the app with the server of browser tabs
	// (devBrowserTag).
	browser bool

	// Used by one build at a time.
	i18nWarnings string // the warnings of the catalogs last shown
	iconKey      string
	icns         []byte
	car          *assetCatalog
	mainFor      string // the Main that mainDir is the package directory of
	mainDir      string
	// What the phone has installed, which a change of the Go code keeps: the
	// device, the iOS bundle but its executable, the Android host.
	installedOn     string
	installedBundle [32]byte
	androidHost     string
	desktopEntry    string

	// Used by the run loop only.
	app *devProcess // the running build
	sum [32]byte    // fingerprint of the running build

	// live is app, which a build stops before it starts.
	liveMu sync.Mutex
	live   *devProcess
}

// setApp makes p the running build.
func (s *devSession) setApp(p *devProcess) {
	s.app = p
	s.liveMu.Lock()
	s.live = p
	s.liveMu.Unlock()
}

// stopLive stops the running build for the one about to start: builds
// never overlap, so the single instance lock, the web view's profile and
// any other state of the app's are free.
func (s *devSession) stopLive() {
	s.liveMu.Lock()
	p := s.live
	s.liveMu.Unlock()
	if p != nil {
		p.replaced.Store(true)
		p.stop()
	}
}

var errUnchanged = errors.New("unchanged")

// devRelaunchCode is the exit code of a build that mygo.App.Relaunch asks
// to start again (see login.go in package mygo).
const devRelaunchCode = 75

// run launches the app and rebuilds it on changes until the app quits or
// ctx is done.
func (s *devSession) run(ctx context.Context, c *Config) error {
	w := &watcher{}
	if in, err := listBuildInputs(c); err == nil {
		w.set(in)
	} else {
		warnf("%v", err)
	}
	changes := w.watch(ctx, 250*time.Millisecond)
	keys := readKeys()

	type result struct {
		p      *devProcess
		sum    [32]byte
		err    error
		inputs *buildInputs
	}
	results := make(chan result, 1)
	builds, cancel := context.WithCancel(ctx)
	building, pending, restart := false, false, false
	launched := false // a build has started
	importChecked := false
	var changed []string // the inputs that changed since the last build started
	start := func() {
		running := s.sum
		title, verb := "Rebuilding ", "Rebuilt "
		switch {
		case !launched:
			title, verb = "Building ", "Built "
		case restart:
			running, title, verb = [32]byte{}, "Restarting ", "Restarted "
		}
		if !s.liveRunning() {
			// None runs, or a build stopped it and then failed, which
			// the loop may hear before the stopped one's exit: launch
			// even an unchanged build.
			running = [32]byte{}
		}
		// Why it builds: the step's title is plain, its line dims it.
		why := ""
		if len(changed) > 0 {
			why = "(" + changeSummary(s.root, changed) + ")"
		}
		building, pending, restart, changed = true, false, false, nil
		t := con.start(strings.TrimSpace(title + s.name + " " + why))
		began := time.Now()
		go func() {
			p, sum, err := s.buildAndLaunch(builds, t, running)
			s.report(t, verb, why, err)
			// What the build reads may have changed, e.g. a new import.
			var inputs *buildInputs
			if c, cerr := loadConfig(s.root); cerr == nil {
				if inputs, _ = listBuildInputs(c); inputs != nil {
					inputs.built = began
				}
			}
			results <- result{p, sum, err, inputs}
		}()
	}
	var stopping sync.WaitGroup
	defer func() {
		cancel()
		var t *task
		if building || s.app != nil {
			t = con.start("Stopping " + s.name)
			if ctx.Err() != nil {
				t.set("Ctrl+C again to force")
			}
		}
		if building {
			if r := <-results; r.p != nil {
				r.p.stop()
			}
		}
		if s.app != nil {
			s.app.stop()
		}
		stopping.Wait()
		s.removeDesktopEntry()
		t.stop()
	}()

	start()
	for {
		var exited <-chan struct{}
		if s.app != nil {
			exited = s.app.done
		}
		select {
		case <-ctx.Done():
			return nil
		case <-exited:
			if s.app.replaced.Load() {
				// Stopped for the next build, which sets the fingerprint
				// once it runs: none runs if it fails.
				s.setApp(nil)
				s.sum = [32]byte{}
				continue
			}
			err, exe := s.app.err, s.app.exe
			s.setApp(nil)
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == devRelaunchCode {
				// mygo.App.Relaunch: start the same build again, with
				// the arguments it passed.
				p, err := s.launch(exe, s.takeRelaunchArgs()...)
				if err != nil {
					con.println("  " + red(con.sym.fail) + " Relaunching " + s.name)
					con.details(err)
					s.hint("Save a change to start it again.")
					s.sum = [32]byte{}
					continue
				}
				logf("Relaunched %s", s.name)
				s.setApp(p)
				continue
			}
			s.sum = [32]byte{}
			if err == nil {
				logf("%s quit", s.name)
				return nil
			}
			con.println("  " + red(con.sym.fail) + " " + s.name + " exited (" + err.Error() + ")")
			s.hint("Save a change to start it again.")
		case paths := <-changes:
			for _, p := range paths {
				if !slices.Contains(changed, p) {
					changed = append(changed, p)
				}
			}
			if building {
				pending = true
			} else {
				start()
			}
		case key, ok := <-keys:
			switch {
			case !ok:
				keys = nil
			case key == "r":
				restart = true
				if building {
					pending = true
				} else {
					start()
				}
			case key == "c":
				con.clearScreen()
			case key == "q":
				return nil
			case key == "h":
				con.println(devHelp())
			}
		case r := <-results:
			building = false
			if r.inputs != nil {
				w.set(r.inputs)
				if !importChecked && r.err == nil {
					importChecked = true
					checkCatalogImported(c, r.inputs.sourceDirs)
				}
			}
			if r.err == nil {
				prev := s.app
				s.setApp(r.p)
				s.sum = r.sum
				if prev != nil {
					stopping.Go(func() {
						prev.stop()
					})
				}
				if !launched {
					launched = true
					msg := "\n  " + cyan(con.sym.arrow) + " Watching for changes\n"
					if keys != nil {
						// A plain space after the arrow: Windows Terminal
						// colors the part of a glyph wider than its cell
						// as the next cell.
						msg += "  " + cyan(con.sym.arrow) + " " + dim("press ") + bold("h + enter") + dim(" to show help") + "\n"
					}
					con.println(msg)
				}
			}
			if pending {
				start()
			}
		}
	}
}

// report ends the step t of a build with how it went, and why it ran.
func (s *devSession) report(t *task, verb, why string, err error) {
	if why != "" {
		why = " " + dim(why)
	}
	switch {
	case err == nil:
		t.done(verb + s.name + why)
	case errors.Is(err, errUnchanged):
		t.done(dim("No change to "+s.name) + why)
	case errors.Is(err, context.Canceled):
		t.stop()
	default:
		t.fail()
		con.details(err)
		if s.liveRunning() {
			s.hint("The previous build keeps running: save a fix to try again.")
		} else {
			s.hint("Save a fix to try again.")
		}
	}
}

// hint tells what to do after a build failed, or the app crashed.
func (s *devSession) hint(msg string) {
	con.println("  " + dim(msg))
}

// killLive kills the running build at once.
func (s *devSession) killLive() {
	s.liveMu.Lock()
	p := s.live
	s.liveMu.Unlock()
	if p != nil {
		kill(p.cmd)
	}
}

// liveRunning reports whether a build runs that no next build stopped.
func (s *devSession) liveRunning() bool {
	s.liveMu.Lock()
	p := s.live
	s.liveMu.Unlock()
	if p == nil || p.replaced.Load() {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

// readKeys returns the lines typed on the terminal, which are shortcuts,
// as Vite has: a key, then Enter. It returns nil when standard input is
// not a terminal.
func readKeys() <-chan string {
	if !con.live || !isTerminal(os.Stdin) {
		return nil
	}
	ignoreTTIN()
	keys := make(chan string)
	go func() {
		defer close(keys)
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			keys <- strings.ToLower(strings.TrimSpace(sc.Text()))
		}
	}()
	return keys
}

func devHelp() string {
	var b strings.Builder
	b.WriteString("\n  " + bold("Shortcuts") + "\n")
	for _, k := range [][2]string{
		{"r", "rebuild and restart the app"},
		{"c", "clear the console"},
		{"q", "quit"},
	} {
		b.WriteString("  " + dim("press ") + bold(k[0]+" + enter") + dim(" to "+k[1]) + "\n")
	}
	return b.String()
}

// devConfig configures the development app: "<Name> Dev" with the
// identifier "<identifier>.dev", so that its data, preferences and single
// instance lock stay apart from the production app's, and the icons' -dev
// siblings, when present, to tell it from the app's, including macos.icon.
// It carries no macOS app extensions, which the system would offer a second
// copy of.
func devConfig(c *Config) *Config {
	d := *c
	d.deps = nil // a build of its own, which lists its packages anew
	d.Name += " Dev"
	d.Identifier += ".dev"
	d.MacOS.Extensions = nil
	d.Android.dev = true
	if d.Slug != "" {
		d.Slug += "-dev"
	}
	if icon := c.devIcon(); icon != "" {
		d.Icon = icon
	}
	if c.Windows.Icon != "" {
		if icon := devIconPath(c.Windows.Icon); fileExists(c.path(icon)) {
			d.Windows.Icon = icon
		}
	}
	if c.MacOS.Icon != "" {
		if icon := devIconPath(c.MacOS.Icon); fileExists(c.path(icon)) {
			d.MacOS.Icon = icon
		}
	}
	return &d
}

// buildAndLaunch builds the app and launches it once it differs from the
// running build, whose fingerprint is running, showing its progress on t.
// It returns the new process.
func (s *devSession) buildAndLaunch(ctx context.Context, t *task, running [32]byte) (p *devProcess, sum [32]byte, err error) {
	if s.device != nil {
		return s.buildAndLaunchMobile(ctx, t, running)
	}
	c, err := loadConfig(s.root)
	if err != nil {
		return nil, sum, err
	}
	dir := filepath.Join(s.root, ".mygo", "dev", runtime.GOOS+"-"+runtime.GOARCH)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, sum, err
	}
	stage, err := os.MkdirTemp(dir, ".staging-")
	if err != nil {
		return nil, sum, err
	}
	defer os.RemoveAll(stage)

	dc := devConfig(c)
	name := dc.executableName()
	switch runtime.GOOS {
	case "darwin":
	case "windows":
		name += ".exe"
	default:
		name = dc.slug()
	}
	bin := filepath.Join(stage, name)
	cleanup := func() {}
	if runtime.GOOS == "windows" {
		if cleanup, err = s.windowsResources(c, dc); err != nil {
			return nil, sum, err
		}
	}
	if err := s.updateI18n(c); err != nil {
		cleanup()
		return nil, sum, err
	}
	if err := prepareNative(dc, runtime.GOOS, runtime.GOARCH, nativeDev); err != nil {
		cleanup()
		return nil, sum, err
	}
	flags := []string{"-ldflags", strings.TrimSpace(packageFlags(dc, runtime.GOOS))}
	if s.browser {
		flags = append(flags, productionTags(true, devBrowserTag)...)
	}
	err = goBuild(ctx, c, t, bin, nil, flags...)
	cleanup()
	if err != nil {
		return nil, sum, err
	}

	res, err := dc.appResources(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return nil, sum, err
	}

	// Fingerprint what the app is made of, to skip relaunching when a
	// change did not affect it.
	h := sha256.New()
	f, err := os.Open(bin)
	if err != nil {
		return nil, sum, err
	}
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return nil, sum, err
	}
	if err := hashResources(h, res); err != nil {
		return nil, sum, err
	}
	if err := hashNative(h, dc); err != nil {
		return nil, sum, err
	}
	var icns []byte
	var car *assetCatalog
	if runtime.GOOS == "darwin" {
		if icns, car, err = s.icon(dc); err != nil {
			return nil, sum, err
		}
		iconFile, iconName := "", ""
		if icns != nil {
			iconFile = bundleIcon
		}
		h.Write(icns)
		if car != nil {
			iconName = bundleIconName
			h.Write(car.data)
		}
		h.Write(infoPlist(dc, name, iconFile, iconName))
		if err := hashEntitlements(h, dc); err != nil {
			return nil, sum, err
		}
	}
	if runtime.GOOS == "linux" {
		if err := s.installDesktopEntry(dc, filepath.Join(dir, name)); err != nil {
			warnf("The desktop entry for the app's icon: %v", err)
		}
	}
	copy(sum[:], h.Sum(nil))
	if sum == running {
		return nil, sum, errUnchanged
	}

	if c.Bindings != "" {
		t.set("generating the TypeScript client")
		changed, err := generateBindings(c, bin)
		if err != nil {
			return nil, sum, err
		}
		if changed {
			logf("Wrote %s", cyan(relPathTo(c.root, c.path(c.Bindings))))
		}
	}
	exe := filepath.Join(dir, name)
	if runtime.GOOS == "darwin" {
		t.set("signing")
		app, err := writeBundle(dc, stage, bin, icns, car, res)
		if err != nil {
			return nil, sum, err
		}
		if err := codesign(dc, app, s.sign, false); err != nil {
			return nil, sum, err
		}
		final := filepath.Join(dir, filepath.Base(app))
		if err := replacePath(app, final); err != nil {
			return nil, sum, err
		}
		exe = bundleExecutable(final)
	} else if err := placeDevBuild(stage, dir, res, s.stopLive); err != nil {
		return nil, sum, err
	}
	s.stopLive()
	if p, err = s.launch(exe); err != nil {
		return nil, sum, err
	}
	return p, sum, nil
}

// updateI18n writes the accessors of the catalogs where they changed, and
// shows their warnings when they changed too.
func (s *devSession) updateI18n(c *Config) error {
	out, err := writeI18n(c)
	if err != nil {
		return err
	}
	for _, f := range out.written {
		logf("Wrote %s", cyan(f))
	}
	var b strings.Builder
	for _, d := range out.warnings {
		b.WriteString(d.String() + "\n")
	}
	if w := b.String(); w != s.i18nWarnings {
		s.i18nWarnings = w
		for _, d := range out.warnings {
			warnf("%s", d)
		}
	}
	return nil
}

// hashEntitlements fingerprints the app's profile and the entitlements
// that sign it and code among its resources.
func hashEntitlements(w io.Writer, c *Config) error {
	files := map[string]string{"app": c.MacOS.Entitlements, "profile": c.MacOS.ProvisioningProfile}
	for name, file := range c.MacOS.HelperEntitlements {
		files["helper:"+name] = file
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if files[name] == "" {
			continue
		}
		b, err := os.ReadFile(c.path(files[name]))
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%s\x00%d\x00%s", name, len(b), b)
	}
	return nil
}

// placeBuild moves the executable in stage into dir, syncs the resources
// res next to it, and removes what an earlier build left there and this
// one does not have. Resources that did not change stay as they are, so a
// program the running app started from them, which Windows keeps from
// being moved, does not stop the rebuild.
func placeBuild(stage, dir string, res []resource) error {
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	own := map[string]bool{}
	for _, e := range entries {
		own[e.Name()] = true
	}
	if err := syncResources(res, dir, stage, own); err != nil {
		return err
	}
	for _, e := range entries {
		if err := replacePath(filepath.Join(stage, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// placeDevBuild places a development build as placeBuild does while the
// previous one runs, and when a changed resource cannot be replaced, as
// Windows keeps a program the app started or a file it has open, stops it
// with stop, which returns once it and the processes it started exited,
// and places the build again. A resource still in use then fails the
// build, by name.
func placeDevBuild(stage, dir string, res []resource, stop func()) error {
	err := placeBuild(stage, dir, res)
	if _, ok := errors.AsType[*resourceInUseError](err); !ok {
		return err
	}
	stop()
	return placeBuild(stage, dir, res)
}

// windowsResources puts the resources of the development app (icon,
// manifest, version) in the main package for one build, as mygo build does:
// its windows take the executable's icon. It returns the function that
// removes them.
func (s *devSession) windowsResources(c, dc *Config) (cleanup func(), err error) {
	if c.Main != s.mainFor || s.mainDir == "" {
		dir, err := packageDir(c)
		if err != nil {
			return nil, err
		}
		s.mainFor, s.mainDir = c.Main, dir
	}
	return windowsResources(dc, s.mainDir, runtime.GOARCH)
}

// icon returns the app's icon as mygo build makes it: macos.icon's asset
// catalog, when it is an Assets.car or an Icon Composer .icon, and the
// .icns, macos.icon's own or the icon rendered. It makes them again only
// when one of their files changed: compiling a .icon takes actool seconds.
func (s *devSession) icon(c *Config) ([]byte, *assetCatalog, error) {
	if c.Icon == "" && c.MacOS.Icon == "" {
		return nil, nil, nil
	}
	var key strings.Builder
	for _, icon := range []string{c.Icon, c.MacOS.Icon} {
		if icon == "" {
			continue
		}
		err := filepath.WalkDir(c.path(icon), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			fmt.Fprintln(&key, path, info.Size(), info.ModTime().UnixNano())
			return nil
		})
		// A missing icon is an error only where it is used, as in mygo build.
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
	}
	if key.String() != s.iconKey {
		car, err := appCatalog(c)
		if err != nil {
			return nil, nil, err
		}
		icns, err := bundleICNS(c, car)
		if err != nil {
			return nil, nil, err
		}
		s.iconKey, s.icns, s.car = key.String(), icns, car
	}
	return s.icns, s.car, nil
}

// installDesktopEntry gives the dev build on Linux a desktop entry in the
// user's data directory, which desktops match its windows to by the
// executable's name, with its icon next to the executable: by path, as the
// installed app's, which shells find without an icon theme.
func (s *devSession) installDesktopEntry(dc *Config, exe string) error {
	if dc.Icon == "" {
		s.removeDesktopEntry()
		return nil
	}
	src, err := os.ReadFile(dc.path(dc.Icon))
	if err != nil {
		return err
	}
	name := filepath.Base(exe)
	icon := exe + ".png"
	if _, err := writeIfChanged(icon, src); err != nil {
		return err
	}
	entry := filepath.Join(xdgDataHome(), "applications", name+".desktop")
	// The dev build must not take the app's files and URLs.
	e := *dc
	e.FileAssociations, e.URLSchemes = nil, nil
	hidden := strings.Replace(linuxDesktopEntry(&e, exe, icon), "Type=Application\n", "Type=Application\nNoDisplay=true\n", 1)
	if _, err := writeIfChanged(entry, []byte(hidden)); err != nil {
		return err
	}
	if s.desktopEntry != "" && s.desktopEntry != entry {
		_ = os.Remove(s.desktopEntry)
	}
	s.desktopEntry = entry
	return nil
}

// removeDesktopEntry removes what installDesktopEntry wrote.
func (s *devSession) removeDesktopEntry() {
	if s.desktopEntry != "" {
		_ = os.Remove(s.desktopEntry)
		s.desktopEntry = ""
	}
}

// xdgDataHome mirrors xdgDir in internal/linux.
func xdgDataHome() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share")
}

// desktopExec quotes path for the Exec key as execArg in internal/linux
// does, only when it needs it.
func desktopExec(path string) string {
	if !strings.ContainsAny(path, " \t\"`$\\%") {
		return path
	}
	return `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(path) + `"`
}

// writeIfChanged writes data to path unless it holds it already, and
// reports whether it wrote.
func writeIfChanged(path string, data []byte) (bool, error) {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(path, data, 0o644)
}

// launch starts a build with args. MYGO_DEV=1 tells it that mygo dev runs
// it, which mygo.App.Relaunch asks to start it again, with the arguments
// it writes in the file MYGO_DEV_RELAUNCH names (takeRelaunchArgs).
func (s *devSession) launch(exe string, args ...string) (*devProcess, error) {
	relaunch := s.relaunchFile()
	if err := os.MkdirAll(filepath.Dir(relaunch), 0o755); err != nil {
		return nil, err
	}
	_ = os.Remove(relaunch) // left by a build that did not relaunch
	stdout, outDone, err := pipe(con.output("app", os.Stdout))
	if err != nil {
		return nil, err
	}
	stderr, errDone, err := pipe(con.output("app", os.Stderr))
	if err != nil {
		stdout.Close()
		return nil, err
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = s.root
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Env = append(append(os.Environ(), s.env...), "MYGO_DEV=1", "MYGO_DEV_RELAUNCH="+relaunch)
	setProcessGroup(cmd)
	err = cmd.Start()
	stdout.Close()
	stderr.Close()
	if err != nil {
		return nil, err
	}
	p := &devProcess{exe: exe, cmd: cmd, done: make(chan struct{})}
	go func() {
		p.err = cmd.Wait()
		// What the app printed last, as a panic, comes before what mygo
		// says of its exit, unless processes it started hold its output.
		timeout := time.After(250 * time.Millisecond)
	drain:
		for _, copied := range []<-chan struct{}{outDone, errDone} {
			select {
			case <-copied:
			case <-timeout:
				break drain
			}
		}
		close(p.done)
	}()
	return p, nil
}

// relaunchFile is where a build that mygo.App.Relaunch asks to start
// again writes the arguments it passes.
func (s *devSession) relaunchFile() string {
	return filepath.Join(s.root, ".mygo", "dev", "relaunch-args")
}

// windowsFile is where a build keeps the frames of its windows, for the
// next build to show its windows there.
func (s *devSession) windowsFile() string {
	return filepath.Join(s.root, ".mygo", "dev", "windows.json")
}

// takeRelaunchArgs returns the arguments that the build that exited with
// devRelaunchCode passed to mygo.App.Relaunch, each ended with a NUL
// byte, and removes their file: none when it passed none.
func (s *devSession) takeRelaunchArgs() []string {
	b, err := os.ReadFile(s.relaunchFile())
	if err != nil {
		return nil
	}
	_ = os.Remove(s.relaunchFile())
	args := strings.Split(string(b), "\x00")
	return args[:len(args)-1]
}

// devProcess is a running development build.
type devProcess struct {
	exe  string
	cmd  *exec.Cmd
	done chan struct{} // closed when the process exited
	err  error         // how it exited, set before done is closed
	// replaced is set when the build is stopped for the next one.
	replaced atomic.Bool
	// onStop ends the app where cmd only follows it (phones).
	onStop func()
}

// stopGrace is how long a stopped build may take to quit.
var stopGrace = 3 * time.Second

// stop asks the app to quit, like the Quit menu item, and kills it when it
// has not exited after stopGrace. Only the app is asked: it ends the
// processes it started, such as its web view's, which could lose what they
// had not written yet if asked along with it. Those it leaves are killed.
func (p *devProcess) stop() {
	select {
	case <-p.done:
		return
	default:
	}
	if p.onStop != nil {
		p.onStop()
	}
	interrupt(p.cmd)
	select {
	case <-p.done:
	case <-time.After(stopGrace):
	}
	kill(p.cmd)
	<-p.done
}
