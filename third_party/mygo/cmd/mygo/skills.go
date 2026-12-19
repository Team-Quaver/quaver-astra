package main

import (
	"bufio"
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// skillFS holds the guides for agents that mygo skills serves, one
// directory each with its SKILL.md. automation/SKILL.md is
// mygo-automation's guide, kept the same (TestAutomationSkillUpToDate).
//
//go:embed skills
var skillFS embed.FS

// skill is a guide of skillFS: its name, the description of its front
// matter, which says when to use it, and its text.
type skill struct {
	name, description string
	text              []byte
}

// skills returns the guides, by name.
func skills() ([]skill, error) {
	dirs, err := fs.ReadDir(skillFS, "skills")
	if err != nil {
		return nil, err
	}
	var list []skill
	for _, d := range dirs {
		text, err := skillFS.ReadFile("skills/" + d.Name() + "/SKILL.md")
		if err != nil {
			return nil, err
		}
		list = append(list, skill{name: d.Name(), description: frontMatter(text, "description"), text: text})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
	return list, nil
}

// frontMatter returns the value of key in the front matter of a SKILL.md.
func frontMatter(text []byte, key string) string {
	s := bufio.NewScanner(bytes.NewReader(text))
	if !s.Scan() || s.Text() != "---" {
		return ""
	}
	for s.Scan() && s.Text() != "---" {
		if k, v, ok := strings.Cut(s.Text(), ":"); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func runSkills(args []string) error {
	flags := newFlags("skills", "[get <name>]", "Lists the guides for agents this version of the CLI carries, or prints one:\nmygo skills get maintenance. A project's mygo-skills skill tells agents\nto run it.")
	if err := flags.Parse(args); err != nil {
		return err
	}
	list, err := skills()
	if err != nil {
		return err
	}
	switch flags.Arg(0) {
	case "", "list":
		if flags.NArg() > 1 {
			flags.Usage()
			return flag2Err("expected no arguments after list")
		}
		fmt.Printf("MyGo %s guides for agents. Print one with: mygo skills get <name>\n", version)
		for _, s := range list {
			fmt.Printf("\n%s\n  %s\n", s.name, s.description)
		}
		return nil
	case "get":
		if flags.NArg() != 2 {
			flags.Usage()
			return flag2Err("expected the name of one guide")
		}
		for _, s := range list {
			if s.name == flags.Arg(1) {
				_, err := os.Stdout.Write(s.text)
				return err
			}
		}
		names := make([]string, len(list))
		for i, s := range list {
			names[i] = s.name
		}
		return fmt.Errorf("no guide %q: there are %s", flags.Arg(1), strings.Join(names, ", "))
	default:
		flags.Usage()
		return flag2Err("unknown subcommand " + flags.Arg(0))
	}
}

func runInstallSkills(args []string) error {
	flags := newFlags("install-skills", "[dir]", "Installs or updates the mygo-skills skill in .agents/skills and\n.claude/skills, which has agents load MyGo's guidance from the CLI the\nproject pins (mygo skills), and removes the copies of guides that earlier\nversions installed. Other skills and files are kept.")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		flags.Usage()
		return flag2Err("expected at most one project directory")
	}
	dir := dirArg(flags.Args())
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if err := installSkills(dir); err != nil {
		return err
	}
	logf("Installed skills in %s and %s", filepath.Join(dir, ".agents", "skills"), filepath.Join(dir, ".claude", "skills"))
	return nil
}

// copiedSkills are the files of the guides that init and install-skills
// copied into projects before mygo skills served them.
var copiedSkills = []string{
	"mygo-maintenance/SKILL.md", "mygo-maintenance/agents/openai.yaml",
	"mygo-native-modules/SKILL.md", "mygo-native-modules/agents/openai.yaml",
}

// claudeSkill is where Claude Code finds the mygo-skills stub: it reads
// a project's skills from .claude/skills, not .agents/skills. It gets the
// same SKILL.md, from the one embedded file, without Codex's
// agents/openai.yaml. A copy rather than a symlink, which a Windows
// checkout without core.symlinks turns into a text file.
const claudeSkill = ".claude/skills/mygo-skills/SKILL.md"

// installSkills writes the mygo-skills stub, for Codex and the agents
// that read .agents/skills and for Claude Code, and removes the files of
// the guides earlier versions copied, and their directories once empty,
// without touching other skills or extra files.
func installSkills(dir string) error {
	root := filepath.Join(dir, ".agents", "skills")
	for _, f := range copiedSkills {
		path := filepath.Join(root, filepath.FromSlash(f))
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		// Only an empty directory goes.
		for d := filepath.Dir(path); d != root; d = filepath.Dir(d) {
			if os.Remove(d) != nil {
				break
			}
		}
	}
	if err := writeTemplateDir(root, "shared/.agents/skills", templateData{}); err != nil {
		return err
	}
	content, err := templateFS.ReadFile("template/shared/.agents/skills/mygo-skills/SKILL.md")
	if err != nil {
		return err
	}
	target := filepath.Join(dir, filepath.FromSlash(claudeSkill))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, content, 0o644)
}
