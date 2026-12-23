package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func float32Ptr(v float32) *float32 { return &v }
func intPtr(v int) *int             { return &v }

func TestBuildModelOptions(t *testing.T) {
	tool, err := newCharCountTool()
	if err != nil {
		t.Fatalf("newCharCountTool() error = %v", err)
	}
	info, err := tool.Info(context.Background())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	settings := modelSettings{
		Temperature: float32Ptr(0.2),
		MaxTokens:   intPtr(128),
		TopP:        float32Ptr(0.9),
		Stop:        []string{"\n\n", "结束"},
		ToolChoice:  "forced",
		ExtraFields: map[string]any{"custom_flag": "demo"},
	}
	opts, effective, err := buildModelOptions(settings, []*schema.ToolInfo{info})
	if err != nil {
		t.Fatalf("buildModelOptions() error = %v", err)
	}

	common := model.GetCommonOptions(&model.Options{
		Temperature: float32Ptr(defaultTemperature),
		MaxTokens:   intPtr(defaultMaxTokens),
		TopP:        float32Ptr(defaultTopP),
	}, opts...)
	if common.Temperature == nil || *common.Temperature != 0.2 {
		t.Errorf("Temperature = %v, want 0.2", common.Temperature)
	}
	if common.MaxTokens == nil || *common.MaxTokens != 128 {
		t.Errorf("MaxTokens = %v, want 128", common.MaxTokens)
	}
	if common.TopP == nil || *common.TopP != 0.9 {
		t.Errorf("TopP = %v, want 0.9", common.TopP)
	}
	if len(common.Stop) != 2 || common.Stop[0] != "\n\n" || common.Stop[1] != "结束" {
		t.Errorf("Stop = %+v, want two stop sequences", common.Stop)
	}
	if len(common.Tools) != 1 || common.Tools[0].Name != "char_count" {
		t.Errorf("Tools = %+v, want char_count", common.Tools)
	}
	if common.ToolChoice == nil || *common.ToolChoice != schema.ToolChoiceForced {
		t.Errorf("ToolChoice = %v, want forced", common.ToolChoice)
	}

	if effective.Temperature == nil || *effective.Temperature != 0.2 {
		t.Errorf("effective.Temperature = %v, want 0.2", effective.Temperature)
	}
	if effective.MaxTokens == nil || *effective.MaxTokens != 128 {
		t.Errorf("effective.MaxTokens = %v, want 128", effective.MaxTokens)
	}
	if effective.TopP == nil || *effective.TopP != 0.9 {
		t.Errorf("effective.TopP = %v, want 0.9", effective.TopP)
	}
	if effective.ToolChoice != "forced" {
		t.Errorf("effective.ToolChoice = %q, want forced", effective.ToolChoice)
	}
	if len(effective.Tools) != 1 || effective.Tools[0] != "char_count" {
		t.Errorf("effective.Tools = %+v, want char_count", effective.Tools)
	}
	if effective.ExtraFields["custom_flag"] != "demo" {
		t.Errorf("effective.ExtraFields = %+v, want custom_flag=demo", effective.ExtraFields)
	}
}

func TestBuildModelOptionsDefaultsAndValidation(t *testing.T) {
	tool, err := newCharCountTool()
	if err != nil {
		t.Fatalf("newCharCountTool() error = %v", err)
	}
	info, err := tool.Info(context.Background())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	opts, effective, err := buildModelOptions(modelSettings{}, []*schema.ToolInfo{info})
	if err != nil {
		t.Fatalf("buildModelOptions() error = %v", err)
	}
	common := model.GetCommonOptions(nil, opts...)
	if common.ToolChoice == nil || *common.ToolChoice != schema.ToolChoiceAllowed {
		t.Errorf("default ToolChoice = %v, want allowed", common.ToolChoice)
	}
	if len(common.Tools) != 1 {
		t.Errorf("default Tools = %+v, want char_count", common.Tools)
	}
	if effective.Temperature == nil || *effective.Temperature != defaultTemperature {
		t.Errorf("default effective.Temperature = %v, want %v", effective.Temperature, defaultTemperature)
	}
	if effective.MaxTokens == nil || *effective.MaxTokens != defaultMaxTokens {
		t.Errorf("default effective.MaxTokens = %v, want %v", effective.MaxTokens, defaultMaxTokens)
	}
	if effective.ToolChoice != string(schema.ToolChoiceAllowed) {
		t.Errorf("default effective.ToolChoice = %q, want allowed", effective.ToolChoice)
	}

	// 没有工具时不允许强制或允许调用工具，但 forbidden 仍然合法。
	if _, _, err := buildModelOptions(modelSettings{ToolChoice: "forced"}, nil); err == nil {
		t.Error("buildModelOptions(forced, nil) error = nil, want error")
	}
	if _, _, err := buildModelOptions(modelSettings{ToolChoice: "forbidden"}, nil); err != nil {
		t.Errorf("buildModelOptions(forbidden, nil) error = %v, want nil", err)
	}

	cases := []struct {
		name     string
		settings modelSettings
	}{
		{"temperature too high", modelSettings{Temperature: float32Ptr(2.1)}},
		{"temperature negative", modelSettings{Temperature: float32Ptr(-0.1)}},
		{"max tokens zero", modelSettings{MaxTokens: intPtr(0)}},
		{"max tokens too large", modelSettings{MaxTokens: intPtr(8193)}},
		{"top p too high", modelSettings{TopP: float32Ptr(1.1)}},
		{"top p negative", modelSettings{TopP: float32Ptr(-0.1)}},
		{"invalid tool choice", modelSettings{ToolChoice: "auto"}},
		{"empty stop", modelSettings{Stop: []string{""}}},
		{"too many stops", modelSettings{Stop: []string{"a", "b", "c", "d", "e"}}},
		{"stop too long", modelSettings{Stop: []string{strings.Repeat("a", maxStopSequenceLength+1)}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := buildModelOptions(tc.settings, []*schema.ToolInfo{info}); err == nil {
				t.Fatal("buildModelOptions() error = nil, want error")
			}
		})
	}
}

func TestDeepSeekOptionsReachRequest(t *testing.T) {
	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &captured); err != nil {
			t.Errorf("decode request body: %v; body = %s", err, raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "test",
			"object": "chat.completion",
			"created": 1,
			"model": "deepseek-chat",
			"choices": [{
				"index": 0,
				"message": {"role": "assistant", "content": "ok"},
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
		}`))
	}))
	defer srv.Close()

	cfg := newDeepSeekConfig("test-key")
	cfg.BaseURL = srv.URL + "/"
	cm, err := deepseek.NewChatModel(context.Background(), cfg)
	if err != nil {
		t.Fatalf("deepseek.NewChatModel() error = %v", err)
	}

	tool, err := newCharCountTool()
	if err != nil {
		t.Fatalf("newCharCountTool() error = %v", err)
	}
	info, err := tool.Info(context.Background())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}
	settings := modelSettings{
		Temperature: float32Ptr(0.2),
		MaxTokens:   intPtr(128),
		TopP:        float32Ptr(0.9),
		Stop:        []string{"\n\n"},
		ToolChoice:  "forced",
		ExtraFields: map[string]any{"custom_flag": "demo"},
	}
	opts, _, err := buildModelOptions(settings, []*schema.ToolInfo{info})
	if err != nil {
		t.Fatalf("buildModelOptions() error = %v", err)
	}

	msg, err := cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")}, opts...)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if msg.Content != "ok" {
		t.Errorf("msg.Content = %q, want ok", msg.Content)
	}

	if got, ok := captured["temperature"].(float64); !ok || got != 0.2 {
		t.Errorf("request temperature = %v, want 0.2", captured["temperature"])
	}
	if got, ok := captured["max_tokens"].(float64); !ok || got != 128 {
		t.Errorf("request max_tokens = %v, want 128", captured["max_tokens"])
	}
	if got, ok := captured["top_p"].(float64); !ok || got != 0.9 {
		t.Errorf("request top_p = %v, want 0.9", captured["top_p"])
	}
	if got, ok := captured["custom_flag"].(string); !ok || got != "demo" {
		t.Errorf("request custom_flag = %v, want demo (deepseek.WithExtraFields)", captured["custom_flag"])
	}
	tc, ok := captured["tool_choice"].(map[string]any)
	if !ok {
		t.Fatalf("request tool_choice = %v, want object forcing char_count", captured["tool_choice"])
	}
	fn, _ := tc["function"].(map[string]any)
	if tc["type"] != "function" || fn["name"] != "char_count" {
		t.Errorf("request tool_choice = %v, want function char_count", tc)
	}
	tools, _ := captured["tools"].([]any)
	if len(tools) != 1 {
		t.Errorf("request tools = %v, want one tool", captured["tools"])
	}
}
