package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteListTables(t *testing.T) {
	for _, pattern := range []string{"{0} and {1}", "<{0}> and [{1}]", "", "{0}", "{1}", "{1} then {0}", "{0}{0}{1}", "{0}{1}{1}", "{0}\x00{1}"} {
		t.Run(pattern, func(t *testing.T) {
			patterns := map[string]map[string]string{}
			for _, kind := range []string{"standard", "or", "unit"} {
				for _, suffix := range []string{"", "-short", "-narrow"} {
					patterns["listPattern-type-"+kind+suffix] = map[string]string{
						"2": "{0}, {1}", "start": "{0}, {1}", "middle": "{0}, {1}", "end": "{0} and {1}",
					}
				}
			}
			patterns["listPattern-type-unit-narrow"]["middle"] = pattern
			data, err := json.Marshal(map[string]any{"main": map[string]any{"en": map[string]any{"listPatterns": patterns}}})
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			err = writeListTables(out, []*localeRecord{{tag: "en"}}, []int{-1}, map[string][]byte{"main/en/listPatterns.json": data})
			valid := pattern == "{0} and {1}" || pattern == "<{0}> and [{1}]"
			if !valid {
				if err == nil || !strings.Contains(err.Error(), "en unit-narrow middle: unsupported list pattern") {
					t.Fatalf("invalid pattern returned %v", err)
				}
				if _, err := os.Stat(filepath.Join(out, "list_tables.go")); !os.IsNotExist(err) {
					t.Fatalf("invalid pattern wrote a table: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			first, err := os.ReadFile(filepath.Join(out, "list_tables.go"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(first), "const listSlotCount = 36") {
				t.Fatal("missing list slots")
			}
			if err := writeListTables(out, []*localeRecord{{tag: "en"}}, []int{-1}, map[string][]byte{"main/en/listPatterns.json": data}); err != nil {
				t.Fatal(err)
			}
			second, err := os.ReadFile(filepath.Join(out, "list_tables.go"))
			if err != nil {
				t.Fatal(err)
			}
			if string(first) != string(second) {
				t.Fatal("generation is not deterministic")
			}
		})
	}
}

func TestWriteListTablesMissingData(t *testing.T) {
	for _, data := range [][]byte{nil, []byte(`{`), []byte(`{"main":{}}`)} {
		if err := writeListTables(t.TempDir(), []*localeRecord{{tag: "en"}}, []int{-1}, map[string][]byte{"main/en/listPatterns.json": data}); err == nil {
			t.Errorf("missing or invalid data %q produced no error", data)
		}
	}
}
