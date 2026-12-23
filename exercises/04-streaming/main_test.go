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

// TestDeepSeekStreamChat 会真实调用 DeepSeek API（消耗少量 token）。
// 如果没有配置 DEEPSEEK_API_KEY 或使用 -short，则自动跳过。
func TestDeepSeekStreamChat(t *testing.T) {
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

	messages := []*schema.Message{
		schema.SystemMessage(systemPrompt),
		schema.UserMessage("分点介绍 Eino 的流式输出，大约 200 字。"),
	}
	var deltas []string
	summary, err := streamChat(ctx, chatModel, messages, func(delta string) error {
		deltas = append(deltas, delta)
		return nil
	})
	if err != nil {
		t.Fatalf("streamChat() error = %v", err)
	}
	if strings.TrimSpace(summary.Reply) == "" {
		t.Fatal("summary.Reply is empty, want non-empty assistant reply")
	}
	if summary.Chunks < 1 {
		t.Errorf("summary.Chunks = %d, want at least 1", summary.Chunks)
	}
	if joined := strings.Join(deltas, ""); joined != summary.Reply {
		t.Errorf("joined deltas = %q, want equal to merged Reply %q", joined, summary.Reply)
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
