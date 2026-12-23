// Package skill installs the agent instructions shipped with the CLI.
package skill

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/downstairs-dawgs/updawg"
)

const source = ".agents/skills/updawg/"

func Markdown() ([]byte, error) {
	return updawg.Skill.ReadFile(source + "SKILL.md")
}

// Destination follows clacks. Only github defaults to the current project.
func Destination(mode, outdir string) (string, error) {
	if outdir != "" {
		if strings.HasPrefix(outdir, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			outdir = filepath.Join(home, outdir[2:])
		}
		return filepath.Abs(outdir)
	}
	client, scope, explicit := strings.Cut(mode, "-")
	if explicit && scope != "global" && scope != "project" {
		return "", fmt.Errorf("unknown skill mode %q", mode)
	}
	project := scope == "project" || (client == "github" && !explicit)
	var dir string
	switch client {
	case "antigravity":
		dir = ".gemini/config"
		if project {
			dir = ".agents"
		}
	case "universal":
		dir = ".agents"
	case "claude", "codex", "gemini":
		dir = "." + client
	case "github":
		dir = ".copilot"
		if project {
			dir = ".github"
		}
	default:
		return "", fmt.Errorf("unknown skill mode %q", mode)
	}
	if !project {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, dir)
	}
	return filepath.Abs(filepath.Join(dir, "skills", "updawg"))
}

type Receipt struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

type file struct {
	name string
	data []byte
}

func bundle() ([]file, string, error) {
	var entries []file
	hash := sha256.New()
	for _, name := range []string{"SKILL.md", "agents/openai.yaml", "LICENSE.txt"} {
		path := source + name
		if name == "LICENSE.txt" {
			path = "LICENSE"
		}
		data, err := updawg.Skill.ReadFile(path)
		if err != nil {
			return nil, "", err
		}
		entries = append(entries, file{name, data})
		fmt.Fprintf(hash, "%s %d\n", name, len(data))
		hash.Write(data)
	}
	version := fmt.Sprintf("sha256:%x", hash.Sum(nil))
	manifest, err := json.Marshal(map[string]string{"name": "updawg", "version": version})
	if err != nil {
		return nil, "", err
	}
	entries = append(entries, file{".updawg-skill-manifest.json", append(manifest, '\n')})

	return entries, version, nil
}

func Install(dir string, force bool) (Receipt, error) {
	var receipt Receipt
	entries, version, err := bundle()
	if err != nil {
		return receipt, err
	}
	// Validate every destination before replacing any file. Never remove a
	// caller-supplied directory or write through a linked skill.
	for _, path := range []string{dir, filepath.Join(dir, "agents")} {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return receipt, err
		}
		if !info.IsDir() {
			return receipt, fmt.Errorf("expected a directory at %s", path)
		}
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return receipt, err
		}
		if !info.Mode().IsRegular() {
			return receipt, fmt.Errorf("refusing to replace %s", path)
		}
		if !force {
			return receipt, fmt.Errorf("%s exists, use --force to replace", path)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "agents"), 0755); err != nil {
		return receipt, err
	}
	for _, entry := range entries {
		if err := writeFile(filepath.Join(dir, entry.name), entry.data, force); err != nil {
			return receipt, err
		}
	}
	return Receipt{Path: dir, Version: version}, nil
}

func writeFile(path string, data []byte, force bool) error {
	// Publish complete files without overwriting a concurrent first install.
	f, err := os.CreateTemp(filepath.Dir(path), ".updawg-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if force {
		return os.Rename(f.Name(), path)
	}
	return os.Link(f.Name(), path)
}
