package manager

import (
	"os"
	"path/filepath"
	"testing"

	"pluginexec/internal/loader"
)

func TestTopoSort(t *testing.T) {
	usable := map[string]loader.Manifest{
		"uppercase": {ID: "uppercase"},
		"enrich": {
			ID: "enrich",
			Dependencies: []loader.Dependency{
				{ID: "uppercase"},
			},
		},
	}

	ordered, err := topoSort(usable)
	if err != nil {
		t.Fatalf("topoSort() error = %v", err)
	}
	if len(ordered) != 2 {
		t.Fatalf("expected 2 plugins, got %d", len(ordered))
	}
	if ordered[0].ID != "uppercase" || ordered[1].ID != "enrich" {
		t.Fatalf("unexpected order: %#v", ordered)
	}
}

func TestTopoSortCycle(t *testing.T) {
	usable := map[string]loader.Manifest{
		"a": {ID: "a", Dependencies: []loader.Dependency{{ID: "b"}}},
		"b": {ID: "b", Dependencies: []loader.Dependency{{ID: "a"}}},
	}

	_, err := topoSort(usable)
	if err == nil {
		t.Fatalf("expected cycle error, got nil")
	}
}

func TestReloadIfChanged(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, ".state.json")

	p1 := filepath.Join(root, "p1")
	if err := os.MkdirAll(p1, 0o755); err != nil {
		t.Fatalf("MkdirAll() error=%v", err)
	}
	if err := os.WriteFile(filepath.Join(p1, "plugin.json"), []byte(`{"id":"p1","name":"P1","version":"1.0.0","command":["echo","ok"]}`), 0o644); err != nil {
		t.Fatalf("WriteFile() error=%v", err)
	}

	m, err := New(root, state)
	if err != nil {
		t.Fatalf("New() error=%v", err)
	}

	changed, err := m.ReloadIfChanged()
	if err != nil {
		t.Fatalf("ReloadIfChanged() error=%v", err)
	}
	if changed {
		t.Fatalf("unexpected change right after initialization")
	}

	p2 := filepath.Join(root, "p2")
	if err := os.MkdirAll(p2, 0o755); err != nil {
		t.Fatalf("MkdirAll() error=%v", err)
	}
	if err := os.WriteFile(filepath.Join(p2, "plugin.json"), []byte(`{"id":"p2","name":"P2","version":"1.0.0","command":["echo","ok"]}`), 0o644); err != nil {
		t.Fatalf("WriteFile() error=%v", err)
	}

	changed, err = m.ReloadIfChanged()
	if err != nil {
		t.Fatalf("ReloadIfChanged() error=%v", err)
	}
	if !changed {
		t.Fatalf("expected change after adding new plugin")
	}

	if len(m.List()) != 2 {
		t.Fatalf("expected 2 plugins after reload")
	}
}
