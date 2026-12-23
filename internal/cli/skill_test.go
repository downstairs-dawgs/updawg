package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillModes(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(project)
	config := filepath.Join(home, "unused")
	printed, err := invoke(config, "skill")
	if err != nil || !strings.HasPrefix(printed, "---\nname: updawg\n") {
		t.Fatalf("skill: %v %q", err, printed)
	}
	for _, tc := range []struct{ mode, global, local string }{
		{"antigravity", ".gemini/config", ".agents"},
		{"claude", ".claude", ".claude"},
		{"codex", ".codex", ".codex"},
		{"gemini", ".gemini", ".gemini"},
		{"github", ".copilot", ".github"},
		{"universal", ".agents", ".agents"},
	} {
		for _, suffix := range []string{"", "-global", "-project"} {
			root, folder := home, tc.global
			if suffix == "-project" || (tc.mode == "github" && suffix == "") {
				root, folder = project, tc.local
			}
			dir := filepath.Join(root, folder, "skills", "updawg")
			out := run(t, config, "skill", "-m", tc.mode+suffix, "-f")
			if got := readSkillFile(t, dir, "SKILL.md"); got != printed {
				t.Fatalf("%s%s differs from printed skill", tc.mode, suffix)
			}
			readSkillFile(t, dir, "agents/openai.yaml")
			readSkillFile(t, dir, "LICENSE.txt")
			var manifest struct{ Name, Version string }
			raw := readSkillFile(t, dir, ".updawg-skill-manifest.json")
			if json.Unmarshal([]byte(raw), &manifest) != nil || manifest.Name != "updawg" ||
				!strings.HasPrefix(manifest.Version, "sha256:") || !strings.Contains(out, manifest.Version) {
				t.Fatalf("manifest %s, receipt %s", raw, out)
			}
		}
	}
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Fatal("skill touched the account store")
	}
}

func readSkillFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || len(data) == 0 {
		t.Fatalf("%s/%s: %v", dir, name, err)
	}
	return string(data)
}

func TestSkillReplacement(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	dir := filepath.Join(home, "custom")
	run(t, home, "skill", "-o", "~/custom")
	original := readSkillFile(t, dir, "SKILL.md")
	for _, name := range []string{"SKILL.md", "notes"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("mine"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"--mode", "other"}, {"--mode", "claude-typo"}, {"-m", ""}, {"-o", " "}, {"-f"},
		{"-m", "universal", "-o", dir, "-f"}, {"--outdir", dir},
	} {
		if _, err := invoke(home, append([]string{"skill"}, args...)...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if readSkillFile(t, dir, "SKILL.md") != "mine" {
		t.Fatal("replaced skill without --force")
	}
	run(t, home, "skill", "--outdir", "custom", "--force")
	if readSkillFile(t, dir, "SKILL.md") != original || readSkillFile(t, dir, "notes") != "mine" {
		t.Fatal("incorrect upgrade")
	}
}

func TestSkillRejectsLinks(t *testing.T) {
	for _, name := range []string{".", "agents", "SKILL.md", "agents/openai.yaml"} {
		dir := filepath.Join(t.TempDir(), "bundle")
		link := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), link); err != nil {
			t.Fatal(err)
		}
		if _, err := invoke(dir, "skill", "-o", dir, "-f"); err == nil {
			t.Fatalf("followed symlink %s", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "LICENSE.txt")); !os.IsNotExist(err) {
			t.Fatal("partially installed skill")
		}
	}
}
