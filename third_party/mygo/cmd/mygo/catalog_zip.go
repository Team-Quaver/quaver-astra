package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/internal/i18ngen"
)

// minCatalogSaving is how much smaller than its JSON files a zip of an
// app's catalogs must be for a production build to embed the zip: reading
// it links archive/zip, about 85 KB of an app's binary, which small
// catalogs would not save.
const minCatalogSaving = 256 << 10

// catalogOverlay adds to overlay, for a production build, the accessors of
// the app's catalogs (i18ngen.GoZip) and the zip of the catalogs they
// embed, written into work, in place of catalog_gen.go and the JSON files
// it embeds, when the zip saves enough (minCatalogSaving). The project
// keeps its files, which go build, go test and mygo dev embed.
func catalogOverlay(c *Config, work string, overlay map[string]string) error {
	if c.I18n == nil {
		return nil
	}
	cat, diags, err := loadCatalogs(c)
	if err != nil {
		return err
	}
	if err := diags.Err(); err != nil {
		return err
	}
	src := c.path(c.I18n.Dir)
	names := slices.Sorted(maps.Keys(cat.Files))
	for i := range names {
		names[i] += ".json"
	}
	zipped, size, err := zipCatalogs(src, names)
	if err != nil {
		return err
	}
	if size-len(zipped) < minCatalogSaving {
		return nil
	}
	// The directory as go build names it, which the overlay's paths must
	// match: the project's path may go through a symbolic link.
	dir, err := goPackageDir(c, src)
	if err != nil {
		return err
	}
	zipTarget := filepath.Join(dir, i18ngen.CatalogZipFile)
	if _, err := os.Lstat(zipTarget); err == nil {
		return fmt.Errorf("%s is in the way of embedding the catalogs; rename it", zipTarget)
	}
	pkg, err := i18ngen.PackageName(src)
	if err != nil {
		return err
	}
	gen, err := i18ngen.GoZip(cat, pkg)
	if err != nil {
		return err
	}
	zipPath := filepath.Join(work, i18ngen.CatalogZipFile)
	if err := os.WriteFile(zipPath, zipped, 0o644); err != nil {
		return err
	}
	genPath := filepath.Join(work, i18ngen.GoFile)
	if err := os.WriteFile(genPath, gen, 0o644); err != nil {
		return err
	}
	overlay[filepath.Join(dir, i18ngen.GoFile)] = genPath
	overlay[zipTarget] = zipPath
	logf("Compressed the catalogs from %s to %s", formatSize(int64(size)), formatSize(int64(len(zipped))))
	return nil
}

// zipCatalogs returns a zip of the files names in dir, as they are, and
// their size.
func zipCatalogs(dir string, names []string) ([]byte, int, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, flate.BestCompression)
	})
	size := 0
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, 0, err
		}
		size += len(data)
		w, err := z.Create(name)
		if err != nil {
			return nil, 0, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, 0, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, 0, err
	}
	return b.Bytes(), size, nil
}

// goPackageDir returns dir, a directory of the app's module, as go build
// names it.
func goPackageDir(c *Config, dir string) (string, error) {
	rel, err := filepath.Rel(c.root, dir)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	cmd := goCommand(c.root, nil, "list", "-f", "{{.Dir}}", "./"+filepath.ToSlash(rel))
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go list %s: %w", rel, err)
	}
	return strings.TrimSpace(out.String()), nil
}
