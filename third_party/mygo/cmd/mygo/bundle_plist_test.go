package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestWritePlistValueStringSlice(t *testing.T) {
	var b bytes.Buffer
	writePlistValue(&b, map[string]any{
		"LSApplicationQueriesSchemes": []string{"https", "a&b"},
	}, "")
	got := b.String()
	want := "<dict>\n" +
		"\t<key>LSApplicationQueriesSchemes</key>\n" +
		"\t<array>\n" +
		"\t\t<string>https</string>\n" +
		"\t\t<string>a&amp;b</string>\n" +
		"\t</array>\n" +
		"</dict>\n"
	if got != want {
		t.Fatalf("writePlistValue([]string):\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(got, "<array>") {
		t.Fatal("missing array element")
	}
}
