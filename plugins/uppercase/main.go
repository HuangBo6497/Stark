package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type request struct {
	Data map[string]any `json:"data"`
}

type response struct {
	Data  map[string]any `json:"data"`
	Error string         `json:"error,omitempty"`
}

func main() {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		writeErr(fmt.Sprintf("读取输入失败: %v", err))
		return
	}

	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		writeErr(fmt.Sprintf("解析输入失败: %v", err))
		return
	}
	if req.Data == nil {
		req.Data = map[string]any{}
	}

	text, _ := req.Data["text"].(string)
	req.Data["text"] = strings.ToUpper(strings.TrimSpace(text))
	writeOK(req.Data)
}

func writeOK(data map[string]any) {
	_ = json.NewEncoder(os.Stdout).Encode(response{Data: data})
}

func writeErr(msg string) {
	_ = json.NewEncoder(os.Stdout).Encode(response{Error: msg})
}
