package skill

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

type Status struct {
	Receipt
	Mode    string `json:"mode,omitempty"`
	Current bool   `json:"current"`
	Reason  string `json:"reason,omitempty"`
}

// Project and global copies can diverge. Check every installed bundle once.
// An explicit mode or output directory also reports a missing installation.
func Check(mode, outdir string) ([]Status, error) {
	entries, version, err := bundle()
	if err != nil {
		return nil, err
	}
	modes := []string{mode}
	all := mode == "" && outdir == ""
	if all {
		modes = []string{"universal-project", "claude-project", "codex-project", "gemini-project", "github", "antigravity", "universal", "claude", "codex", "gemini", "github-global"}
	}
	statuses := []Status{}
	seen := map[string]bool{}
	for _, m := range modes {
		dir, err := Destination(m, outdir)
		if err != nil {
			return nil, err
		}
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if _, err := os.Stat(dir); all && os.IsNotExist(err) {
			continue
		}
		status := Status{Receipt: Receipt{Path: dir, Version: version}, Mode: m, Current: true}
		// The repository ships the skill source without installer metadata.
		files := entries
		if m == "universal-project" && checkout(dir) {
			files = entries[:2]
			status.Mode = "source"
		}
		for _, f := range files {
			path := filepath.Join(dir, f.name)
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() {
				status.Reason = "missing or invalid " + f.name
			} else if info.Size() != int64(len(f.data)) {
				status.Reason = "changed " + f.name
			} else if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, f.data) {
				status.Reason = "changed or unreadable " + f.name
			}
			if status.Reason != "" {
				status.Current = false
				break
			}
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

func checkout(dir string) bool {
	root := filepath.Join(dir, "..", "..", "..")
	mod, err := os.Stat(filepath.Join(root, "go.mod"))
	if err != nil || !mod.Mode().IsRegular() || mod.Size() > 1<<20 {
		return false
	}
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	return err == nil && bytes.HasPrefix(data, []byte("module github.com/downstairs-dawgs/updawg\n"))
}

func (s Status) Warning() string {
	if s.Mode == "source" {
		return "updawg skill source differs from this binary. Rebuild updawg from the checkout."
	}
	return fmt.Sprintf("updawg skill %s is outdated (%s). Refresh with updawg skill -m %s --force", s.Mode, s.Reason, s.Mode)
}
