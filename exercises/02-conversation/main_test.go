package main

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"
)

func TestNewChatModelRequiresAPIKey(t *testing.T) {
	if _, err := newChatModel(context.Background(), ""); err == nil {
		t.Fatal("newChatModel() error = nil, want error when API key is empty")
	}
}

func TestNewReasoningModelRequiresAPIKey(t *testing.T) {
	if _, err := newReasoningModel(context.Background(), ""); err == nil {
		t.Fatal("newReasoningModel() error = nil, want error when API key is empty")
	}
}

// TestDeepSeekMultiTurn 会真实调用 DeepSeek API（消耗少量 token）。
// 如果没有配置 DEEPSEEK_API_KEY 或使用 -short，则自动跳过。
func TestDeepSeekMultiTurn(t *testing.T) {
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

	chatModel, err := newChatModel(ctx, apiKey)
	if err != nil {
		t.Fatalf("newChatModel() error = %v", err)
	}

	// 第一轮：让模型记住一个信息。
	first, err := chatModel.Generate(ctx, []*schema.Message{
		schema.SystemMessage("你是一个简洁的助手，回答不超过一句话。"),
		schema.UserMessage("记住：我最喜欢的颜色是青色。只回复“好的”。"),
	})
	if err != nil {
		t.Fatalf("first Generate() error = %v", err)
	}
	if first.Role != schema.Assistant || strings.TrimSpace(first.Content) == "" {
		t.Fatalf("first reply = %+v, want non-empty assistant message", first)
	}

	// 第二轮：把第一轮问答一起带上，验证多轮历史能影响回答。
	second, err := chatModel.Generate(ctx, []*schema.Message{
		schema.SystemMessage("你是一个简洁的助手，回答不超过一句话。"),
		schema.UserMessage("记住：我最喜欢的颜色是青色。只回复“好的”。"),
		schema.AssistantMessage(first.Content, nil),
		schema.UserMessage("我最喜欢什么颜色？只回答颜色。"),
	})
	if err != nil {
		t.Fatalf("second Generate() error = %v", err)
	}
	if second.Role != schema.Assistant || !strings.Contains(second.Content, "青") {
		t.Errorf("second reply = %q, want mention of 青", second.Content)
	}
}

// TestDeepSeekReasoning 会真实调用一次 deepseek-reasoner（消耗少量 token）。
// 如果没有配置 DEEPSEEK_API_KEY 或使用 -short，则自动跳过。
func TestDeepSeekReasoning(t *testing.T) {
	if testing.Short() {
		t.Skip("short 模式跳过真实模型调用")
	}
	loadDotEnv()
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		t.Skip("未配置 DEEPSEEK_API_KEY，跳过真实模型测试")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	reasoner, err := newReasoningModel(ctx, apiKey)
	if err != nil {
		t.Fatalf("newReasoningModel() error = %v", err)
	}

	reply, err := reasoner.Generate(ctx, []*schema.Message{
		schema.SystemMessage("你是一个简洁的助手，回答不超过一句话。"),
		schema.UserMessage("1+1 等于几？只回复数字。"),
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if reply.Role != schema.Assistant {
		t.Errorf("reply.Role = %q, want %q", reply.Role, schema.Assistant)
	}
	if strings.TrimSpace(reply.Content) == "" {
		t.Error("reply.Content is empty, want non-empty answer")
	}
	if strings.TrimSpace(reply.ReasoningContent) == "" {
		t.Error("reply.ReasoningContent is empty, want non-empty reasoning")
	}
	if reply.ResponseMeta == nil || reply.ResponseMeta.Usage == nil {
		t.Error("reply.ResponseMeta.Usage is nil, want token usage")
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
