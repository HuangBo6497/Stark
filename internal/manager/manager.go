package manager

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"pluginexec/internal/executor"
	"pluginexec/internal/loader"
	"pluginexec/internal/state"
	"pluginexec/internal/version"
)

const hostVersion = "1.0.0"

type PluginStatus string

const (
	StatusEnabled     PluginStatus = "enabled"
	StatusDisabled    PluginStatus = "disabled"
	StatusError       PluginStatus = "error"
	StatusCircuitOpen PluginStatus = "circuit_open"
)

type PluginInfo struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Version          string       `json:"version"`
	Status           PluginStatus `json:"status"`
	LastError        string       `json:"last_error,omitempty"`
	ConsecutiveFails int          `json:"consecutive_fails,omitempty"`
	CircuitOpenUntil string       `json:"circuit_open_until,omitempty"`
}

type PluginResult struct {
	PluginID   string         `json:"plugin_id"`
	Name       string         `json:"name"`
	Version    string         `json:"version"`
	Status     string         `json:"status"`
	Error      string         `json:"error,omitempty"`
	DurationMS int64          `json:"duration_ms"`
	Attempts   int            `json:"attempts,omitempty"`
	Output     map[string]any `json:"output,omitempty"`
}

type RunOptions struct {
	Parallel         bool
	DefaultTimeout   time.Duration
	DefaultRetries   int
	FailureThreshold int
	Cooldown         time.Duration
}

type RunReport struct {
	StartedAt string         `json:"started_at"`
	EndedAt   string         `json:"ended_at"`
	Parallel  bool           `json:"parallel"`
	Input     map[string]any `json:"input"`
	Final     map[string]any `json:"final"`
	Results   []PluginResult `json:"results"`
}

type Manager struct {
	pluginsDir string
	statePath  string

	store *state.Store

	mu        sync.RWMutex
	manifests []loader.Manifest
	byID      map[string]loader.Manifest
	snapshot  string
}

func New(pluginsDir, statePath string) (*Manager, error) {
	st, err := state.New(statePath)
	if err != nil {
		return nil, err
	}

	m := &Manager{
		pluginsDir: pluginsDir,
		statePath:  statePath,
		store:      st,
		byID:       map[string]loader.Manifest{},
	}
	if err := m.Reload(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) Reload() error {
	manifests, err := loader.LoadManifests(m.pluginsDir)
	if err != nil {
		return err
	}

	byID := make(map[string]loader.Manifest, len(manifests))
	for _, item := range manifests {
		if _, exists := byID[item.ID]; exists {
			return fmt.Errorf("duplicate plugin id: %s", item.ID)
		}
		byID[item.ID] = item
	}

	snapshot, err := loader.Snapshot(m.pluginsDir)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.manifests = manifests
	m.byID = byID
	m.snapshot = snapshot
	return nil
}

func (m *Manager) ReloadIfChanged() (bool, error) {
	latest, err := loader.Snapshot(m.pluginsDir)
	if err != nil {
		return false, err
	}

	m.mu.RLock()
	current := m.snapshot
	m.mu.RUnlock()
	if latest == current {
		return false, nil
	}

	if err := m.Reload(); err != nil {
		return false, err
	}
	return true, nil
}

func (m *Manager) List() []PluginInfo {
	_, _ = m.ReloadIfChanged()

	m.mu.RLock()
	manifests := append([]loader.Manifest(nil), m.manifests...)
	m.mu.RUnlock()

	now := time.Now()
	out := make([]PluginInfo, 0, len(manifests))
	for _, manifest := range manifests {
		st := m.store.Circuit(manifest.ID)
		status := StatusEnabled
		if !m.store.Enabled(manifest.ID) {
			status = StatusDisabled
		} else if st.OpenUntilUnixNano > now.UnixNano() {
			status = StatusCircuitOpen
		} else if st.LastError != "" {
			status = StatusError
		}

		info := PluginInfo{
			ID:               manifest.ID,
			Name:             manifest.Name,
			Version:          manifest.Version,
			Status:           status,
			LastError:        st.LastError,
			ConsecutiveFails: st.ConsecutiveFailures,
		}
		if st.OpenUntilUnixNano > 0 {
			info.CircuitOpenUntil = time.Unix(0, st.OpenUntilUnixNano).Format(time.RFC3339)
		}
		out = append(out, info)
	}
	return out
}

func (m *Manager) Enable(id string) error {
	_, _ = m.ReloadIfChanged()
	m.mu.RLock()
	_, ok := m.byID[id]
	m.mu.RUnlock()
	if !ok {
		return errors.New("plugin not found: " + id)
	}
	return m.store.SetEnabled(id, true)
}

func (m *Manager) Disable(id string) error {
	_, _ = m.ReloadIfChanged()
	m.mu.RLock()
	_, ok := m.byID[id]
	m.mu.RUnlock()
	if !ok {
		return errors.New("plugin not found: " + id)
	}
	return m.store.SetEnabled(id, false)
}

func (m *Manager) Run(ctx context.Context, input map[string]any, opts RunOptions) RunReport {
	_, _ = m.ReloadIfChanged()
	start := time.Now()

	opts = normalizeOptions(opts)
	plan, blocked := m.buildPlan()

	results := make([]PluginResult, 0, len(plan)+len(blocked))
	results = append(results, blocked...)

	var final map[string]any
	if opts.Parallel {
		final, results = m.runParallel(ctx, input, plan, opts, results)
	} else {
		final, results = m.runSequential(ctx, input, plan, opts, results)
	}

	return RunReport{
		StartedAt: start.Format(time.RFC3339Nano),
		EndedAt:   time.Now().Format(time.RFC3339Nano),
		Parallel:  opts.Parallel,
		Input:     cloneMap(input),
		Final:     final,
		Results:   results,
	}
}

func (m *Manager) runSequential(ctx context.Context, input map[string]any, plan []loader.Manifest, opts RunOptions, results []PluginResult) (map[string]any, []PluginResult) {
	current := cloneMap(input)
	execStatus := map[string]bool{}

	for _, manifest := range plan {
		if blocked, reason := blockedByDependency(manifest, execStatus); blocked {
			results = append(results, PluginResult{
				PluginID: manifest.ID,
				Name:     manifest.Name,
				Version:  manifest.Version,
				Status:   "skipped",
				Error:    reason,
			})
			continue
		}

		start := time.Now()
		out, attempts, err := m.executeOne(ctx, manifest, current, opts)
		r := PluginResult{
			PluginID:   manifest.ID,
			Name:       manifest.Name,
			Version:    manifest.Version,
			DurationMS: time.Since(start).Milliseconds(),
			Attempts:   attempts,
		}
		if err != nil {
			r.Status = "error"
			r.Error = err.Error()
			execStatus[manifest.ID] = false
		} else {
			r.Status = "ok"
			r.Output = out
			current = out
			execStatus[manifest.ID] = true
		}
		results = append(results, r)
	}
	return current, results
}

func (m *Manager) runParallel(ctx context.Context, input map[string]any, plan []loader.Manifest, opts RunOptions, results []PluginResult) (map[string]any, []PluginResult) {
	type item struct {
		r PluginResult
	}

	ch := make(chan item, len(plan))
	var wg sync.WaitGroup
	for _, manifest := range plan {
		manifest := manifest
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			out, attempts, err := m.executeOne(ctx, manifest, cloneMap(input), opts)
			r := PluginResult{
				PluginID:   manifest.ID,
				Name:       manifest.Name,
				Version:    manifest.Version,
				DurationMS: time.Since(start).Milliseconds(),
				Attempts:   attempts,
			}
			if err != nil {
				r.Status = "error"
				r.Error = err.Error()
			} else {
				r.Status = "ok"
				r.Output = out
			}
			ch <- item{r: r}
		}()
	}

	wg.Wait()
	close(ch)

	merged := map[string]any{}
	for it := range ch {
		results = append(results, it.r)
		if it.r.Status == "ok" {
			merged[it.r.PluginID] = it.r.Output
		}
	}

	final := cloneMap(input)
	final["_plugin_results"] = merged
	return final, results
}

func (m *Manager) executeOne(ctx context.Context, manifest loader.Manifest, current map[string]any, opts RunOptions) (map[string]any, int, error) {
	circuit := m.store.Circuit(manifest.ID)
	now := time.Now()
	if circuit.OpenUntilUnixNano > now.UnixNano() {
		return nil, 0, fmt.Errorf("circuit open until %s, last_error=%s",
			time.Unix(0, circuit.OpenUntilUnixNano).Format(time.RFC3339), circuit.LastError)
	}

	timeout := pluginTimeout(manifest, opts.DefaultTimeout)
	maxRetries := pluginRetries(manifest, opts.DefaultRetries)
	threshold := pluginThreshold(manifest, opts.FailureThreshold)
	cooldown := pluginCooldown(manifest, opts.Cooldown)

	var lastErr error
	attempts := 0
	for i := 0; i <= maxRetries; i++ {
		attempts++
		runCtx, cancel := context.WithTimeout(ctx, timeout)
		out, err := executor.RunProcess(runCtx, manifest, current)
		cancel()
		if err == nil {
			_ = m.store.RecordSuccess(manifest.ID)
			return out, attempts, nil
		}
		lastErr = err
		if i < maxRetries {
			time.Sleep(time.Duration(i+1) * 100 * time.Millisecond)
		}
	}

	_, _ = m.store.RecordFailure(manifest.ID, threshold, cooldown, lastErr.Error(), now)
	return nil, attempts, lastErr
}

func (m *Manager) buildPlan() ([]loader.Manifest, []PluginResult) {
	m.mu.RLock()
	manifests := append([]loader.Manifest(nil), m.manifests...)
	all := make(map[string]loader.Manifest, len(m.byID))
	for k, v := range m.byID {
		all[k] = v
	}
	m.mu.RUnlock()

	enabled := map[string]loader.Manifest{}
	for _, plugin := range manifests {
		if m.store.Enabled(plugin.ID) {
			enabled[plugin.ID] = plugin
		}
	}

	var blocked []PluginResult
	usable := map[string]loader.Manifest{}
	for id, plugin := range enabled {
		if plugin.MinHostVersion != "" {
			ok, err := version.Satisfies(hostVersion, ">="+plugin.MinHostVersion)
			if err != nil || !ok {
				blocked = append(blocked, PluginResult{
					PluginID: id,
					Name:     plugin.Name,
					Version:  plugin.Version,
					Status:   "skipped",
					Error:    fmt.Sprintf("host version %s does not satisfy min_host_version %s", hostVersion, plugin.MinHostVersion),
				})
				continue
			}
		}

		depOK, depErr := m.validateDeps(plugin, enabled, all)
		if !depOK {
			blocked = append(blocked, PluginResult{
				PluginID: id,
				Name:     plugin.Name,
				Version:  plugin.Version,
				Status:   "skipped",
				Error:    depErr,
			})
			continue
		}
		usable[id] = plugin
	}

	ordered, cycleErr := topoSort(usable)
	if cycleErr != nil {
		for _, plugin := range usable {
			blocked = append(blocked, PluginResult{
				PluginID: plugin.ID,
				Name:     plugin.Name,
				Version:  plugin.Version,
				Status:   "skipped",
				Error:    cycleErr.Error(),
			})
		}
		return nil, blocked
	}
	return ordered, blocked
}

func (m *Manager) validateDeps(manifest loader.Manifest, enabled map[string]loader.Manifest, all map[string]loader.Manifest) (bool, string) {
	for _, dep := range manifest.Dependencies {
		depManifest, exists := all[dep.ID]
		if !exists {
			return false, "dependency not found: " + dep.ID
		}
		if _, depEnabled := enabled[dep.ID]; !depEnabled {
			return false, "dependency disabled: " + dep.ID
		}
		if dep.Version != "" {
			ok, err := version.Satisfies(depManifest.Version, dep.Version)
			if err != nil {
				return false, "invalid dependency constraint: " + dep.Version
			}
			if !ok {
				return false, fmt.Sprintf("dependency version mismatch: %s=%s, need %s", dep.ID, depManifest.Version, dep.Version)
			}
		}
	}
	return true, ""
}

func blockedByDependency(manifest loader.Manifest, execStatus map[string]bool) (bool, string) {
	for _, dep := range manifest.Dependencies {
		if ok, seen := execStatus[dep.ID]; seen && !ok {
			return true, "dependency execution failed: " + dep.ID
		}
	}
	return false, ""
}

func topoSort(usable map[string]loader.Manifest) ([]loader.Manifest, error) {
	inDeg := map[string]int{}
	next := map[string][]string{}
	for id := range usable {
		inDeg[id] = 0
	}

	for id, plugin := range usable {
		for _, dep := range plugin.Dependencies {
			if _, exists := usable[dep.ID]; !exists {
				continue
			}
			inDeg[id]++
			next[dep.ID] = append(next[dep.ID], id)
		}
	}

	queue := make([]string, 0, len(usable))
	for id, d := range inDeg {
		if d == 0 {
			queue = append(queue, id)
		}
	}
	sort.Strings(queue)

	var ordered []loader.Manifest
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		ordered = append(ordered, usable[id])
		children := next[id]
		sort.Strings(children)
		for _, c := range children {
			inDeg[c]--
			if inDeg[c] == 0 {
				queue = append(queue, c)
				sort.Strings(queue)
			}
		}
	}

	if len(ordered) != len(usable) {
		return nil, errors.New("cyclic dependency detected")
	}
	return ordered, nil
}

func normalizeOptions(opts RunOptions) RunOptions {
	if opts.DefaultTimeout <= 0 {
		opts.DefaultTimeout = 3 * time.Second
	}
	if opts.DefaultRetries < 0 {
		opts.DefaultRetries = 0
	}
	if opts.FailureThreshold <= 0 {
		opts.FailureThreshold = 3
	}
	if opts.Cooldown <= 0 {
		opts.Cooldown = 10 * time.Second
	}
	return opts
}

func pluginTimeout(manifest loader.Manifest, fallback time.Duration) time.Duration {
	if manifest.TimeoutMS > 0 {
		return time.Duration(manifest.TimeoutMS) * time.Millisecond
	}
	return fallback
}

func pluginRetries(manifest loader.Manifest, fallback int) int {
	if manifest.MaxRetries > 0 {
		return manifest.MaxRetries
	}
	return fallback
}

func pluginThreshold(manifest loader.Manifest, fallback int) int {
	if manifest.FailureThreshold > 0 {
		return manifest.FailureThreshold
	}
	return fallback
}

func pluginCooldown(manifest loader.Manifest, fallback time.Duration) time.Duration {
	if manifest.CooldownMS > 0 {
		return time.Duration(manifest.CooldownMS) * time.Millisecond
	}
	return fallback
}

func cloneMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch vv := v.(type) {
	case map[string]any:
		return cloneMap(vv)
	case []any:
		dst := make([]any, len(vv))
		for i := range vv {
			dst[i] = cloneValue(vv[i])
		}
		return dst
	default:
		return vv
	}
}
