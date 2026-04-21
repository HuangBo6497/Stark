package main

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"

	"pluginexec/internal/manager"
)

func renderPrettyRunReport(w io.Writer, report manager.RunReport) error {
	successCount := 0
	errorCount := 0
	skippedCount := 0
	for _, r := range report.Results {
		switch r.Status {
		case "ok":
			successCount++
		case "error":
			errorCount++
		case "skipped":
			skippedCount++
		}
	}

	mode := "sequential"
	baselineNote := "baseline follows previous successful plugin output"
	if report.Parallel {
		mode = "parallel"
		baselineNote = "baseline is input for every plugin"
	}

	if _, err := fmt.Fprintf(w,
		"=== Run Summary ===\nstarted_at: %s\nended_at:   %s\nmode: %s (%s)\nplugins: total=%d, ok=%d, error=%d, skipped=%d\n\n",
		report.StartedAt, report.EndedAt, mode, baselineNote, len(report.Results), successCount, errorCount, skippedCount,
	); err != nil {
		return err
	}

	if _, err := fmt.Fprintln(w, "=== Final Output ==="); err != nil {
		return err
	}
	if err := writeIndentedJSON(w, report.Final); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}

	if _, err := fmt.Fprintln(w, "=== Plugin Segments ==="); err != nil {
		return err
	}

	baseline := cloneMapLocal(report.Input)
	for i, r := range report.Results {
		if _, err := fmt.Fprintf(w, "\n[%d] %s / %s / %s\n", i+1, r.PluginID, r.Name, r.Version); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "status: %s | duration_ms: %d | attempts: %d\n", r.Status, r.DurationMS, r.Attempts); err != nil {
			return err
		}

		if r.Status != "ok" || r.Output == nil {
			if r.Error != "" {
				if _, err := fmt.Fprintf(w, "error: %s\n", r.Error); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintln(w, "field_changes: N/A (no output)"); err != nil {
				return err
			}
			continue
		}

		var cmpBase map[string]any
		if report.Parallel {
			cmpBase = report.Input
		} else {
			cmpBase = baseline
		}

		added, changed := summarizeTopLevelDiff(cmpBase, r.Output)
		if len(added) == 0 && len(changed) == 0 {
			if _, err := fmt.Fprintln(w, "field_changes: 无字段变更"); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintln(w, "field_changes:"); err != nil {
				return err
			}
			if len(added) > 0 {
				if _, err := fmt.Fprintf(w, "  added: %s\n", strings.Join(added, ", ")); err != nil {
					return err
				}
			}
			for _, line := range changed {
				if _, err := fmt.Fprintf(w, "  changed: %s\n", line); err != nil {
					return err
				}
			}
		}

		if !report.Parallel {
			baseline = cloneMapLocal(r.Output)
		}
	}

	return nil
}

func summarizeTopLevelDiff(before, after map[string]any) ([]string, []string) {
	added := make([]string, 0)
	changed := make([]string, 0)

	keys := make([]string, 0, len(after))
	for k := range after {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, key := range keys {
		afterVal := after[key]
		beforeVal, exists := before[key]
		if !exists {
			added = append(added, fmt.Sprintf("%s=%s", key, valueString(afterVal)))
			continue
		}
		if !reflect.DeepEqual(beforeVal, afterVal) {
			changed = append(changed, fmt.Sprintf("%s: %s -> %s", key, valueString(beforeVal), valueString(afterVal)))
		}
	}
	return added, changed
}

func valueString(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(raw)
}

func writeIndentedJSON(w io.Writer, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(raw))
	return err
}

func cloneMapLocal(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = cloneValueLocal(v)
	}
	return out
}

func cloneValueLocal(v any) any {
	switch vv := v.(type) {
	case map[string]any:
		return cloneMapLocal(vv)
	case []any:
		dst := make([]any, len(vv))
		for i := range vv {
			dst[i] = cloneValueLocal(vv[i])
		}
		return dst
	default:
		return vv
	}
}
