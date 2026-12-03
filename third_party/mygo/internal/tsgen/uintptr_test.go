package tsgen

import (
	"encoding/json/v2"
	"reflect"
	"strings"
	"testing"
)

func TestUintptrIsANumber(t *testing.T) {
	type payload struct {
		Handle uintptr         `json:"handle"`
		Quoted uintptr         `json:"quoted,string"`
		Counts map[uintptr]int `json:"counts"`
	}
	value := payload{Handle: 7, Quoted: 8, Counts: map[uintptr]int{9: 42}}
	wire, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"handle":7,"quoted":"8","counts":{"9":42}}`; string(wire) != want {
		t.Fatalf("wire = %s, want %s", wire, want)
	}
	typ := reflect.TypeFor[payload]()
	if err := Validate(typ); err != nil {
		t.Fatal(err)
	}
	out, err := Generate(Model{Events: []Event{{Name: "payload", Type: typ}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"handle: number;", "quoted: string;", "counts: Record<number, number>;"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("client lacks %q:\n%s", want, out)
		}
	}
}
