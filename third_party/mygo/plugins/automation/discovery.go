//go:build !mygo_noinspector

package automation

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/automationdiscovery"
)

// Take the time at startup, before main's preflight checks. Nothing
// touches the directory until WhenReady.
var started = time.Now().UTC()

// discover listens on a socket of this launch's own and publishes its
// record atomically, only once there is a listener to connect to.
func (a *app) discover() (net.Listener, error) {
	dir, err := automationdiscovery.Dir(true)
	if err != nil {
		return nil, err
	}
	a.identity = automationdiscovery.Identity{PID: os.Getpid(), Started: started}
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	data, err := json.Marshal(automationdiscovery.Instance{
		Identity: a.identity, Name: mygo.App.Name(), Executable: exe, CWD: cwd,
	})
	if err != nil {
		return nil, err
	}
	base := filepath.Join(dir, a.identity.Base())
	socket, err := automationdiscovery.Socket(base, true)
	if err != nil {
		return nil, err
	}
	l, err := listenPrivate(socket)
	if err != nil {
		return nil, err
	}
	record := base + ".json"
	if err := publish(record, data); err != nil {
		l.Close()
		return nil, err
	}
	mygo.App.OnQuit(func() { os.Remove(record) })
	return l, nil
}

func publish(record string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(record), "*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), record)
}
