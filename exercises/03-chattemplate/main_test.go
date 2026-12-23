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

// TestDeepSeekTemplateChat 会真实调用 DeepSeek API（消耗少量 token）。
// 如果没有配置 DEEPSEEK_API_KEY 或使用 -short，则自动跳过。
func TestDeepSeekTemplateChat(t *testing.T) {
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
	tmpl := newChatTemplate()

	messages, err := buildMessages(ctx, tmpl, chatRequest{
		Messages: []chatMessage{
			{Role: "user", Content: "记住：我最喜欢的颜色是青色。"},
			{Role: "assistant", Content: "好的，我记住了。"},
			{Role: "user", Content: "我最喜欢什么颜色？只回答颜色。"},
		},
		Variables: &templateVariables{AssistantName: "小艾", Tone: "简洁地"},
	})
	if err != nil {
		t.Fatalf("buildMessages() error = %v", err)
	}
	if len(messages) != 4 || !strings.Contains(messages[0].Content, "小艾") {
		t.Fatalf("rendered messages = %+v, want system with 小艾 plus 3 history/question messages", messages)
	}

	reply, err := chatModel.Generate(ctx, messages)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if reply.Role != schema.Assistant || strings.TrimSpace(reply.Content) == "" {
		t.Fatalf("reply = %+v, want non-empty assistant message", reply)
	}
	if !strings.Contains(reply.Content, "青") {
		t.Errorf("reply = %q, want mention of 青", reply.Content)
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
