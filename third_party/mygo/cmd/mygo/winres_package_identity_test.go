package main

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestWindowsManifestPackageIdentity(t *testing.T) {
	base := &Config{Name: "Demo", Identifier: "com.example.demo", Version: "1.2.3"}
	plain := windowsManifest(base)
	if strings.Contains(plain, "<msix") {
		t.Fatalf("manifest without packageIdentity contains <msix>:\n%s", plain)
	}
	if err := xml.Unmarshal([]byte(plain), new(any)); err != nil {
		t.Fatalf("plain manifest is not valid XML: %v", err)
	}

	withID := &Config{
		Name:       "Demo",
		Identifier: "com.example.demo",
		Version:    "1.2.3",
		Windows: Windows{
			PackageIdentity: &WindowsPackageIdentity{
				Name:          "Example.Demo",
				Publisher:     `CN="Acme & Co.", O=Acme`,
				ApplicationID: "App",
			},
		},
	}
	manifest := windowsManifest(withID)
	want := `<msix xmlns="urn:schemas-microsoft-com:msix.v1" packageName="Example.Demo" publisher="CN=&#34;Acme &amp; Co.&#34;, O=Acme" applicationId="App"/>`
	if !strings.Contains(manifest, want) {
		t.Fatalf("manifest missing expected <msix> element:\nwant: %s\ngot:\n%s", want, manifest)
	}
	if err := xml.Unmarshal([]byte(manifest), new(any)); err != nil {
		t.Fatalf("manifest with packageIdentity is not valid XML: %v\n%s", err, manifest)
	}
}

func TestConfigValidatePackageIdentity(t *testing.T) {
	valid := &Config{
		Name:       "Demo",
		Identifier: "com.example.demo",
		Version:    "1.0.0",
		Windows: Windows{
			PackageIdentity: &WindowsPackageIdentity{
				Name:          "Example.Demo",
				Publisher:     "CN=Example",
				ApplicationID: "App",
			},
		},
	}
	if err := valid.validate(); err != nil {
		t.Fatalf("valid packageIdentity rejected: %v", err)
	}

	for name, id := range map[string]*WindowsPackageIdentity{
		"missing name":          {Publisher: "CN=Example", ApplicationID: "App"},
		"missing publisher":     {Name: "Example.Demo", ApplicationID: "App"},
		"missing applicationId": {Name: "Example.Demo", Publisher: "CN=Example"},
		"control char":          {Name: "Example\nDemo", Publisher: "CN=Example", ApplicationID: "App"},
	} {
		c := &Config{
			Name:       "Demo",
			Identifier: "com.example.demo",
			Version:    "1.0.0",
			Windows:    Windows{PackageIdentity: id},
		}
		if err := c.validate(); err == nil {
			t.Errorf("%s: expected validation error, got nil", name)
		}
	}
}
