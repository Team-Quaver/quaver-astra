//go:build !js

package mygo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

var singleInstance struct {
	sync.Mutex
	// lock is the open lock file, whose lock the system keeps until the
	// process exits, also when it crashes or is killed.
	lock *os.File
	// oldLock is that of an older MyGo (singleInstanceSocket), or nil,
	// kept open so that it lasts until the process exits too.
	oldLock *os.File
	// paths are the sockets of later instances: ours, and an older
	// MyGo's while oldLock is held.
	paths     []string
	listening []secondInstanceSocket
	handlers  listeners[func([]string, string)]
}

// secondInstanceSocket is a socket that takes the command lines of later
// instances.
type secondInstanceSocket struct {
	listener net.Listener
	path     string
	file     os.FileInfo // identifies our socket file at path
}

// singleInstanceBySystem is set where the system starts an app once and
// hands it later launches itself (Android's singleTask activity, iOS):
// there is no second instance to hand a command line over.
var singleInstanceBySystem = runtime.GOOS == "android" || runtime.GOOS == "ios"

// singleInstanceWait is how long a launch waits for an instance that holds
// the lock but does not answer (one that is starting and not listening
// yet, or one that has quit, as for Relaunch and updates, and is ending)
// before it logs that it waits. It waits on until the lock is free.
var singleInstanceWait = 10 * time.Second

// singleInstanceWaiting, when set, is called the first time a launch finds
// the lock held and nobody answering (tests).
var singleInstanceWaiting func()

type secondInstanceMessage struct {
	Args       []string `json:"args"`
	WorkingDir string   `json:"workingDir"`
	// ActivationToken lets the first instance focus a window for this
	// launch on Wayland, which only grants the focus with the launcher's
	// token.
	ActivationToken string `json:"activationToken,omitempty"`
}

// RequestSingleInstanceLock makes sure a single instance of the app runs.
// It returns true in the first instance. In any later instance it returns
// false after forwarding its command line arguments and working directory to
// the first one (see OnSecondInstance); that instance should then exit:
//
//	if !mygo.App.RequestSingleInstanceLock() {
//		return
//	}
//
// The lock is identified by the application name and, in a packaged app,
// its identifier. It is held until the process exits, so that the work an
// app does after Run returns never overlaps with a new instance: from quit
// on, the instance takes no more command lines, and a launch meanwhile
// (Relaunch's, an update's, or the user's) waits for it to exit and runs
// then. If no folder that only the user can reach is found for the lock
// and its socket (another user made it first, say), it logs why and
// returns true: the app runs without the lock. On Android and iOS, which
// run one instance of an app and pass it later launches' URLs (see
// OnOpenURL), it returns true and takes no lock.
func (a *Application) RequestSingleInstanceLock() bool {
	if singleInstanceBySystem {
		return true
	}
	if os.Getenv("MYGO_GENERATE") != "" {
		return true // Run will only write the TypeScript client.
	}
	singleInstance.Lock()
	defer singleInstance.Unlock()
	if singleInstance.lock != nil {
		if len(singleInstance.listening) == 0 {
			listenSecondInstances() // asked again after a quit
		}
		return true
	}
	path, old, err := singleInstanceSocket(singleInstanceKey(a.Name()))
	if err != nil {
		log.Printf("mygo: %s runs without the single instance lock: %v (RequestSingleInstanceLock)", a.Name(), err)
		return true
	}
	wd, _ := os.Getwd()
	// Read before GTK starts in this process: it takes the token from the
	// environment.
	token := os.Getenv("XDG_ACTIVATION_TOKEN")
	if token == "" {
		token = os.Getenv("DESKTOP_STARTUP_ID")
	}
	msg, _ := json.Marshal(secondInstanceMessage{
		Args: eachName(os.Args[1:], nameToJSON), WorkingDir: nameToJSON(wd), ActivationToken: token,
	})
	start, said := time.Now(), false
	for delay := 5 * time.Millisecond; ; delay = min(2*delay, 100*time.Millisecond) {
		// An instance that answers takes the command line: one holding
		// the lock, or one of an older MyGo, which may take none.
		if forwardToFirstInstance(path, msg) || old != "" && forwardToFirstInstance(old, msg) {
			if launchedByDev() {
				// mygo dev would only see the app exit.
				log.Printf("mygo: %s is already running: handed the command line over to it (RequestSingleInstanceLock)", a.Name())
			}
			return false
		}
		// The system decides who holds the lock, before anyone touches
		// the socket, which only carries command lines to the holder.
		lock, err := openSingleInstanceLock(singleInstanceLockPath(path))
		if err != nil {
			// Locking is not possible here (e.g. read-only temp dir):
			// behave as if this were the only instance.
			return true
		}
		if lock != nil && old != "" {
			// An older MyGo locked the file next to its socket: hold it
			// too, so that the new version an update's Relaunch starts
			// waits for the old one to exit.
			oldLock, err := openSingleInstanceLock(singleInstanceLockPath(old))
			switch {
			case err != nil:
				log.Printf("mygo: an older version of %s could run beside this one: %v (RequestSingleInstanceLock)", a.Name(), err)
			case oldLock == nil:
				lock.Close()
				lock = nil
			}
			singleInstance.oldLock = oldLock
		}
		if lock != nil {
			singleInstance.lock, singleInstance.paths = lock, []string{path}
			if singleInstance.oldLock != nil {
				// An older MyGo's launch, as after a downgrade, hands
				// its command line over there.
				singleInstance.paths = append(singleInstance.paths, old)
			}
			listenSecondInstances()
			a.OnQuit(stopSecondInstances)
			return true
		}
		if fn := singleInstanceWaiting; fn != nil {
			singleInstanceWaiting = nil
			fn()
		}
		// The holder does not answer: it is starting, or it quit and is
		// ending, as for Relaunch and updates. The wait has no end: only
		// the holder's exit frees the lock, a relaunch must land however
		// long the shutdown takes, and running beside it is what the lock
		// is there to prevent.
		if !said && time.Since(start) > singleInstanceWait {
			log.Printf("mygo: waiting for the other instance of %s to exit: it holds the single instance lock (RequestSingleInstanceLock)", a.Name())
			said = true
		}
		time.Sleep(delay)
	}
}

// openSingleInstanceLock opens the lock file at path and takes its lock,
// returning nil while another instance holds it. The file stays: removing
// it would let two instances lock two files. Its handle is not inherited
// (os.OpenFile opens with O_CLOEXEC, a handle Windows does not inherit),
// so a process the app started cannot keep the lock after the app exits.
func openSingleInstanceLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		if lockBusy(err) {
			return nil, nil
		}
		return nil, err
	}
	return f, nil
}

// forwardToFirstInstance hands msg to the instance listening at path,
// reporting whether one took it.
func forwardToFirstInstance(path string, msg []byte) bool {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return false
	}
	// On Windows the first instance, in the background, could not bring
	// its windows to the front from OnSecondInstance: this launch, which
	// the user just started, passes its right to the foreground on before
	// it exits.
	backend().App().AllowForeground()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	_, err = conn.Write(msg)
	// The end of the message, for an instance of an older MyGo, which
	// reads until it.
	if uc, ok := conn.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}
	// Wait until it was read: the first instance answers a byte once it
	// has the message, and an older one closes the connection. Windows
	// sometimes never tells a reader of a Unix socket that the other end
	// was shut down or closed, so the answer is what ends the wait.
	if err == nil {
		var ack [1]byte
		_, err = conn.Read(ack[:])
		if errors.Is(err, io.EOF) {
			err = nil
		}
	}
	conn.Close()
	return err == nil
}

// readSecondInstance reads the message of a later instance from conn and
// answers it (see forwardToFirstInstance). It reads the one JSON value
// the message is, not until the end of the connection, which Windows may
// never report.
func readSecondInstance(conn net.Conn) (secondInstanceMessage, error) {
	var msg secondInstanceMessage
	if err := json.UnmarshalDecode(jsontext.NewDecoder(io.LimitReader(conn, 1<<20)), &msg); err != nil {
		return msg, err
	}
	_, _ = conn.Write([]byte{1})
	msg.Args, msg.WorkingDir = eachName(msg.Args, nameFromJSON), nameFromJSON(msg.WorkingDir)
	return msg, nil
}

// listenSecondInstances takes the command lines of later instances on the
// sockets. The locks are held, so a socket file there is a stale one, left
// by an instance that crashed. singleInstance is locked.
func listenSecondInstances() {
	for _, path := range singleInstance.paths {
		_ = os.Remove(path)
		ln, err := net.Listen("unix", path)
		if err != nil {
			// Later instances wait for this one to exit.
			log.Printf("mygo: later instances cannot hand their command line over: %v (RequestSingleInstanceLock)", err)
			continue
		}
		// The socket file is removed on quit, and only if it is still
		// ours: an instance of an older MyGo, which takes no lock, may
		// have replaced it.
		ln.(*net.UnixListener).SetUnlinkOnClose(false)
		file, _ := os.Stat(path)
		singleInstance.listening = append(singleInstance.listening, secondInstanceSocket{ln, path, file})
		go acceptSecondInstances(ln)
	}
}

// OnSecondInstance is called in the first instance when another instance
// was started and called RequestSingleInstanceLock. Apps usually focus
// their main window here.
func (a *Application) OnSecondInstance(fn func(args []string, workingDir string)) (off func()) {
	return singleInstance.handlers.add(fn, false)
}

func acceptSecondInstances(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		if err := peerRefused(conn, os.Getuid()); err != nil {
			log.Printf("mygo: refused a command line: %v (RequestSingleInstanceLock)", err)
			conn.Close()
			continue
		}
		go func() {
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
			msg, err := readSecondInstance(conn)
			if err != nil {
				return
			}
			App.WhenReady(func() {
				backend().App().WithActivationToken(msg.ActivationToken, func() {
					for _, fn := range singleInstance.handlers.snapshot() {
						fn(msg.Args, msg.WorkingDir)
					}
					deliverArgs(msg.Args, msg.WorkingDir)
				})
			})
		}()
	}
}

// peerRefused returns why the process at the other end of conn may not
// hand its command line to an instance of the user uid, or nil. Where the
// system does not tell the user of that process, only the folder of the
// socket keeps other users out.
func peerRefused(conn net.Conn, uid int) error {
	peer, err := peerUser(conn)
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return nil
	case err != nil:
		return fmt.Errorf("the user of its process is unknown: %w", err)
	case peer != uid:
		return fmt.Errorf("its process runs as user %d", peer)
	}
	return nil
}

// stopSecondInstances stops taking the command lines of later instances,
// on quit, which would reach an instance that is ending. The lock stays
// until the process exits: later instances wait for it.
func stopSecondInstances() {
	singleInstance.Lock()
	defer singleInstance.Unlock()
	for _, s := range singleInstance.listening {
		s.listener.Close()
		if fi, err := os.Stat(s.path); err == nil && s.file != nil && os.SameFile(fi, s.file) {
			_ = os.Remove(s.path)
		}
	}
	singleInstance.listening = nil
}

// singleInstanceKey identifies the lock of the app named name. The
// identifier keeps the development app of mygo dev ("<identifier>.dev")
// apart from the installed app when both call SetName with the same name.
func singleInstanceKey(name string) string {
	if info, ok := packageInfo(); ok && info.Identifier != "" {
		return info.Identifier + "\n" + name
	}
	return name
}

// singleInstanceHash returns the short hash of name that socket file
// names carry.
func singleInstanceHash(name string) string {
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:6])
}

// singleInstanceLockPath returns the path of the lock file next to the
// socket at socket.
func singleInstanceLockPath(socket string) string {
	return strings.TrimSuffix(socket, ".sock") + ".lock"
}
