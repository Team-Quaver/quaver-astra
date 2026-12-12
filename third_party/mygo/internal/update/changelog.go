package update

import (
	"encoding/json"
	"slices"
	"strings"
)

// ReleaseNote is the Markdown for an earlier version in a manifest.
type ReleaseNote struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
}

// ReleaseHistory is optional display metadata. A custom feed using
// another shape for changelog still supplies its ordinary update.
type ReleaseHistory []ReleaseNote

func (h *ReleaseHistory) UnmarshalJSON(data []byte) error {
	var notes []ReleaseNote
	if err := json.Unmarshal(data, &notes); err != nil {
		notes = nil
	}
	*h = notes
	return nil
}

const maxReleaseHistory = 20

// ReleaseNotes returns the version's section of a Markdown changelog and
// the most recent earlier releases. A section starts at "## <version>"
// or "## [<version>]", as in Keep a Changelog. A date or other text may
// follow the version.
func ReleaseNotes(changelog, version string) (notes string, history []ReleaseNote) {
	changelog = strings.ReplaceAll(changelog, "\r\n", "\n")
	version = strings.TrimPrefix(version, "v")
	collectHistory := releaseVersion(version)
	var section string
	start, pos := 0, 0
	found := false
	save := func(end int) {
		if section == "" {
			return
		}
		body := strings.TrimSpace(changelog[start:end])
		if section == version && !found {
			notes, found = body, true
		} else if collectHistory && body != "" && earlierRelease(section, version) {
			history = append(history, ReleaseNote{Version: section, Notes: body})
		}
	}
	var fence byte
	var width int
	for line := range strings.Lines(changelog) {
		mark, count, tail := changelogFence(line)
		switch {
		case width > 0:
			if mark == fence && count >= width && strings.TrimSpace(tail) == "" {
				width = 0
			}
		case count >= 3 && (mark != '`' || !strings.Contains(tail, "`")):
			fence, width = mark, count
		case strings.HasPrefix(line, "## "):
			save(pos)
			section = ""
			if fields := strings.Fields(line[3:]); len(fields) != 0 {
				section = strings.TrimPrefix(headingVersion(fields[0]), "v")
			}
			start = pos + len(line)
		}
		pos += len(line)
	}
	save(pos)
	return notes, recentReleaseNotes(history)
}

// changelogFence reads a Markdown fence at the start of a line, after up
// to three spaces. Version-like headings inside an open fence are code.
func changelogFence(line string) (mark byte, width int, tail string) {
	rest := strings.TrimLeft(line, " ")
	if len(line)-len(rest) > 3 || len(rest) == 0 || (rest[0] != '`' && rest[0] != '~') {
		return 0, 0, ""
	}
	mark = rest[0]
	for width < len(rest) && rest[width] == mark {
		width++
	}
	return mark, width, rest[width:]
}

// headingVersion reads the version from "1.2.0", "[1.2.0]" or
// "[1.2.0](link)", as Keep a Changelog and release tools write it.
func headingVersion(s string) string {
	if rest, ok := strings.CutPrefix(s, "["); ok {
		s, _, _ = strings.Cut(rest, "]")
	}
	return s
}

// releaseVersion recognizes dotted version numbers, with the same
// prerelease and build separators as Compare.
func releaseVersion(v string) bool {
	v = strings.TrimPrefix(v, "v")
	base, build, hasBuild := strings.Cut(v, "+")
	core, pre, hasPre := strings.Cut(base, "-")
	if !strings.Contains(core, ".") || (hasPre && !versionIdentifiers(pre)) || (hasBuild && !versionIdentifiers(build)) {
		return false
	}
	for part := range strings.SplitSeq(core, ".") {
		if part == "" || strings.ContainsFunc(part, func(r rune) bool { return r < '0' || r > '9' }) {
			return false
		}
	}
	return true
}

func versionIdentifiers(v string) bool {
	for part := range strings.SplitSeq(v, ".") {
		if part == "" || strings.ContainsFunc(part, func(r rune) bool {
			return r != '-' && (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z')
		}) {
			return false
		}
	}
	return true
}

// earlierRelease leaves prerelease notes to prerelease manifests, as
// the stable update feed leaves out prerelease builds.
func earlierRelease(v, target string) bool {
	base, _, _ := strings.Cut(v, "+")
	targetBase, _, _ := strings.Cut(target, "+")
	return releaseVersion(v) && Compare(v, target) < 0 &&
		(!strings.Contains(base, "-") || strings.Contains(targetBase, "-"))
}

func recentReleaseNotes(notes []ReleaseNote) []ReleaseNote {
	slices.SortStableFunc(notes, func(a, b ReleaseNote) int { return Compare(b.Version, a.Version) })
	notes = slices.CompactFunc(notes, func(a, b ReleaseNote) bool { return Compare(a.Version, b.Version) == 0 })
	return notes[:min(len(notes), maxReleaseHistory)]
}

// NotesSince returns the notes for upgrading from current. A legacy
// manifest or a single-version upgrade keeps the target's notes as is.
func (m *Manifest) NotesSince(current string) string {
	if len(m.Changelog) == 0 || !releaseVersion(m.Version) {
		return m.Notes
	}
	var history []ReleaseNote
	for _, r := range m.Changelog {
		if strings.TrimSpace(r.Notes) != "" && earlierRelease(r.Version, m.Version) && Compare(r.Version, current) > 0 {
			history = append(history, r)
		}
	}
	if len(history) == 0 {
		return m.Notes
	}
	var b strings.Builder
	write := func(version, notes string) {
		if b.Len() != 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("## ")
		b.WriteString(version)
		b.WriteString("\n\n")
		b.WriteString(notes)
	}
	if m.Notes != "" {
		write(m.Version, m.Notes)
	}
	for _, r := range recentReleaseNotes(history) {
		write(r.Version, r.Notes)
	}
	return b.String()
}
