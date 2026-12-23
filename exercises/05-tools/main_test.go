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

// TestDeepSeekToolCalling 会真实调用 DeepSeek API（消耗少量 token）。
// 如果没有配置 DEEPSEEK_API_KEY 或使用 -short，则自动跳过。
func TestDeepSeekToolCalling(t *testing.T) {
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
	calcTool, err := newCalculatorTool()
	if err != nil {
		t.Fatalf("newCalculatorTool() error = %v", err)
	}
	chatModel, err := bindTool(ctx, baseModel, calcTool)
	if err != nil {
		t.Fatalf("bindTool() error = %v", err)
	}
	toolInfo, err := calcTool.Info(ctx)
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}
	tools := map[string]tool.InvokableTool{toolInfo.Name: calcTool}

	messages := []*schema.Message{
		schema.SystemMessage(systemPrompt),
		schema.UserMessage("请务必先调用 calculator 工具（a=23，b=47，op=multiply），然后回答 23 乘 47 等于多少。"),
	}
	result, err := runWithTools(ctx, chatModel, tools, messages)
	if err != nil {
		t.Fatalf("runWithTools() error = %v", err)
	}
	if strings.TrimSpace(result.Reply) == "" {
		t.Fatal("result.Reply is empty, want non-empty assistant reply")
	}
	if len(result.ToolCalls) == 0 {
		t.Fatal("result.ToolCalls is empty, want model to call calculator")
	}
	found := false
	for _, call := range result.ToolCalls {
		if call.Name == "calculator" && call.Result == "1081" {
			found = true
		}
	}
	if !found {
		t.Errorf("result.ToolCalls = %+v, want a calculator call returning 1081", result.ToolCalls)
	}
	if !strings.Contains(result.Reply, "1081") {
		t.Errorf("result.Reply = %q, want mention of 1081", result.Reply)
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
