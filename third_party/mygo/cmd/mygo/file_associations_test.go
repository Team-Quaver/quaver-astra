package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestFileAssociationPlatformsValidation(t *testing.T) {
	for _, platforms := range [][]string{nil, {}, {"darwin", "windows", "linux", "ios", "android"}} {
		c := &Config{FileAssociations: []FileAssociation{{Ext: []string{"note"}, Platforms: platforms}}}
		if err := c.validate(); err != nil {
			t.Errorf("platforms %q: %v", platforms, err)
		}
	}
	for _, platforms := range [][]string{{""}, {"freebsd"}, {"linux", "linux"}} {
		c := &Config{FileAssociations: []FileAssociation{{Ext: []string{"note"}, Platforms: platforms}}}
		err := c.validate()
		if err == nil || !strings.Contains(err.Error(), "fileAssociations[0].platforms") {
			t.Errorf("platforms %q: got %v, want a platforms validation error", platforms, err)
		}
	}
}

func TestFileAssociationPlatformsConsumers(t *testing.T) {
	c := &Config{
		Name: "Notes", Slug: "notes", Identifier: "com.example.notes",
		FileAssociations: []FileAssociation{
			{Ext: []string{"md"}, MimeType: "text/markdown"},
			{Ext: []string{"mac"}, Platforms: []string{"darwin"}},
			{Ext: []string{"win"}, Platforms: []string{"windows"}},
			{Ext: []string{"lin"}, MimeType: "application/x-notes-lin", Platforms: []string{"linux"}},
			{Ext: []string{"ios"}, Platforms: []string{"ios"}},
		},
	}

	plist := string(infoPlist(c, "Notes", "", ""))
	for _, want := range []string{"<string>md</string>", "<string>mac</string>"} {
		if !strings.Contains(plist, want) {
			t.Errorf("Info.plist lacks %q:\n%s", want, plist)
		}
	}
	for _, absent := range []string{"<string>win</string>", "<string>lin</string>", "<string>ios</string>"} {
		if strings.Contains(plist, absent) {
			t.Errorf("Info.plist contains non-darwin extension %q:\n%s", absent, plist)
		}
	}

	reg, unreg, _ := nsisAssociations(c, "Notes.exe")
	for _, want := range []string{"\\.md\\OpenWithProgids", "\\.win\\OpenWithProgids"} {
		if !strings.Contains(reg, want) {
			t.Errorf("NSIS registration lacks %q:\n%s", want, reg)
		}
	}
	for _, absent := range []string{"\\.mac\\OpenWithProgids", "\\.lin\\OpenWithProgids", "\\.ios\\OpenWithProgids"} {
		if strings.Contains(reg, absent) {
			t.Errorf("NSIS registration contains non-windows extension %q:\n%s", absent, reg)
		}
	}
	if !strings.Contains(unreg, `DeleteRegValue HKCU "Software\Classes\.win\OpenWithProgids"`) {
		t.Errorf("NSIS unregistration lacks the windows association:\n%s", unreg)
	}
	if reg, unreg, _ := nsisAssociations(&Config{Identifier: "com.example.notes", FileAssociations: []FileAssociation{{Ext: []string{"mac"}, Platforms: []string{"darwin"}}}}, "Notes.exe"); reg != "" || unreg != "" {
		t.Errorf("filtered NSIS associations = %q / %q, want empty", reg, unreg)
	}

	entry := linuxDesktopEntry(c, "notes", "notes")
	if !strings.Contains(entry, "Exec=notes %U\n") || !strings.Contains(entry, "text/markdown") || !strings.Contains(entry, "application/x-notes-lin") {
		t.Errorf("Linux desktop entry lacks Linux associations:\n%s", entry)
	}
	for _, absent := range []string{"application/x-notes-mac", "application/x-notes-win", "application/x-notes-ios"} {
		if strings.Contains(entry, absent) {
			t.Errorf("Linux desktop entry contains non-Linux MIME type %q:\n%s", absent, entry)
		}
	}
	if entry := linuxDesktopEntry(&Config{Name: "Notes", FileAssociations: []FileAssociation{{Ext: []string{"mac"}, Platforms: []string{"darwin"}}}}, "notes", "notes"); strings.Contains(entry, "MimeType=") || strings.Contains(entry, " %U") {
		t.Errorf("Linux desktop entry with no matching associations:\n%s", entry)
	}

	docs, _, _ := iosDocumentTypes(c, func(string) string { return "" })
	var iosTypes []string
	for _, d := range docs {
		iosTypes = append(iosTypes, fmt.Sprint(d))
	}
	if got := strings.Join(iosTypes, "\n"); !strings.Contains(got, ".md") || !strings.Contains(got, ".ios") || strings.Contains(got, ".mac") || strings.Contains(got, ".win") {
		t.Errorf("iOS document types = %s, want md and ios only", got)
	}

	manifest := string(androidManifest(&Config{
		Name: "Notes", Slug: "notes", Identifier: "com.example.notes",
		FileAssociations: []FileAssociation{
			{Ext: []string{"md"}, MimeType: "text/markdown"},
			{Ext: []string{"apk2"}, MimeType: "application/x-notes-android", Platforms: []string{"android"}},
			{Ext: []string{"mac"}, MimeType: "application/x-notes-mac", Platforms: []string{"darwin"}},
		},
	}, mobilePlugins{}))
	if !strings.Contains(manifest, "text/markdown") || !strings.Contains(manifest, "application/x-notes-android") || strings.Contains(manifest, "application/x-notes-mac") {
		t.Errorf("Android manifest's file filters:\n%s", manifest)
	}

	if got := c.fileExtensions("darwin"); !strings.EqualFold(strings.Join(got, ","), "md,mac") {
		t.Errorf("darwin runtime extensions = %v", got)
	}
	if got := c.fileExtensions("windows"); !strings.EqualFold(strings.Join(got, ","), "md,win") {
		t.Errorf("windows runtime extensions = %v", got)
	}
}

func TestFileAssociationPlatformsLinuxPackages(t *testing.T) {
	for _, platforms := range [][]string{{"linux"}, {"darwin"}} {
		c := &Config{Name: "Notes", Slug: "notes", Version: "1.0.0", FileAssociations: []FileAssociation{{Ext: []string{"note"}, MimeType: "application/x-notes", Platforms: platforms}}}
		stage := t.TempDir()
		if err := os.WriteFile(stage+"/notes", []byte("app"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := writeLinuxDesktop(c, stage, "notes"); err != nil {
			t.Fatal(err)
		}
		entries, err := entryNames(stage)
		if err != nil {
			t.Fatal(err)
		}
		deb, err := writeDeb(c, stage, "notes", "amd64", entries, nil)
		if err != nil {
			t.Fatal(err)
		}
		files := debData(t, deb)
		entry := files["usr/share/applications/notes.desktop"]
		if matches := strings.Contains(entry, "MimeType=application/x-notes;"); matches != (platforms[0] == "linux") {
			t.Errorf("platforms %q Debian desktop entry = %q", platforms, entry)
		}
		_, hasMimePackage := files["usr/share/mime/packages/notes.xml"]
		if hasMimePackage != (platforms[0] == "linux") {
			t.Errorf("platforms %q Debian MIME package presence = %v", platforms, hasMimePackage)
		}

		rpm, lookErr := exec.LookPath("rpm")
		if lookErr == nil {
			written, err := writeRpm(c, stage, "notes", "amd64", entries, nil)
			if err != nil {
				t.Fatal(err)
			}
			listing := rpmQuery(t, rpm, written, "-qpl")
			if strings.Contains(listing, "/usr/share/mime/packages/notes.xml") != (platforms[0] == "linux") {
				t.Errorf("platforms %q RPM MIME package listing = %s", platforms, listing)
			}
		}
	}
}
