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

// TestDeepSeekGenerate 会真实调用 DeepSeek API（消耗少量 token）。
// 如果没有配置 DEEPSEEK_API_KEY 或使用 -short，则自动跳过。
func TestDeepSeekGenerate(t *testing.T) {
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

	reply, err := chatModel.Generate(ctx, []*schema.Message{
		schema.SystemMessage("你是一个简洁的助手，回答不超过一句话。"),
		schema.UserMessage("用一句话介绍 Eino。"),
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if reply == nil {
		t.Fatal("Generate() reply = nil, want non-nil message")
	}
	if reply.Role != schema.Assistant {
		t.Errorf("reply.Role = %q, want %q", reply.Role, schema.Assistant)
	}
	if strings.TrimSpace(reply.Content) == "" {
		t.Error("reply.Content is empty, want non-empty answer")
	}
}

// TestDeepSeekVisionGenerate 会真实调用一次带图片的 DeepSeek API（消耗少量 token）。
// 如果没有配置 DEEPSEEK_API_KEY 或使用 -short，则自动跳过。
func TestDeepSeekVisionGenerate(t *testing.T) {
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

	base64Data := testPNGBase64
	reply, err := newVisionChatModel(apiKey).Generate(ctx, []*schema.Message{
		schema.SystemMessage("你是一个简洁的助手，回答不超过一句话。"),
		{
			Role: schema.User,
			UserInputMultiContent: []schema.MessageInputPart{
				{Type: schema.ChatMessagePartTypeText, Text: "这张图片是什么颜色？只回复颜色。"},
				{
					Type: schema.ChatMessagePartTypeImageURL,
					Image: &schema.MessageInputImage{
						MessagePartCommon: schema.MessagePartCommon{
							Base64Data: &base64Data,
							MIMEType:   "image/png",
						},
						Detail: schema.ImageURLDetailLow,
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if reply.Role != schema.Assistant {
		t.Errorf("reply.Role = %q, want %q", reply.Role, schema.Assistant)
	}
	if !strings.Contains(reply.Content, "红") {
		t.Errorf("reply.Content = %q, want mention of 红", reply.Content)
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
