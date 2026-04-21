package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"pluginexec/internal/manager"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "list":
		exitIfErr(listCmd(os.Args[2:]))
	case "enable":
		exitIfErr(toggleCmd(os.Args[2:], true))
	case "disable":
		exitIfErr(toggleCmd(os.Args[2:], false))
	case "run":
		exitIfErr(runCmd(os.Args[2:]))
	case "watch":
		exitIfErr(watchCmd(os.Args[2:]))
	default:
		printUsage()
		os.Exit(1)
	}
}

func listCmd(args []string) error {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	pluginsDir := fs.String("plugins", "plugins", "plugins directory")
	stateFile := fs.String("state", "plugins/.state.json", "state file path")
	fs.Parse(args)

	mgr, err := buildManager(*pluginsDir, *stateFile)
	if err != nil {
		return err
	}
	return printJSON(mgr.List())
}

func toggleCmd(args []string, enabled bool) error {
	fs := flag.NewFlagSet("toggle", flag.ExitOnError)
	pluginsDir := fs.String("plugins", "plugins", "plugins directory")
	stateFile := fs.String("state", "plugins/.state.json", "state file path")
	fs.Parse(args)

	if fs.NArg() != 1 {
		return errors.New("plugin id is required, e.g. plugin-host enable uppercase")
	}
	id := fs.Arg(0)

	mgr, err := buildManager(*pluginsDir, *stateFile)
	if err != nil {
		return err
	}
	if enabled {
		err = mgr.Enable(id)
	} else {
		err = mgr.Disable(id)
	}
	if err != nil {
		return err
	}
	return printJSON(map[string]any{"plugin_id": id, "enabled": enabled, "ok": true})
}

func runCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	pluginsDir := fs.String("plugins", "plugins", "plugins directory")
	stateFile := fs.String("state", "plugins/.state.json", "state file path")
	dataJSON := fs.String("data", `{"text":" hello plugin system "}`, "input JSON string")
	dataFile := fs.String("data-file", "", "input JSON file")
	parallel := fs.Bool("parallel", false, "parallel mode")
	pretty := fs.Bool("pretty", false, "pretty segmented output for humans")
	timeoutMS := fs.Int("timeout-ms", 3000, "default plugin timeout in ms")
	retries := fs.Int("retries", 0, "default retries per plugin")
	failureThreshold := fs.Int("failure-threshold", 3, "consecutive failures before opening circuit")
	cooldownMS := fs.Int("cooldown-ms", 10000, "circuit cooldown duration in ms")
	fs.Parse(args)

	input, err := loadInput(*dataJSON, *dataFile)
	if err != nil {
		return err
	}

	mgr, err := buildManager(*pluginsDir, *stateFile)
	if err != nil {
		return err
	}

	report := mgr.Run(context.Background(), input, manager.RunOptions{
		Parallel:         *parallel,
		DefaultTimeout:   time.Duration(*timeoutMS) * time.Millisecond,
		DefaultRetries:   *retries,
		FailureThreshold: *failureThreshold,
		Cooldown:         time.Duration(*cooldownMS) * time.Millisecond,
	})
	if *pretty {
		if err := renderPrettyRunReport(os.Stdout, report); err == nil {
			return nil
		}
	}
	return printJSON(report)
}

func watchCmd(args []string) error {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	pluginsDir := fs.String("plugins", "plugins", "plugins directory")
	stateFile := fs.String("state", "plugins/.state.json", "state file path")
	intervalMS := fs.Int("interval-ms", 1500, "polling interval in ms")
	fs.Parse(args)

	mgr, err := buildManager(*pluginsDir, *stateFile)
	if err != nil {
		return err
	}

	_ = printJSON(map[string]any{
		"watching":     true,
		"started_at":   time.Now().Format(time.RFC3339),
		"plugins_dir":  *pluginsDir,
		"polling_ms":   *intervalMS,
		"hint":         "edit plugin.json files or add/remove plugin folders, press Ctrl+C to stop",
		"current_list": mgr.List(),
	})

	ticker := time.NewTicker(time.Duration(*intervalMS) * time.Millisecond)
	defer ticker.Stop()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	for {
		select {
		case <-ticker.C:
			changed, err := mgr.ReloadIfChanged()
			if err != nil {
				_ = printJSON(map[string]any{"type": "reload_error", "at": time.Now().Format(time.RFC3339), "error": err.Error()})
				continue
			}
			if changed {
				_ = printJSON(map[string]any{"type": "reloaded", "at": time.Now().Format(time.RFC3339), "plugins": mgr.List()})
			}
		case <-sigCh:
			_ = printJSON(map[string]any{"watching": false, "stopped_at": time.Now().Format(time.RFC3339)})
			return nil
		}
	}
}

func buildManager(pluginsDir, stateFile string) (*manager.Manager, error) {
	absPlugins, err := filepath.Abs(pluginsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve plugins dir: %w", err)
	}
	absState, err := filepath.Abs(stateFile)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve state file: %w", err)
	}
	return manager.New(absPlugins, absState)
}

func loadInput(raw, file string) (map[string]any, error) {
	var data []byte
	var err error
	if file != "" {
		data, err = os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("failed to read input file: %w", err)
		}
	} else {
		data = []byte(raw)
	}

	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("invalid input JSON: %w", err)
	}
	return out, nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func printUsage() {
	fmt.Print(`Plugin-based Execution System (Go)

Usage:
  plugin-host list [--plugins plugins --state plugins/.state.json]
  plugin-host enable <plugin_id> [--plugins plugins --state plugins/.state.json]
  plugin-host disable <plugin_id> [--plugins plugins --state plugins/.state.json]
  plugin-host run [--data '{"text":"hi"}' | --data-file input.json] [--parallel]
                  [--pretty] [--timeout-ms 3000] [--retries 0] [--failure-threshold 3] [--cooldown-ms 10000]
  plugin-host watch [--plugins plugins --state plugins/.state.json] [--interval-ms 1500]
`)
}

func exitIfErr(err error) {
	if err == nil {
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
