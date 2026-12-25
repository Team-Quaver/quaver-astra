package automationcli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo/internal/automationdiscovery"
)

type record struct {
	automationdiscovery.Instance
	base   string
	socket string
}

// records finds the records of one PID, or all of them for list.
func records(pid int) ([]record, error) {
	dir, err := automationdiscovery.Dir(false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []record
	prefix := ""
	if pid != 0 {
		prefix = strconv.Itoa(pid) + "-"
	}
	for _, e := range entries {
		base, ok := strings.CutSuffix(e.Name(), ".json")
		if ok && strings.Contains(base, "-") && strings.HasPrefix(base, prefix) && e.Type().IsRegular() {
			out = append(out, record{base: filepath.Join(dir, base)})
		}
	}
	return out, nil
}

// probe reads the record and checks it on the connection open will use.
// It returns (nil, nil) for a vanished app and leaves busy sockets alone.
func (r *record) probe() (*client, error) {
	data, err := os.ReadFile(r.base + ".json")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &r.Instance) != nil || r.PID <= 0 || r.Started.IsZero() || filepath.Base(r.base) != r.Base() {
		return nil, fmt.Errorf("invalid automation record %s.json", r.base)
	}
	socket, err := automationdiscovery.Socket(r.base, false)
	var fi os.FileInfo
	if err == nil {
		fi, err = os.Lstat(socket)
	}
	if errors.Is(err, os.ErrNotExist) {
		os.Remove(r.base + ".json")
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if fi.Mode().Type() != os.ModeSocket {
		return nil, fmt.Errorf("%s is not a socket", socket)
	}
	cl, err := dial(socket, time.Now().Add(time.Second))
	if err != nil {
		const wsaeconnrefused = syscall.Errno(10061)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) ||
			runtime.GOOS == "windows" && errors.Is(err, wsaeconnrefused) {
			os.Remove(r.base + ".json")
			os.Remove(socket)
			return nil, nil
		}
		return nil, err
	}
	var id automationdiscovery.Identity
	if err := cl.call("instance", nil, &id); err != nil {
		cl.Close()
		return nil, err
	}
	if id.PID != r.PID || !id.Started.Equal(r.Started) {
		cl.Close()
		os.Remove(r.base + ".json")
		return nil, fmt.Errorf("listener PID or start time differs from the record")
	}
	r.socket = socket
	return cl, nil
}

func connectPID(pid int) (string, *client, error) {
	rr, err := records(pid)
	if err != nil {
		return "", nil, err
	}
	// An older record for the same PID may precede the live one.
	var failure error
	for _, r := range rr {
		cl, err := r.probe()
		if err != nil {
			failure = err
		} else if cl != nil {
			cl.conn.SetDeadline(time.Now().Add(time.Minute))
			return r.socket, cl, nil
		}
	}
	if failure != nil {
		return "", nil, fmt.Errorf("cannot attach to PID %d: %w", pid, failure)
	}
	return "", nil, fmt.Errorf("no running automation instance with PID %d: run mygo-automation list", pid)
}

func (c *cmd) list() error {
	if err := c.a.want(0, 0, "list [--json]"); err != nil {
		return err
	}
	rr, err := records(0)
	if err != nil {
		return err
	}
	apps := []automationdiscovery.Instance{}
	for _, r := range rr {
		if cl, _ := r.probe(); cl != nil {
			cl.Close()
			apps = append(apps, r.Instance)
		}
	}
	slices.SortFunc(apps, func(a, b automationdiscovery.Instance) int { return cmp.Compare(a.PID, b.PID) })
	if c.a.bools["json"] {
		return json.NewEncoder(c.stdout).Encode(apps)
	}
	if len(apps) == 0 {
		fmt.Fprintln(c.stdout, "(no running automation instances)")
	}
	for _, app := range apps {
		fmt.Fprintf(c.stdout, "%d %q cwd=%q executable=%q started=%s\n", app.PID, app.Name, app.CWD, app.Executable, app.Started.Format(time.RFC3339Nano))
	}
	return nil
}
