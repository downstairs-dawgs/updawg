package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionAndSkillStatus(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	config := t.TempDir()
	for _, args := range [][]string{{"version"}, {"--version"}} {
		got, err := invoke(config, args...)
		if err != nil || got != "updawg "+buildVersion()+"\n" {
			t.Fatal(got, err)
		}
	}
	if out := run(t, config, "skill", "--check"); !strings.Contains(out, `"data":[]`) {
		t.Fatal(out)
	}
	if out := run(t, config, "skill", "--check", "-m", "antigravity"); !strings.Contains(out, `"current":false`) {
		t.Fatal(out)
	}
	run(t, config, "skill", "-m", "antigravity")
	run(t, config, "skill", "-m", "universal-project")
	if out := run(t, config, "skill", "--check"); strings.Count(out, `"current":true`) != 2 {
		t.Fatal(out)
	}
	dir := filepath.Join(home, ".gemini", "config", "skills", "updawg")
	for _, name := range []string{"SKILL.md", "agents/openai.yaml", ".updawg-skill-manifest.json", "LICENSE.txt"} {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		data[0] ^= 1
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		out := run(t, config, "skill", "--check", "-o", dir)
		if !strings.Contains(out, `"current":false`) || !strings.Contains(out, name) {
			t.Fatal(out)
		}
		if got := readSkillFile(t, dir, name); got != string(data) {
			t.Fatal("check changed the install")
		}
		var stdout, stderr bytes.Buffer
		cmd := Root()
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs([]string{"-D", config, "config", "contexts"})
		if err := cmd.Execute(); err != nil || !json.Valid(stdout.Bytes()) || !strings.Contains(stderr.String(), "updawg skill -m antigravity --force") {
			t.Fatal(err, stdout.String(), stderr.String())
		}
		if _, err := invoke(config, "skill", "--check", "-m", "antigravity", "-f"); err == nil {
			t.Fatal("allowed check and force")
		}
		run(t, config, "skill", "-m", "antigravity", "-f")
	}
	if out := run(t, config, "skill", "--check"); strings.Count(out, `"current":true`) != 2 {
		t.Fatal(out)
	}
}
