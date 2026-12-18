package i18n

import (
	"slices"
	"testing"
)

func TestLanguages(t *testing.T) {
	resetRegistry(t)
	if Languages() != nil {
		t.Fatal("languages before any catalog")
	}
	first, err := NewCatalog(files(map[string]string{
		"en.json":      `{}`,
		"de.json":      `{}`,
		"zh-Hans.json": `{}`,
	}), "en")
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewCatalog(files(map[string]string{
		"fr.json": `{}`,
		"de.json": `{}`,
		"ja.json": `{}`,
	}), "fr")
	if err != nil {
		t.Fatal(err)
	}
	Register(first)
	Register(second)
	if got, want := Languages(), []string{"en", "de", "zh-Hans", "fr", "ja"}; !slices.Equal(got, want) {
		t.Errorf("Languages() = %q, want %q", got, want)
	}
	// Removing a language present in both catalogs keeps it until both remove it.
	if err := first.Remove("de"); err != nil {
		t.Fatal(err)
	}
	if got, want := Languages(), []string{"en", "zh-Hans", "fr", "de", "ja"}; !slices.Equal(got, want) {
		t.Errorf("after first.Remove(de): Languages() = %q, want %q", got, want)
	}
	if err := second.Remove("de"); err != nil {
		t.Fatal(err)
	}
	if got, want := Languages(), []string{"en", "zh-Hans", "fr", "ja"}; !slices.Equal(got, want) {
		t.Errorf("after second.Remove(de): Languages() = %q, want %q", got, want)
	}
}
