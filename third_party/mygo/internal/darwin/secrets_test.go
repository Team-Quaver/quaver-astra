//go:build darwin && !ios

package darwin

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// keychainTest is held by a test using the login Keychain while it runs:
// whether the Keychain may ask the user is the process's.
var keychainTest sync.Mutex

// testSecretService returns a service of the login Keychain for t alone,
// and deletes the items of its accounts when t ends. The Keychain may not
// ask the user anything meanwhile: t is skipped where it would have to,
// with the keychain locked, or without one, as in some headless sessions.
func testSecretService(t *testing.T, accounts ...string) string {
	t.Helper()
	load()
	k := keychain()
	if k.err != nil {
		t.Fatal(k.err)
	}
	keychainTest.Lock()
	t.Cleanup(keychainTest.Unlock)
	lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	allow := mustDlsym(lib, "SecKeychainSetUserInteractionAllowed")
	var allowed uint8
	if r, _, _ := purego.SyscallN(mustDlsym(lib, "SecKeychainGetUserInteractionAllowed"), uintptr(unsafe.Pointer(&allowed))); osStatus(r) != 0 {
		t.Fatal(k.status("get user interaction allowed", osStatus(r)))
	}
	if r, _, _ := purego.SyscallN(allow, 0); osStatus(r) != 0 {
		t.Fatal(k.status("set user interaction allowed", osStatus(r)))
	}
	t.Cleanup(func() { purego.SyscallN(allow, uintptr(allowed)) })

	service := fmt.Sprintf("dev.mygo.test.%s.%d.%d", t.Name(), os.Getpid(), time.Now().UnixNano())
	var s int32
	withPool(func() { s = k.adder(service, "probe", nsData([]byte("x")))() })
	switch s {
	case 0:
	case -25308, -25307: // errSecInteractionNotAllowed, errSecNoDefaultKeychain
		t.Skipf("no login Keychain to use without asking: %v", k.status("add", s))
	default:
		t.Fatal(k.status("add", s))
	}
	accounts = append(accounts, "probe")
	t.Cleanup(func() {
		for _, a := range accounts {
			if err := (secrets{}).DeleteSecret(service, a); err != nil {
				t.Errorf("DeleteSecret(%q): %v", a, err)
			}
		}
	})
	return service
}

// TestSecretSetEmpty stores an empty secret over a stored one, and as a new
// one, in the login Keychain: Secret returns it empty, as on Linux and
// Windows, not the value it replaced.
func TestSecretSetEmpty(t *testing.T) {
	s := secrets{}
	service := testSecretService(t, "replaced", "new")

	for _, empty := range [][]byte{nil, {}} {
		if err := s.SetSecret(service, "replaced", []byte("old"), platform.SecretOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := s.SetSecret(service, "replaced", empty, platform.SecretOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Secret(service, "replaced", ""); err != nil || len(got) != 0 {
			t.Fatalf("Secret after storing %#v over \"old\" = %q, %v; want empty", empty, got, err)
		}
	}

	if err := s.SetSecret(service, "new", nil, platform.SecretOptions{}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Secret(service, "new", ""); err != nil || len(got) != 0 {
		t.Fatalf("Secret of a new empty secret = %q, %v; want empty", got, err)
	}
	if err := s.SetSecret(service, "new", []byte("again"), platform.SecretOptions{}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Secret(service, "new", ""); err != nil || string(got) != "again" {
		t.Fatalf("Secret after replacing an empty secret = %q, %v; want \"again\"", got, err)
	}

	if err := s.DeleteSecret(service, "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Secret(service, "new", ""); !errors.Is(err, platform.ErrSecretNotFound) {
		t.Fatalf("Secret after DeleteSecret: %v, want ErrSecretNotFound", err)
	}
}

// TestSecretSetEmptyDuplicate stores an empty secret while the item is
// added again between the delete and the add, as by another thread or
// process: the empty secret replaces it, as another value would, and an
// item the delete never finds is an error, not a success that leaves it.
func TestSecretSetEmptyDuplicate(t *testing.T) {
	s := secrets{}
	service := testSecretService(t, "raced")
	k := keychain()

	var err error
	withPool(func() {
		add, raced := k.adder(service, "raced", nsData(nil)), false
		err = k.setEmpty(service, "raced", func() int32 {
			if !raced {
				raced = true
				if err := s.SetSecret(service, "raced", []byte("other"), platform.SecretOptions{}); err != nil {
					t.Error(err)
				}
			}
			return add()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Secret(service, "raced", ""); err != nil || len(got) != 0 {
		t.Fatalf("Secret after a Set raced the empty one = %q, %v; want empty", got, err)
	}

	withPool(func() {
		err = k.setEmpty(service, "hidden", func() int32 { return errSecDuplicateItem })
	})
	if err == nil {
		t.Fatal("setEmpty of an item the delete never finds succeeded")
	}
}

// testSecrets returns the secrets of a service of this run alone, which it
// deletes after the test: the login keychain asks the user before a binary
// other than the one that stored an item reads it, and each test build is
// another. It skips the test where the login keychain can't be written, as
// in a session without one.
func testSecrets(t *testing.T, accounts ...string) (secrets, string) {
	t.Helper()
	load()
	service := "dev.mygo.test." + rand.Text()
	if err := (secrets{}).SetSecret(service, accounts[0], []byte("probe"), platform.SecretOptions{}); err != nil {
		// Nothing stored, nothing to delete: a cleanup's error would fail
		// the skipped test.
		t.Skipf("the login keychain can't be written: %v", err)
	}
	t.Cleanup(func() {
		for _, a := range accounts {
			if err := (secrets{}).DeleteSecret(service, a); err != nil {
				t.Errorf("DeleteSecret(%q) = %v", a, err)
			}
		}
	})
	return secrets{}, service
}

// TestSecretsPlain stores, replaces and deletes a plain secret of the
// login keychain, which an unsigned test binary reads after asking the
// data protection keychain, which it can't use.
func TestSecretsPlain(t *testing.T) {
	s, service := testSecrets(t, "plain")
	for _, v := range []string{"one", "two"} {
		if err := s.SetSecret(service, "plain", []byte(v), platform.SecretOptions{}); err != nil {
			t.Fatalf("SetSecret(%q) = %v", v, err)
		}
		got, err := s.Secret(service, "plain", "")
		if err != nil || string(got) != v {
			t.Fatalf("Secret = %q, %v; want %q", got, err, v)
		}
	}
	if err := s.DeleteSecret(service, "plain"); err != nil {
		t.Fatalf("DeleteSecret = %v", err)
	}
	if got, err := s.Secret(service, "plain", ""); !errors.Is(err, platform.ErrSecretNotFound) {
		t.Errorf("Secret after DeleteSecret = %q, %v; want ErrSecretNotFound", got, err)
	}
}

// TestLockSecret checks that the calls of a key take turns, those of
// other keys don't wait for them, and the locks go once no call uses them.
func TestLockSecret(t *testing.T) {
	unlock := lockSecret("service", "a")
	lockSecret("service", "b")() // another key: not held up
	var second atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer lockSecret("service", "a")()
		second.Store(true)
	}()
	wait.Until(t, "the second call waits for the key", func() bool {
		secretLocks.Lock()
		defer secretLocks.Unlock()
		return secretLocks.m[[2]string{"service", "a"}].users == 2
	})
	if second.Load() {
		t.Fatal("two calls hold the key")
	}
	unlock()
	wait.For(t, "the second call", done)
	secretLocks.Lock()
	defer secretLocks.Unlock()
	if len(secretLocks.m) != 0 {
		t.Errorf("%d locks left", len(secretLocks.m))
	}
}

// TestSecretsConcurrent sets and reads a key from many goroutines: each
// read finds one of the values set, and the last value stays.
func TestSecretsConcurrent(t *testing.T) {
	s, service := testSecrets(t, "shared")
	values := []string{"probe", "one", "two", "three", "four"}
	var wg sync.WaitGroup
	for _, v := range values {
		wg.Go(func() {
			for range 10 {
				if err := s.SetSecret(service, "shared", []byte(v), platform.SecretOptions{}); err != nil {
					t.Errorf("SetSecret(%q) = %v", v, err)
				}
			}
		})
		wg.Go(func() {
			for range 10 {
				got, err := s.Secret(service, "shared", "")
				if err != nil || !slices.Contains(values, string(got)) {
					t.Errorf("Secret = %q, %v; want one of %q", got, err, values)
				}
			}
		})
	}
	wg.Wait()
	if got, err := s.Secret(service, "shared", ""); err != nil || !slices.Contains(values, string(got)) {
		t.Errorf("Secret at the end = %q, %v", got, err)
	}
}

// TestSecretsOptionsUnsigned checks that the unsigned test binary, which
// the data protection keychain refuses, fails to store a secret with
// options with errors.ErrUnsupported, and that the plain secret stored
// before still reads.
func TestSecretsOptionsUnsigned(t *testing.T) {
	s, service := testSecrets(t, "kept")
	for _, o := range []platform.SecretOptions{
		{ThisDeviceOnly: true},
		{ThisDeviceOnly: true, Presence: platform.SecretPresenceUser},
		{ThisDeviceOnly: true, Presence: platform.SecretPresenceBiometry},
	} {
		if o.Presence == platform.SecretPresenceNone {
			// As the first call of the process: nothing asked yet.
			noDataProtection.Store(false)
		}
		if err := s.SetSecret(service, "kept", []byte("other"), o); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("SetSecret(%+v) = %v, want errors.ErrUnsupported", o, err)
		}
		if got, err := s.Secret(service, "kept", ""); err != nil || string(got) != "probe" {
			t.Errorf("after SetSecret(%+v): Secret = %q, %v; want the plain secret", o, got, err)
		}
	}
}

// TestSecretQueryKeychains checks that the login keychain's query says
// kSecUseDataProtectionKeychain false rather than leave it out: in a signed
// app with a keychain access group, a query without it finds, updates and
// deletes the data protection keychain's item as well, and a Set with
// options deleted the item it had just added.
func TestSecretQueryKeychains(t *testing.T) {
	load()
	k := keychain()
	if k.err != nil {
		t.Skip(k.err)
	}
	withPool(func() {
		for _, c := range []struct {
			name  string
			query id
			want  id
		}{
			{"query", k.query("service", "account"), k.cfFalse},
			{"protectedQuery", k.protectedQuery("service", "account"), k.cfTrue},
		} {
			if got := send(c.query, "objectForKey:", uintptr(k.dataProtection)); got == 0 || got != c.want {
				t.Errorf("%s: kSecUseDataProtectionKeychain = %#x, want %#x", c.name, got, c.want)
			}
		}
	})
}

// TestSecretsConcurrentEmpty sets a key empty and not, and reads it, from
// many goroutines. An empty Set deletes the login keychain's item before
// it adds the new one, under the key's lock: no read finds the key missing
// between them, each finds one of the values set, and none fails or
// hangs. Without the lock around them (macOS 27), reads find no secret,
// calls fail with errSecInvalidRecord (-67701), and calls of one item from
// several threads of a process at once hang in the Security framework,
// SecItemDelete, SecItemAdd and SecItemCopyMatching waiting on each
// other's mutexes, as sample(1) showed.
func TestSecretsConcurrentEmpty(t *testing.T) {
	s, service := testSecrets(t, "emptied")
	values := []string{"probe", "", "x"} // "probe", as testSecrets stored
	// The goroutines report here, not to t, which a hang ends before them.
	var mu sync.Mutex
	var errs []string
	report := func(format string, args ...any) {
		mu.Lock()
		errs = append(errs, fmt.Sprintf(format, args...))
		mu.Unlock()
	}
	var wg sync.WaitGroup
	for range 4 {
		for _, v := range values[1:] {
			wg.Go(func() {
				for range 10 {
					if err := s.SetSecret(service, "emptied", []byte(v), platform.SecretOptions{}); err != nil {
						report("SetSecret(%q) = %v", v, err)
					}
				}
			})
		}
		wg.Go(func() {
			for range 20 {
				got, err := s.Secret(service, "emptied", "")
				if err != nil || !slices.Contains(values, string(got)) {
					report("Secret = %q, %v; want one of %q", got, err, values)
				}
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(wait.Guard):
		// The hung calls would hang the cleanup's too, and a panic waits
		// for them: end the process, with every goroutine's stack.
		mu.Lock()
		stacks := make([]byte, 1<<20)
		stacks = stacks[:runtime.Stack(stacks, true)]
		fmt.Fprintf(os.Stderr, "--- FAIL: %s: the calls of the key hung (waited %v); errors before: %q\n\n%s", t.Name(), wait.Guard, errs, stacks)
		os.Exit(1)
	}
	for _, e := range errs {
		t.Error(e)
	}
}

// TestSecretsZeroed checks that the buffers of a secret's value this code
// frees, the NSData of a Set and the CFData of a read, are zeroed before:
// a scan of the process's memory finds none of them after, and finds them
// without the zeroing. It runs in a process of its own with
// MallocZeroOnFree=0: macOS 27 zeroes the small blocks it frees by
// default, which would hide a copy left there, and macOS before it don't.
// The test keeps the values masked.
func TestSecretsZeroed(t *testing.T) {
	if os.Getenv("MallocZeroOnFree") != "0" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSecretsZeroed$", "-test.v")
		cmd.Env = append(os.Environ(), "MallocZeroOnFree=0")
		out, err := cmd.CombinedOutput()
		switch {
		case err != nil:
			t.Fatalf("%v:\n%s", err, out)
		case strings.Contains(string(out), "--- SKIP"):
			t.Skipf("%s", out)
		case !strings.Contains(string(out), "--- PASS"):
			t.Fatalf("no test ran:\n%s", out)
		}
		return
	}
	load()
	k := keychain()
	if k.err != nil {
		t.Skip(k.err)
	}
	scan := newMemScan(t)
	var cfDataCreate func(alloc uintptr, p *byte, n int) uintptr
	purego.RegisterLibFunc(&cfDataCreate, libCF, "CFDataCreate")

	const mask = 0x5a
	masked := make([]byte, 96)
	// value returns a new value, masked in masked.
	value := func() []byte {
		if _, err := rand.Read(masked); err != nil {
			t.Fatal(err)
		}
		v := make([]byte, len(masked))
		for i := range v {
			v[i] = masked[i] ^ mask
		}
		return v
	}
	// cfData returns an immutable CFData of a new value, as
	// SecItemCopyMatching returns: its bytes inline, its retain count 1.
	cfData := func() uintptr {
		v := value()
		d := cfDataCreate(0, &v[0], len(v))
		clear(v)
		return d
	}
	check := func(what string, want bool) {
		t.Helper()
		if n := scan.count(masked, mask); (n > 0) != want {
			t.Errorf("%s: the scan found %d copies of the value", what, n)
		}
	}

	v := value()
	check("a slice", true)
	clear(v)
	check("a slice cleared", false)

	withPool(func() {
		v := value()
		d := secretData(v)
		clear(v)
		check("secretData", true)
		release(d)
	})
	check("secretData released", true)
	withPool(func() {
		v := value()
		d := secretData(v)
		clear(v)
		wipeData(d)
	})
	check("secretData released by wipeData", false)

	cfRelease(cfData())
	check("a CFData released", true)
	d := cfData()
	if !k.wipeRead(d) {
		t.Error("wipeRead of a CFData of retain count 1 didn't zero it")
	}
	cfRelease(d)
	check("a CFData released after wipeRead", false)

	// Another reference: nothing is written.
	d = cfData()
	cfRetain := mustDlsym(libCF, "CFRetain")
	purego.SyscallN(cfRetain, d)
	if k.wipeRead(d) {
		t.Error("wipeRead zeroed a CFData of retain count 2")
	}
	check("a CFData of retain count 2 after wipeRead", true)
	cfRelease(d)
	cfRelease(d)

	// Bytes the CFData doesn't own, as one made without copying holds:
	// nothing is written, though it is their malloc block's start.
	var malloc func(n uintptr) unsafe.Pointer
	var free func(p unsafe.Pointer)
	purego.RegisterLibFunc(&malloc, purego.RTLD_DEFAULT, "malloc")
	purego.RegisterLibFunc(&free, purego.RTLD_DEFAULT, "free")
	var noCopy func(alloc uintptr, p unsafe.Pointer, n int, dealloc uintptr) uintptr
	purego.RegisterLibFunc(&noCopy, libCF, "CFDataCreateWithBytesNoCopy")
	kCFAllocatorNull, err := purego.Dlsym(libCF, "kCFAllocatorNull")
	if err != nil {
		t.Fatal(err)
	}
	buf := malloc(64)
	b := unsafe.Slice((*byte)(buf), 64)
	for i := range b {
		b[i] = 'x'
	}
	d = noCopy(0, buf, len(b), **(**uintptr)(unsafe.Pointer(&kCFAllocatorNull)))
	if k.wipeRead(d) {
		t.Error("wipeRead zeroed the bytes of a CFData made without copying")
	}
	cfRelease(d)
	if !bytes.Equal(b, bytes.Repeat([]byte{'x'}, 64)) {
		t.Error("wipeRead wrote into bytes a CFData made without copying doesn't own")
	}
	free(buf)
}

// TestSecretsFreedZeroed checks that SetSecret and Secret zero each buffer
// of the value they release: plain, empty, and a Set that fails (with
// options, in the unsigned test binary).
func TestSecretsFreedZeroed(t *testing.T) {
	s, service := testSecrets(t, "freed")
	var freed, dirty int
	freeingSecret = func(b []byte) {
		freed++
		if !bytes.Equal(b, make([]byte, len(b))) {
			dirty++
		}
	}
	t.Cleanup(func() { freeingSecret = nil })
	for _, c := range []struct {
		name string
		do   func() error
		want int // buffers released
	}{
		{"Set", func() error { return s.SetSecret(service, "freed", []byte("value"), platform.SecretOptions{}) }, 1},
		{"Set again", func() error { return s.SetSecret(service, "freed", []byte("other"), platform.SecretOptions{}) }, 1},
		{"Secret", func() error { _, err := s.Secret(service, "freed", ""); return err }, 1},
		{"Set with options", func() error {
			noDataProtection.Store(false)
			s.SetSecret(service, "freed", []byte("device"), platform.SecretOptions{ThisDeviceOnly: true})
			return nil
		}, -1},
		{"Set empty", func() error { return s.SetSecret(service, "freed", nil, platform.SecretOptions{}) }, 0},
	} {
		freed, dirty = 0, 0
		if err := c.do(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if c.want >= 0 && freed != c.want {
			t.Errorf("%s released %d buffers of the value, want %d", c.name, freed, c.want)
		}
		if dirty != 0 {
			t.Errorf("%s released %d buffers of the value not zeroed", c.name, dirty)
		}
	}
}

// TestSecretReadWipeable checks that the CFData the keychain returns for a
// read is one wipeRead zeroes, as Secret's read does: the read holds it
// alone, with its bytes in a malloc block. If a macOS returned another,
// the read would leave its value in the memory it frees.
func TestSecretReadWipeable(t *testing.T) {
	s, service := testSecrets(t, "read")
	k := keychain()
	for _, n := range []int{1, 32, 2560} {
		if err := s.SetSecret(service, "read", bytes.Repeat([]byte{'x'}, n), platform.SecretOptions{}); err != nil {
			t.Fatal(err)
		}
		withPool(func() {
			q := k.query(service, "read")
			send(q, "setObject:forKey:", uintptr(k.cfTrue), uintptr(k.returnData))
			send(q, "setObject:forKey:", uintptr(k.matchLimitOne), uintptr(k.matchLimit))
			var data uintptr
			r, _, _ := purego.SyscallN(k.copy, uintptr(q), uintptr(unsafe.Pointer(&data)))
			if err := k.status("read", osStatus(r)); err != nil || data == 0 {
				t.Fatalf("read: %#x, %v", data, err)
			}
			defer cfRelease(data)
			if !k.wipeRead(data) {
				t.Fatalf("wipeRead didn't zero the keychain's CFData of %d bytes", n)
			}
			if b := goBytes(id(data)); len(b) != n || !bytes.Equal(b, make([]byte, n)) {
				t.Errorf("after wipeRead, the keychain's CFData of %d bytes has %d, not zeroed", n, len(b)-bytes.Count(b, []byte{0}))
			}
		})
	}
}

// memScan reads the process's own memory through the Mach VM calls, which
// fail rather than fault on a page that can't be read.
type memScan struct {
	task                 uint32
	region, readOverwite uintptr
	buf                  []byte
}

func newMemScan(t *testing.T) *memScan {
	t.Helper()
	m := &memScan{buf: make([]byte, 1<<20)}
	task, err := purego.Dlsym(purego.RTLD_DEFAULT, "mach_task_self_")
	if err != nil {
		t.Fatal(err)
	}
	m.task = **(**uint32)(unsafe.Pointer(&task))
	m.region = mustDlsym(purego.RTLD_DEFAULT, "mach_vm_region")
	m.readOverwite = mustDlsym(purego.RTLD_DEFAULT, "mach_vm_read_overwrite")
	return m
}

// count returns the number of copies of the value masked with mask (each
// byte XOR mask) in the readable and writable memory of the process: the
// heaps, the stacks and the data of the libraries, where a copy freed
// without being zeroed stays. A copy is its middle 32 bytes: malloc keeps
// its lists in the first and last bytes of a block it freed.
func (m *memScan) count(masked []byte, mask byte) int {
	masked = masked[len(masked)/2-16 : len(masked)/2+16]
	const (
		vmRegionBasicInfo64 = 9
		vmProtRead          = 1
		vmProtWrite         = 2
	)
	found := 0
	var addr, size uint64
	for {
		var info [9]int32 // vm_region_basic_info_data_64_t: protection first
		count := uint32(len(info))
		var object uint32
		r, _, _ := purego.SyscallN(m.region, uintptr(m.task), uintptr(unsafe.Pointer(&addr)), uintptr(unsafe.Pointer(&size)),
			vmRegionBasicInfo64, uintptr(unsafe.Pointer(&info[0])), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&object)))
		if r != 0 {
			break // KERN_INVALID_ADDRESS: past the last region
		}
		if info[0]&(vmProtRead|vmProtWrite) == vmProtRead|vmProtWrite {
			// Chunks overlapping by a value's length less one.
			step := uint64(len(m.buf) - len(masked) + 1)
			for off := uint64(0); off < size; off += step {
				n := min(uint64(len(m.buf)), size-off)
				var got uint64
				r, _, _ := purego.SyscallN(m.readOverwite, uintptr(m.task), uintptr(addr+off), uintptr(n),
					uintptr(unsafe.Pointer(&m.buf[0])), uintptr(unsafe.Pointer(&got)))
				if r != 0 {
					continue
				}
				found += countMasked(m.buf[:got], masked, mask)
				if n < uint64(len(m.buf)) {
					break
				}
			}
		}
		addr += size
	}
	clear(m.buf)
	return found
}

// countMasked returns the number of copies of the value masked with mask
// in b.
func countMasked(b, masked []byte, mask byte) int {
	found := 0
	first := masked[0] ^ mask
	for i := 0; i+len(masked) <= len(b); i++ {
		if b[i] != first {
			continue
		}
		j := 1
		for j < len(masked) && b[i+j]^mask == masked[j] {
			j++
		}
		if j == len(masked) {
			found++
		}
	}
	return found
}
