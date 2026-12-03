package tsgen

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type appenderMapKey struct{ ID int }

func (k appenderMapKey) AppendText(b []byte) ([]byte, error) {
	return fmt.Appendf(b, "id-%d", k.ID), nil
}

func TestTextAppenderMapKey(t *testing.T) {
	value := map[appenderMapKey]int{{ID: 7}: 42}
	wire, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if string(wire) != `{"id-7":42}` {
		t.Fatalf("wire = %s", wire)
	}
	typ := reflect.TypeOf(value)
	if err := Validate(typ); err != nil {
		t.Fatal(err)
	}
	out, err := Generate(Model{Events: []Event{{Name: "payload", Type: typ}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "Record<string, number>") {
		t.Fatalf("unexpected client:\n%s", out)
	}
}
