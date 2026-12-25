package push

import (
	"encoding/json"
	"testing"
)

func TestDecidePresentation(t *testing.T) {
	t.Cleanup(func() {
		presentMu.Lock()
		presentFn = nil
		presentMu.Unlock()
	})

	// With no handler registered, notifications show by default.
	if key, show, ok := decidePresentation([]byte(`{"key":1,"data":{"thread":"open"}}`)); !ok || key != 1 || !show {
		t.Fatalf("default decidePresentation = (%d, %v, %v), want (1, true, true)", key, show, ok)
	}

	var gotPayload []byte
	presentMu.Lock()
	presentFn = func(data []byte) bool {
		gotPayload = append([]byte(nil), data...)
		var m map[string]any
		if json.Unmarshal(data, &m) != nil {
			return true
		}
		return m["thread"] != "open"
	}
	presentMu.Unlock()

	if key, show, ok := decidePresentation([]byte(`{"key":2,"data":{"thread":"open","count":3}}`)); !ok || key != 2 || show {
		t.Fatalf("open thread = (%d, %v, %v), want (2, false, true)", key, show, ok)
	}
	if string(gotPayload) != `{"thread":"open","count":3}` {
		t.Fatalf("payload = %s", gotPayload)
	}

	if key, show, ok := decidePresentation([]byte(`{"key":3,"data":{"thread":"other"}}`)); !ok || key != 3 || !show {
		t.Fatalf("other thread = (%d, %v, %v), want (3, true, true)", key, show, ok)
	}

	// Missing or null data is normalized to an empty JSON object.
	if key, show, ok := decidePresentation([]byte(`{"key":4}`)); !ok || key != 4 || !show {
		t.Fatalf("empty data = (%d, %v, %v), want (4, true, true)", key, show, ok)
	}
	if string(gotPayload) != "{}" {
		t.Fatalf("empty payload = %s, want {}", gotPayload)
	}

	if _, _, ok := decidePresentation([]byte(`not json`)); ok {
		t.Fatal("invalid JSON should not produce a reply")
	}
}
