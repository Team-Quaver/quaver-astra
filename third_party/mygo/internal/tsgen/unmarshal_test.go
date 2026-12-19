package tsgen

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type unmarshalOnlyStruct struct{ N int }

func (v *unmarshalOnlyStruct) UnmarshalJSON(b []byte) error {
	var s string
	if err := jsonv1.Unmarshal(b, &s); err != nil {
		return err
	}
	n, err := strconv.Atoi(s)
	if err == nil {
		v.N = n
	}
	return err
}

type unmarshalFromOnlyStruct struct{ N int }

func (v *unmarshalFromOnlyStruct) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	b, err := dec.ReadValue()
	if err != nil {
		return err
	}
	var s string
	if err := jsonv1.Unmarshal(b, &s); err != nil {
		return err
	}
	n, err := strconv.Atoi(s)
	if err == nil {
		v.N = n
	}
	return err
}

type textUnmarshalOnlyStruct struct{ N int }

func (v *textUnmarshalOnlyStruct) UnmarshalText(b []byte) error {
	n, err := strconv.Atoi(string(b))
	if err == nil {
		v.N = n
	}
	return err
}

type textBoth int

func (v textBoth) MarshalText() ([]byte, error) { return []byte(strconv.Itoa(int(v))), nil }

func (v *textBoth) UnmarshalText(b []byte) error {
	n, err := strconv.Atoi(string(b))
	if err == nil {
		*v = textBoth(n)
	}
	return err
}

// A custom unmarshaler can accept a different shape from the default Go
// representation, so the client cannot describe it as that representation.
func TestUnmarshalOnlyTypesAreUnknown(t *testing.T) {
	type payload struct {
		JSON unmarshalOnlyStruct     `json:"json"`
		From unmarshalFromOnlyStruct `json:"from"`
		Text textUnmarshalOnlyStruct `json:"text"`
		Both textBoth                `json:"both"`
	}
	out, err := Generate(Model{Events: []Event{{Name: "payload", Type: reflect.TypeFor[payload]()}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"json: unknown;", "from: unknown;", "text: unknown;", "both: string;"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("client lacks %q:\n%s", want, out)
		}
	}
}

type invalidUnmarshalOnlyStruct struct {
	N  int
	Ch chan int
}

func (*invalidUnmarshalOnlyStruct) UnmarshalJSON([]byte) error { return nil }

// An unmarshaler does not change the default representation used to send the
// value to the page, so its Go fields still have to be JSON-encodable.
func TestValidateUnmarshalOnlyDefaultShape(t *testing.T) {
	if err := Validate(reflect.TypeFor[invalidUnmarshalOnlyStruct]()); err == nil {
		t.Fatal("a default representation with a channel should fail")
	}
}

func TestValidateRejectsEmbeddedUnmarshalOnly(t *testing.T) {
	type payload struct{ unmarshalOnlyStruct }
	if err := Validate(reflect.TypeFor[payload]()); err == nil {
		t.Fatal("an embedded type with an unmarshaler should fail")
	}
}
