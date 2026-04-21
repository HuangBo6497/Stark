package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"

	"pluginexec/internal/loader"
)

type request struct {
	Data map[string]any `json:"data"`
}

type response struct {
	Data  map[string]any `json:"data"`
	Error string         `json:"error,omitempty"`
}

func RunProcess(ctx context.Context, manifest loader.Manifest, input map[string]any) (map[string]any, error) {
	reqBytes, err := json.Marshal(request{Data: input})
	if err != nil {
		return nil, fmt.Errorf("序列化输入失败: %w", err)
	}

	cmd := exec.CommandContext(ctx, manifest.Command[0], manifest.Command[1:]...)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Stdin = bytes.NewReader(reqBytes)

	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("plugin timeout after %s, stderr=%s", ctx.Err(), stderr.String())
		}
		return nil, fmt.Errorf("命令执行失败: %w, stderr=%s", err, stderr.String())
	}

	if stdout.Len() == 0 {
		return nil, errors.New("插件未输出结果")
	}

	var resp response
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("解析插件输出失败: %w, raw=%s", err, stdout.String())
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	if resp.Data == nil {
		resp.Data = map[string]any{}
	}
	return resp.Data, nil
}
