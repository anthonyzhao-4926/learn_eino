package main

import (
	"context"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/prompt"
	"github.com/cloudwego/eino/schema"
)

func TestBuildMessagesWithHistory(t *testing.T) {
	tmpl := newChatTemplate()
	req := chatRequest{
		Messages: []chatMessage{
			{Role: "user", Content: "我最喜欢的颜色是青色。"},
			{Role: "assistant", Content: "好的，我记住了。"},
			{Role: "user", Content: " 我最喜欢什么颜色？ "},
		},
	}

	messages, err := buildMessages(context.Background(), tmpl, req)
	if err != nil {
		t.Fatalf("buildMessages() error = %v", err)
	}
	if len(messages) != 4 {
		t.Fatalf("len(messages) = %d, want 4", len(messages))
	}

	wantRoles := []schema.RoleType{schema.System, schema.User, schema.Assistant, schema.User}
	for i, want := range wantRoles {
		if messages[i].Role != want {
			t.Errorf("messages[%d].Role = %q, want %q", i, messages[i].Role, want)
		}
	}
	if !strings.Contains(messages[0].Content, "Eino 助教") ||
		!strings.Contains(messages[0].Content, "中文") ||
		!strings.Contains(messages[0].Content, "简洁、友好地") {
		t.Errorf("system message = %q, want default template variables rendered", messages[0].Content)
	}
	if strings.Contains(messages[0].Content, "{") {
		t.Errorf("system message = %q, still contains template braces", messages[0].Content)
	}
	if messages[3].Content != "我最喜欢什么颜色？" {
		t.Errorf("messages[3].Content = %q, want trimmed question", messages[3].Content)
	}
}

func TestBuildMessagesWithoutHistoryOmitsPlaceholder(t *testing.T) {
	tmpl := newChatTemplate()
	req := chatRequest{
		Messages: []chatMessage{{Role: "user", Content: "Eino 是什么？"}},
	}

	messages, err := buildMessages(context.Background(), tmpl, req)
	if err != nil {
		t.Fatalf("buildMessages() error = %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("len(messages) = %d, want 2 (system + user)", len(messages))
	}
	if messages[0].Role != schema.System || messages[1].Role != schema.User {
		t.Errorf("roles = %q, %q, want system, user", messages[0].Role, messages[1].Role)
	}
	if messages[1].Content != "Eino 是什么？" {
		t.Errorf("messages[1].Content = %q, want question", messages[1].Content)
	}
}

func TestBuildMessagesOverridesVariables(t *testing.T) {
	tmpl := newChatTemplate()
	req := chatRequest{
		Messages: []chatMessage{{Role: "user", Content: "介绍 Eino"}},
		Variables: &templateVariables{
			AssistantName: "小艾",
			Language:      "英文",
		},
	}

	messages, err := buildMessages(context.Background(), tmpl, req)
	if err != nil {
		t.Fatalf("buildMessages() error = %v", err)
	}
	system := messages[0].Content
	if !strings.Contains(system, "小艾") || !strings.Contains(system, "英文") {
		t.Errorf("system message = %q, want overridden assistant_name and language", system)
	}
	if !strings.Contains(system, "简洁、友好地") {
		t.Errorf("system message = %q, want default tone preserved", system)
	}
	if strings.Contains(system, "Eino 助教") {
		t.Errorf("system message = %q, assistant_name should be overridden", system)
	}
}

func TestBuildMessagesRejectsInvalidInput(t *testing.T) {
	tmpl := newChatTemplate()
	tooMany := make([]chatMessage, 0, maxHistoryMessages+1)
	for i := 0; i < maxHistoryMessages; i++ {
		tooMany = append(tooMany, chatMessage{Role: "user", Content: "x"})
	}
	tooMany = append(tooMany, chatMessage{Role: "user", Content: "最后一句"})

	cases := []struct {
		name string
		req  chatRequest
	}{
		{"empty messages", chatRequest{}},
		{"last not user", chatRequest{Messages: []chatMessage{{Role: "assistant", Content: "你好"}}}},
		{"empty question", chatRequest{Messages: []chatMessage{{Role: "user", Content: "  "}}}},
		{"image not supported", chatRequest{Messages: []chatMessage{{Role: "user", Content: "看图", Images: []string{"data:image/png;base64,AA=="}}}}},
		{"history system role", chatRequest{Messages: []chatMessage{
			{Role: "system", Content: "x"},
			{Role: "user", Content: "问题"},
		}}},
		{"history assistant with image", chatRequest{Messages: []chatMessage{
			{Role: "assistant", Content: "回答", Images: []string{"https://example.com/a.png"}},
			{Role: "user", Content: "问题"},
		}}},
		{"too many messages", chatRequest{Messages: tooMany}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := buildMessages(context.Background(), tmpl, tc.req); err == nil {
				t.Fatal("buildMessages() error = nil, want error")
			}
		})
	}
}

func TestTemplateFormatRequiresVariablesAndPlaceholder(t *testing.T) {
	ctx := context.Background()
	tmpl := newChatTemplate()

	// 模板里的变量没有全部提供时，Format 在运行期报错。
	_, err := tmpl.Format(ctx, map[string]any{"question": "你好"})
	if err == nil {
		t.Fatal("Format() error = nil, want error when system variables are missing")
	}

	// 非可选占位符缺少 key 时报错；optional=true 时缺省为空。
	required := prompt.FromMessages(schema.FString, schema.MessagesPlaceholder("history", false))
	if _, err := required.Format(ctx, map[string]any{}); err == nil {
		t.Fatal("Format() error = nil, want error when required placeholder is missing")
	}
	optional := prompt.FromMessages(schema.FString, schema.MessagesPlaceholder("history", true))
	msgs, err := optional.Format(ctx, map[string]any{})
	if err != nil {
		t.Fatalf("Format() error = %v, want nil for optional placeholder", err)
	}
	if len(msgs) != 0 {
		t.Errorf("len(msgs) = %d, want 0", len(msgs))
	}
	// 占位符对应的值必须是 []*schema.Message。
	if _, err := optional.Format(ctx, map[string]any{"history": "not messages"}); err == nil {
		t.Fatal("Format() error = nil, want error when placeholder value is not messages")
	}
}

func TestGoTemplateAndJinja2Syntax(t *testing.T) {
	ctx := context.Background()
	vars := map[string]any{"question": "你好"}

	goTmpl := prompt.FromMessages(schema.GoTemplate, schema.UserMessage("问：{{.question}}"))
	if msgs, err := goTmpl.Format(ctx, vars); err != nil || msgs[0].Content != "问：你好" {
		t.Fatalf("GoTemplate Format() = %v, %v; want 问：你好", msgs, err)
	}

	jinjaTmpl := prompt.FromMessages(schema.Jinja2, schema.UserMessage("问：{{ question }}"))
	if msgs, err := jinjaTmpl.Format(ctx, vars); err != nil || msgs[0].Content != "问：你好" {
		t.Fatalf("Jinja2 Format() = %v, %v; want 问：你好", msgs, err)
	}
}
