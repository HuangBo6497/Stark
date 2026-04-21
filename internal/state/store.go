package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Store struct {
	path     string
	disabled map[string]bool
	circuit  map[string]CircuitState
	mu       sync.RWMutex
}

type CircuitState struct {
	ConsecutiveFailures int    `json:"consecutive_failures"`
	OpenUntilUnixNano   int64  `json:"open_until_unix_nano,omitempty"`
	LastError           string `json:"last_error,omitempty"`
}

type persisted struct {
	Disabled map[string]bool         `json:"disabled"`
	Circuit  map[string]CircuitState `json:"circuit,omitempty"`
}

func New(path string) (*Store, error) {
	s := &Store{
		path:     path,
		disabled: map[string]bool{},
		circuit:  map[string]CircuitState{},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Enabled(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return !s.disabled[id]
}

func (s *Store) SetEnabled(id string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if enabled {
		delete(s.disabled, id)
	} else {
		s.disabled[id] = true
	}
	return s.saveLocked()
}

func (s *Store) Circuit(id string) CircuitState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.circuit[id]
}

func (s *Store) RecordSuccess(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.circuit, id)
	return s.saveLocked()
}

func (s *Store) RecordFailure(id string, threshold int, cooldown time.Duration, errMsg string, now time.Time) (CircuitState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	st := s.circuit[id]
	st.ConsecutiveFailures++
	st.LastError = errMsg
	if threshold > 0 && st.ConsecutiveFailures >= threshold {
		st.OpenUntilUnixNano = now.Add(cooldown).UnixNano()
	}
	s.circuit[id] = st
	return st, s.saveLocked()
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var p persisted
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if p.Disabled != nil {
		s.disabled = p.Disabled
	}
	if p.Circuit != nil {
		s.circuit = p.Circuit
	}
	return nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	p := persisted{Disabled: s.disabled, Circuit: s.circuit}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, raw, 0o644)
}
