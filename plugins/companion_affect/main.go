package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type request struct {
	Data map[string]any `json:"data"`
}

type response struct {
	Data  map[string]any `json:"data"`
	Error string         `json:"error,omitempty"`
}

type affectResult struct {
	EmotionLabel   string `json:"emotion_label"`
	EmotionScore   int    `json:"emotion_score"`
	GestureHint    string `json:"gesture_hint"`
	FacialHint     string `json:"facial_hint"`
	ToneHint       string `json:"tone_hint"`
	ReplyStyleHint string `json:"reply_style_hint"`
}

func main() {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		writeErr(fmt.Sprintf("read stdin failed: %v", err))
		return
	}

	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		writeErr(fmt.Sprintf("decode request failed: %v", err))
		return
	}
	if req.Data == nil {
		req.Data = map[string]any{}
	}

	text, _ := req.Data["text"].(string)
	affect := inferAffect(text)

	req.Data["affect"] = affect
	req.Data["companion_runtime"] = map[string]any{
		"plugin":       "companion_affect@1.0.0",
		"processed_at": time.Now().Format(time.RFC3339),
	}

	writeOK(req.Data)
}

func inferAffect(text string) affectResult {
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" {
		return affectResult{
			EmotionLabel:   "neutral",
			EmotionScore:   50,
			GestureHint:    "轻微点头",
			FacialHint:     "自然表情",
			ToneHint:       "平稳、温和",
			ReplyStyleHint: "先确认用户需求，再给出简短回应",
		}
	}

	if hitAny(t, "难过", "伤心", "崩溃", "孤独", "压力", "烦", "累", "抑郁", "不开心") {
		return affectResult{
			EmotionLabel:   "sad_or_stressed",
			EmotionScore:   80,
			GestureHint:    "慢速点头，身体前倾",
			FacialHint:     "眉头轻皱，眼神专注",
			ToneHint:       "低语速、低音量、安抚感",
			ReplyStyleHint: "先共情，再给陪伴式引导，避免说教",
		}
	}
	if hitAny(t, "开心", "高兴", "太棒了", "兴奋", "喜欢", "爱你", "哈哈") {
		return affectResult{
			EmotionLabel:   "happy",
			EmotionScore:   85,
			GestureHint:    "自然微笑，轻幅挥手",
			FacialHint:     "嘴角上扬，眼神明亮",
			ToneHint:       "语速略快、音调上扬",
			ReplyStyleHint: "积极回应，可加入轻量庆祝语气",
		}
	}
	if hitAny(t, "生气", "愤怒", "烦死了", "讨厌", "受不了") {
		return affectResult{
			EmotionLabel:   "angry",
			EmotionScore:   78,
			GestureHint:    "稳定姿态，避免大动作",
			FacialHint:     "表情克制，避免夸张笑容",
			ToneHint:       "低刺激、短句、稳定节奏",
			ReplyStyleHint: "先接住情绪，再聚焦问题拆解",
		}
	}

	return affectResult{
		EmotionLabel:   "neutral",
		EmotionScore:   60,
		GestureHint:    "自然站姿，轻微手势",
		FacialHint:     "放松、友好",
		ToneHint:       "清晰、自然",
		ReplyStyleHint: "信息型回应，保持温度",
	}
}

func hitAny(text string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func writeOK(data map[string]any) {
	_ = json.NewEncoder(os.Stdout).Encode(response{Data: data})
}

func writeErr(msg string) {
	_ = json.NewEncoder(os.Stdout).Encode(response{Error: msg})
}
