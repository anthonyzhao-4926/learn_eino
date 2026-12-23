package main

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

func TestNewChatModelRequiresAPIKey(t *testing.T) {
	if _, err := newChatModel(context.Background(), ""); err == nil {
		t.Fatal("newChatModel() error = nil, want error when API key is empty")
	}
}

// TestDeepSeekOptionsAndToolCalling 会真实调用 DeepSeek API（消耗少量 token）。
// 如果没有配置 DEEPSEEK_API_KEY 或使用 -short，则自动跳过。
func TestDeepSeekOptionsAndToolCalling(t *testing.T) {
	if testing.Short() {
		t.Skip("short 模式跳过真实模型调用")
	}
	loadDotEnv()
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		t.Skip("未配置 DEEPSEEK_API_KEY，跳过真实模型测试")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	baseModel, err := newChatModel(ctx, apiKey)
	if err != nil {
		t.Fatalf("newChatModel() error = %v", err)
	}
	chatModel := newResilientChatModel(baseModel, nil, 1, 100*time.Millisecond)

	charTool, err := newCharCountTool()
	if err != nil {
		t.Fatalf("newCharCountTool() error = %v", err)
	}
	info, err := charTool.Info(ctx)
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}
	settings := modelSettings{
		Temperature: float32Ptr(0.1),
		MaxTokens:   intPtr(128),
		ToolChoice:  "forced",
	}
	opts, effective, err := buildModelOptions(settings, []*schema.ToolInfo{info})
	if err != nil {
		t.Fatalf("buildModelOptions() error = %v", err)
	}
	if effective.ToolChoice != "forced" {
		t.Fatalf("effective.ToolChoice = %q, want forced", effective.ToolChoice)
	}

	messages := []*schema.Message{
		schema.SystemMessage(systemPrompt),
		schema.UserMessage("请调用 char_count 工具统计文本 Eino 的字符数，再根据结果回答。"),
	}
	result, err := runChat(
		ctx,
		chatModel,
		map[string]tool.InvokableTool{info.Name: charTool},
		messages,
		opts...,
	)
	if err != nil {
		t.Fatalf("runChat() error = %v", err)
	}
	if strings.TrimSpace(result.Reply) == "" {
		t.Fatal("result.Reply is empty, want non-empty assistant reply")
	}
	if len(result.ToolCalls) == 0 {
		t.Fatal("result.ToolCalls is empty, want char_count call")
	}
	found := false
	for _, call := range result.ToolCalls {
		if call.Name == "char_count" && call.Result == "4" {
			found = true
		}
	}
	if !found {
		t.Errorf("result.ToolCalls = %+v, want char_count returning 4", result.ToolCalls)
	}
	if !strings.Contains(result.Reply, "4") {
		t.Errorf("result.Reply = %q, want mention of 4", result.Reply)
	}
}

func TestHandbookURL(t *testing.T) {
	link := handbookURL()
	if link == "" {
		t.Fatal("handbookURL() = empty, want a file:// link")
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatalf("handbookURL() returned unparsable URL %q: %v", link, err)
	}
	if u.Scheme != "file" {
		t.Errorf("URL scheme = %q, want %q", u.Scheme, "file")
	}
	if _, err := os.Stat(u.Path); err != nil {
		t.Errorf("handbook file %q not found: %v", u.Path, err)
	}
}
