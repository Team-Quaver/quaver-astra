//go:build darwin && !ios

package darwin

import (
	"errors"
	"strings"
	"testing"
)

// TestEvalThrowing checks that CallAsyncFunction gets the result its
// function throws back from the exception's message, and the function's
// own failures as they were (#3131).
func TestEvalThrowing(t *testing.T) {
	body := evalThrowing("return 'x'")
	if !strings.HasPrefix(body, "const r=await(async()=>{return 'x'\n})();throw ") || strings.Count(body, evalMark) != 2 {
		t.Errorf("evalThrowing = %q", body)
	}
	for _, c := range []struct{ msg, res, err string }{
		{evalMark + `{"ok":true,"v":1}` + evalMark, `{"ok":true,"v":1}`, ""},
		{"Error: " + evalMark + "a" + evalMark + "b" + evalMark, "a" + evalMark + "b", ""},
		{evalMark + evalMark, "", ""},
		{"SyntaxError: Unexpected token ';'", "", "SyntaxError: Unexpected token ';'"},
		{"mygo-eval-x;", "", "mygo-eval-x;"},
		{evalMark, "", evalMark},
	} {
		res, err := evalResult(errors.New(c.msg))
		got := ""
		if err != nil {
			got = err.Error()
		}
		if res != c.res || got != c.err {
			t.Errorf("evalResult(%q) = %q, %q; want %q, %q", c.msg, res, got, c.res, c.err)
		}
	}
}

// TestWebKitBranch checks the branch read from WebKit's bundle versions,
// which tells whether the bridge posts with fetch (#3131).
func TestWebKitBranch(t *testing.T) {
	for v, want := range map[string]int{
		"20621.3.11.11.3":  621, // macOS 15, Safari 18.6
		"22625.1.29.11.27": 625, // macOS 27
		"16611.1.21.161.6": 611,
		"":                 0,
		"x.1":              0,
	} {
		if got := webKitBranch(v); got != want {
			t.Errorf("webKitBranch(%q) = %d, want %d", v, got, want)
		}
	}
}
