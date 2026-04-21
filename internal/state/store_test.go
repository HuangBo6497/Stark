package state

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreEnableDisable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := New(path)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if !s.Enabled("p1") {
		t.Fatalf("expected plugin enabled by default")
	}

	if err := s.SetEnabled("p1", false); err != nil {
		t.Fatalf("SetEnabled(false) error = %v", err)
	}
	if s.Enabled("p1") {
		t.Fatalf("expected plugin disabled")
	}

	s2, err := New(path)
	if err != nil {
		t.Fatalf("reload New() error = %v", err)
	}
	if s2.Enabled("p1") {
		t.Fatalf("expected disabled state persisted")
	}
}

func TestStoreCircuitLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := New(path)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	now := time.Now()
	st, err := s.RecordFailure("p1", 2, 3*time.Second, "boom", now)
	if err != nil {
		t.Fatalf("RecordFailure 1 error = %v", err)
	}
	if st.ConsecutiveFailures != 1 || st.OpenUntilUnixNano != 0 {
		t.Fatalf("unexpected state after first failure: %+v", st)
	}

	st, err = s.RecordFailure("p1", 2, 3*time.Second, "boom2", now)
	if err != nil {
		t.Fatalf("RecordFailure 2 error = %v", err)
	}
	if st.ConsecutiveFailures != 2 || st.OpenUntilUnixNano == 0 {
		t.Fatalf("expected open circuit after threshold, got: %+v", st)
	}

	if err := s.RecordSuccess("p1"); err != nil {
		t.Fatalf("RecordSuccess error = %v", err)
	}
	st = s.Circuit("p1")
	if st.ConsecutiveFailures != 0 || st.OpenUntilUnixNano != 0 {
		t.Fatalf("expected reset state after success, got: %+v", st)
	}
}
