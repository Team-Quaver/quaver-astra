package spirv

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stubModule returns the stand-in of the renderer's module,
// testdata/stub.spv.
func stubModule(t testing.TB) []uint32 {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "stub.spv"))
	if err != nil {
		t.Fatal(err)
	}
	return Words(b)
}

// validateEnv checks words with spirv-val for the target environment
// env, where spirv-val is.
func validateEnv(t testing.TB, words []uint32, env string) {
	t.Helper()
	val, err := exec.LookPath("spirv-val")
	if err != nil {
		t.Skip("no spirv-val")
	}
	f := filepath.Join(t.TempDir(), "m.spv")
	if err := os.WriteFile(f, Bytes(words), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := exec.Command(val, "--target-env", env, f)
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Errorf("spirv-val: %v\n%s\n%s", err, out.String(), disassemble(words))
	}
}

// disassemble returns the module's text, where spirv-dis is.
func disassemble(words []uint32) string {
	dis, err := exec.LookPath("spirv-dis")
	if err != nil {
		return ""
	}
	cmd := exec.Command(dis, "--no-color", "-")
	cmd.Stdin = bytes.NewReader(Bytes(words))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return err.Error()
	}
	s := string(out)
	if lines := strings.Split(s, "\n"); len(lines) > 400 {
		s = strings.Join(lines[:400], "\n") + "\n..."
	}
	return s
}
