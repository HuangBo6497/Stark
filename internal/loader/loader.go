package loader

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Dependency struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
}

type Manifest struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Version          string       `json:"version"`
	Description      string       `json:"description,omitempty"`
	Command          []string     `json:"command"`
	TimeoutMS        int          `json:"timeout_ms,omitempty"`
	MaxRetries       int          `json:"max_retries,omitempty"`
	FailureThreshold int          `json:"failure_threshold,omitempty"`
	CooldownMS       int          `json:"cooldown_ms,omitempty"`
	Dependencies     []Dependency `json:"dependencies,omitempty"`
	MinHostVersion   string       `json:"min_host_version,omitempty"`
}

func LoadManifests(root string) ([]Manifest, error) {
	var manifests []Manifest
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Base(path) != "plugin.json" {
			return nil
		}
		m, err := readManifest(path)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", path, err)
		}
		manifests = append(manifests, m)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(manifests, func(i, j int) bool {
		return manifests[i].ID < manifests[j].ID
	})
	return manifests, nil
}

func readManifest(path string) (Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, err
	}
	if m.ID == "" || m.Name == "" || m.Version == "" {
		return Manifest{}, fmt.Errorf("id/name/version must be set")
	}
	if len(m.Command) == 0 || m.Command[0] == "" {
		return Manifest{}, fmt.Errorf("command must be set")
	}
	if m.TimeoutMS < 0 || m.MaxRetries < 0 || m.FailureThreshold < 0 || m.CooldownMS < 0 {
		return Manifest{}, fmt.Errorf("timeout/retry/circuit config cannot be negative")
	}
	seen := map[string]bool{}
	for _, dep := range m.Dependencies {
		if dep.ID == "" {
			return Manifest{}, fmt.Errorf("dependency id must be set")
		}
		if dep.ID == m.ID {
			return Manifest{}, fmt.Errorf("self dependency is not allowed")
		}
		if seen[dep.ID] {
			return Manifest{}, fmt.Errorf("duplicate dependency id: %s", dep.ID)
		}
		seen[dep.ID] = true
	}
	return m, nil
}

func Snapshot(root string) (string, error) {
	var entries []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Base(path) != "plugin.json" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		entries = append(entries, fmt.Sprintf("%s|%d|%d", strings.ToLower(rel), info.Size(), info.ModTime().UnixNano()))
		return nil
	})
	if err != nil {
		return "", err
	}

	sort.Strings(entries)
	sum := sha1.Sum([]byte(strings.Join(entries, "\n")))
	return hex.EncodeToString(sum[:]), nil
}
