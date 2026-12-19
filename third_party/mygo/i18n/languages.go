package i18n

import "slices"

// Languages returns the languages of the catalogs the app registered, the
// source language of the first one first, or nil when it registered none.
func Languages() []string {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if len(registry.catalogs) == 0 {
		return nil
	}
	var out []string
	for _, c := range registry.catalogs {
		for _, tag := range c.langs() {
			if tag != "" && !slices.Contains(out, tag) {
				out = append(out, tag)
			}
		}
	}
	return out
}
