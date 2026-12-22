package main

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

// 64x64 纯红色 PNG，用来测试图片消息（不联网）。
const testPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAb0lEQVR4nO3PAQkAAAyEwO9feoshgnABdLep8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3IPanc8OLDQitxAAAAAElFTkSuQmCC"

func TestBuildMessagesPrependsSystem(t *testing.T) {
	msgs, err := buildMessages([]chatMessage{
		{Role: "user", Content: "你好"},
		{Role: "assistant", Content: "你好！"},
		{Role: "user", Content: "还记得我刚才说了什么吗？"},
	})
	if err != nil {
		t.Fatalf("buildMessages() error = %v", err)
	}
	if len(msgs) != 4 {
		t.Fatalf("len(msgs) = %d, want 4 (system + 3 条历史)", len(msgs))
	}
	if msgs[0].Role != schema.System || msgs[0].Content != systemPrompt {
		t.Errorf("msgs[0] = %s:%q, want system:%q", msgs[0].Role, msgs[0].Content, systemPrompt)
	}
	wantRoles := []schema.RoleType{schema.System, schema.User, schema.Assistant, schema.User}
	for i, want := range wantRoles {
		if msgs[i].Role != want {
			t.Errorf("msgs[%d].Role = %q, want %q", i, msgs[i].Role, want)
		}
	}
}

func TestToSchemaMessages(t *testing.T) {
	msgs, err := toSchemaMessages([]chatMessage{
		{Role: "user", Content: "  你好  "},
		{Role: "assistant", Content: "你好！"},
	})
	if err != nil {
		t.Fatalf("toSchemaMessages() error = %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("len(msgs) = %d, want 2", len(msgs))
	}
	if msgs[0].Role != schema.User || msgs[0].Content != "你好" {
		t.Errorf("msgs[0] = %s:%q, want user:%q", msgs[0].Role, msgs[0].Content, "你好")
	}
	if msgs[1].Role != schema.Assistant || msgs[1].Content != "你好！" {
		t.Errorf("msgs[1] = %s:%q, want assistant:%q", msgs[1].Role, msgs[1].Content, "你好！")
	}
}

func TestToSchemaMessagesWithImages(t *testing.T) {
	dataURL := "data:image/png;base64," + testPNGBase64
	imageURL := "https://example.com/cat.jpg"

	msgs, err := toSchemaMessages([]chatMessage{
		{Role: "user", Content: " 看看这两张图 ", Images: []string{dataURL, imageURL}},
		{Role: "user", Images: []string{dataURL}},
	})
	if err != nil {
		t.Fatalf("toSchemaMessages() error = %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("len(msgs) = %d, want 2", len(msgs))
	}

	parts := msgs[0].UserInputMultiContent
	if len(parts) != 3 {
		t.Fatalf("len(msgs[0].UserInputMultiContent) = %d, want 3", len(parts))
	}
	if parts[0].Type != schema.ChatMessagePartTypeText || parts[0].Text != "看看这两张图" {
		t.Errorf("parts[0] = %#v, want text part %q", parts[0], "看看这两张图")
	}
	if parts[1].Type != schema.ChatMessagePartTypeImageURL || parts[1].Image == nil {
		t.Fatalf("parts[1] = %#v, want image part", parts[1])
	}
	if parts[1].Image.Base64Data == nil || *parts[1].Image.Base64Data != testPNGBase64 {
		t.Errorf("parts[1].Image.Base64Data = %v, want test PNG base64", parts[1].Image.Base64Data)
	}
	if parts[1].Image.MIMEType != "image/png" {
		t.Errorf("parts[1].Image.MIMEType = %q, want %q", parts[1].Image.MIMEType, "image/png")
	}
	if parts[2].Image == nil || parts[2].Image.URL == nil || *parts[2].Image.URL != imageURL {
		t.Errorf("parts[2] = %#v, want image URL %q", parts[2], imageURL)
	}

	// 只有图片、没有文字时不应生成 text 片段。
	onlyImage := msgs[1].UserInputMultiContent
	if len(onlyImage) != 1 || onlyImage[0].Type != schema.ChatMessagePartTypeImageURL {
		t.Errorf("msgs[1].UserInputMultiContent = %#v, want one image part", onlyImage)
	}
}

func TestToSchemaMessagesRejectsInvalidInput(t *testing.T) {
	dataURL := "data:image/png;base64," + testPNGBase64
	cases := []struct {
		name string
		in   []chatMessage
	}{
		{"empty list", nil},
		{"empty content", []chatMessage{{Role: "user", Content: "   "}}},
		{"unsupported role", []chatMessage{{Role: "system", Content: "x"}}},
		{"tool role", []chatMessage{{Role: "tool", Content: "x"}}},
		{"assistant with image", []chatMessage{{Role: "assistant", Content: "x", Images: []string{dataURL}}}},
		{"unsupported image scheme", []chatMessage{{Role: "user", Images: []string{"ftp://example.com/a.png"}}}},
		{"unsupported image type", []chatMessage{{Role: "user", Images: []string{"data:image/svg+xml;base64,PHN2Zz4="}}}},
		{"invalid base64", []chatMessage{{Role: "user", Images: []string{"data:image/png;base64,!!!!"}}}},
		{"too many images", []chatMessage{{Role: "user", Images: []string{dataURL, dataURL, dataURL, dataURL, dataURL}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := toSchemaMessages(tc.in); err == nil {
				t.Fatal("toSchemaMessages() error = nil, want error")
			}
		})
	}
}

func TestBuildExampleMessages(t *testing.T) {
	msgs := buildExampleMessages()
	if len(msgs) != 4 {
		t.Fatalf("len(msgs) = %d, want 4", len(msgs))
	}
	if msgs[0].Role != schema.System {
		t.Errorf("msgs[0].Role = %q, want system", msgs[0].Role)
	}
	if msgs[1].Role != schema.User || len(msgs[1].UserInputMultiContent) != 2 {
		t.Errorf("msgs[1] = %#v, want user with text + image parts", msgs[1])
	}
	if msgs[2].Role != schema.Assistant || msgs[2].Content == "" || msgs[2].ReasoningContent == "" {
		t.Errorf("msgs[2] = %#v, want assistant with Content and ReasoningContent", msgs[2])
	}
	if msgs[3].Role != schema.User || msgs[3].Content == "" {
		t.Errorf("msgs[3] = %#v, want follow-up user message", msgs[3])
	}
}
