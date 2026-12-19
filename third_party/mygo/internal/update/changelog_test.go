package update

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestReleaseNotesHistory(t *testing.T) {
	changelog := strings.Join([]string{
		"# Changelog",
		"## [Unreleased]",
		"- Not shipped",
		"## [1.10.0] - 2026-11-30",
		"### Added",
		"An example:",
		"```md",
		"## 1.8.0",
		"```",
		"## [v1.2.0](https://example.com/v1.2.0)",
		"- Earlier",
		"## 1.11.0",
		"- Future",
		"## 1.10.0-beta.10",
		"- Latest preview",
		"## 1.10.0-beta.2",
		"- Earlier preview",
		"## 1.2.0+duplicate",
		"- Duplicate",
		"## 1.9.0",
		"- Recent",
		"## 1.8.1",
		"",
	}, "\r\n")
	notes, history := ReleaseNotes(changelog, "v1.10.0")
	if want := "### Added\nAn example:\n```md\n## 1.8.0\n```"; notes != want {
		t.Errorf("target notes = %q, want %q", notes, want)
	}
	if want := []ReleaseNote{{"1.9.0", "- Recent"}, {"1.2.0", "- Earlier"}}; !slices.Equal(history, want) {
		t.Errorf("stable history = %+v, want %+v", history, want)
	}

	notes, history = ReleaseNotes(changelog, "1.10.0-beta.10")
	if want := []ReleaseNote{{"1.10.0-beta.2", "- Earlier preview"}, {"1.9.0", "- Recent"}, {"1.2.0", "- Earlier"}}; notes != "- Latest preview" || !slices.Equal(history, want) {
		t.Fatalf("prerelease notes = %q, history = %+v", notes, history)
	}
	m := Manifest{Version: "1.10.0-beta.10", Notes: notes, Changelog: history}
	if got, want := m.NotesSince("v1.9.0+build"), "## 1.10.0-beta.10\n\n- Latest preview\n\n## 1.10.0-beta.2\n\n- Earlier preview"; got != want {
		t.Errorf("prerelease upgrade notes = %q, want %q", got, want)
	}
}

func TestReleaseNotesLimitsHistory(t *testing.T) {
	var changelog strings.Builder
	for i := range maxReleaseHistory + 5 {
		fmt.Fprintf(&changelog, "## 1.%d.0\n- Notes\n", i)
	}
	target := fmt.Sprintf("1.%d.0", maxReleaseHistory+4)
	_, history := ReleaseNotes(changelog.String(), target)
	if len(history) != maxReleaseHistory {
		t.Fatalf("history = %d releases, want %d", len(history), maxReleaseHistory)
	}
	for i, note := range history {
		if want := fmt.Sprintf("1.%d.0", maxReleaseHistory+3-i); note.Version != want {
			t.Errorf("history[%d] = %q, want %q", i, note.Version, want)
		}
	}
}
