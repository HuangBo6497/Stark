package loader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotChangesWhenManifestChanges(t *testing.T) {
	root := t.TempDir()
	pDir := filepath.Join(root, "p1")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	path := filepath.Join(pDir, "plugin.json")
	if err := os.WriteFile(path, []byte(`{"id":"p1","name":"P1","version":"1.0.0","command":["echo","ok"]}`), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	s1, err := Snapshot(root)
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}

	if err := os.WriteFile(path, []byte(`{"id":"p1","name":"P1","version":"1.0.1","command":["echo","ok"]}`), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	s2, err := Snapshot(root)
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}

	if s1 == s2 {
		t.Fatalf("expected snapshot to change after manifest update")
	}
}
