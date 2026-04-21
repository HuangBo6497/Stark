package main

import (
	"bytes"
	"strings"
	"testing"

	"pluginexec/internal/manager"
)

func TestRenderPrettyRunReportSequential(t *testing.T) {
	report := manager.RunReport{
		StartedAt: "2026-04-21T10:00:00+08:00",
		EndedAt:   "2026-04-21T10:00:01+08:00",
		Parallel:  false,
		Input:     map[string]any{"text": "hello"},
		Final: map[string]any{
			"text":       "HELLO",
			"handled_by": "enrich@1.0.0",
		},
		Results: []manager.PluginResult{
			{
				PluginID:   "companion_affect",
				Name:       "CompanionAffect",
				Version:    "1.0.0",
				Status:     "ok",
				DurationMS: 10,
				Attempts:   1,
				Output: map[string]any{
					"text":   "hello",
					"affect": map[string]any{"emotion_label": "neutral"},
				},
			},
			{
				PluginID:   "uppercase",
				Name:       "Uppercase",
				Version:    "1.0.0",
				Status:     "ok",
				DurationMS: 11,
				Attempts:   1,
				Output: map[string]any{
					"text":   "HELLO",
					"affect": map[string]any{"emotion_label": "neutral"},
				},
			},
			{
				PluginID:   "enrich",
				Name:       "Enrich",
				Version:    "1.0.0",
				Status:     "ok",
				DurationMS: 12,
				Attempts:   1,
				Output: map[string]any{
					"text":       "HELLO",
					"affect":     map[string]any{"emotion_label": "neutral"},
					"handled_by": "enrich@1.0.0",
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := renderPrettyRunReport(&buf, report); err != nil {
		t.Fatalf("renderPrettyRunReport() error = %v", err)
	}
	out := buf.String()

	mustContain(t, out, "mode: sequential")
	mustContain(t, out, "[1] companion_affect / CompanionAffect / 1.0.0")
	mustContain(t, out, "added: affect={\"emotion_label\":\"neutral\"}")
	mustContain(t, out, "changed: text: \"hello\" -> \"HELLO\"")
	mustContain(t, out, "added: handled_by=\"enrich@1.0.0\"")
}

func TestRenderPrettyRunReportParallelBaseline(t *testing.T) {
	report := manager.RunReport{
		StartedAt: "2026-04-21T10:00:00+08:00",
		EndedAt:   "2026-04-21T10:00:01+08:00",
		Parallel:  true,
		Input:     map[string]any{"text": "hello"},
		Final:     map[string]any{"text": "hello"},
		Results: []manager.PluginResult{
			{
				PluginID:   "p1",
				Name:       "P1",
				Version:    "1.0.0",
				Status:     "ok",
				DurationMS: 10,
				Attempts:   1,
				Output: map[string]any{
					"text":   "HELLO",
					"affect": map[string]any{"emotion_label": "neutral"},
				},
			},
			{
				PluginID:   "p2",
				Name:       "P2",
				Version:    "1.0.0",
				Status:     "ok",
				DurationMS: 10,
				Attempts:   1,
				Output: map[string]any{
					"text": "hello",
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := renderPrettyRunReport(&buf, report); err != nil {
		t.Fatalf("renderPrettyRunReport() error = %v", err)
	}
	out := buf.String()
	mustContain(t, out, "mode: parallel")
	mustContain(t, out, "added: affect={\"emotion_label\":\"neutral\"}")
	mustContain(t, out, "field_changes: 无字段变更")
}

func TestRenderPrettyRunReportErrorAndNoChange(t *testing.T) {
	report := manager.RunReport{
		StartedAt: "2026-04-21T10:00:00+08:00",
		EndedAt:   "2026-04-21T10:00:01+08:00",
		Parallel:  false,
		Input:     map[string]any{"text": "hello"},
		Final:     map[string]any{"text": "hello"},
		Results: []manager.PluginResult{
			{
				PluginID:   "failed",
				Name:       "Failed",
				Version:    "1.0.0",
				Status:     "error",
				DurationMS: 9,
				Attempts:   1,
				Error:      "boom",
			},
			{
				PluginID:   "same",
				Name:       "Same",
				Version:    "1.0.0",
				Status:     "ok",
				DurationMS: 9,
				Attempts:   1,
				Output:     map[string]any{"text": "hello"},
			},
		},
	}

	var buf bytes.Buffer
	if err := renderPrettyRunReport(&buf, report); err != nil {
		t.Fatalf("renderPrettyRunReport() error = %v", err)
	}
	out := buf.String()
	mustContain(t, out, "error: boom")
	mustContain(t, out, "field_changes: N/A (no output)")
	mustContain(t, out, "field_changes: 无字段变更")
}

func mustContain(t *testing.T, out, sub string) {
	t.Helper()
	if !strings.Contains(out, sub) {
		t.Fatalf("expected output to contain %q, got:\n%s", sub, out)
	}
}
