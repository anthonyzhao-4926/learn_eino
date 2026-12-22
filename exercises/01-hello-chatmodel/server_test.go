package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

// 64x64 纯红色 PNG，用来测试图片消息（不联网）。
const testPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAEAAAABACAIAAAAlC+aJAAAAb0lEQVR4nO3PAQkAAAyEwO9feoshgnABdLep8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3I8QUNyPEFDcjxBQ3IPanc8OLDQitxAAAAAElFTkSuQmCC"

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

// 校验失败的路径不会调用模型，所以这里可以传 nil 模型而不触发真实 API。
func TestHandleChatValidation(t *testing.T) {
	h := newHandler(nil, "")

	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"empty messages", `{"messages":[]}`},
		{"empty content", `{"messages":[{"role":"user","content":"  "}]}`},
		{"unsupported role", `{"messages":[{"role":"system","content":"x"}]}`},
		{"invalid image", `{"messages":[{"role":"user","content":"x","images":["not-an-image"]}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			var resp errorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
			}
			if resp.Error == "" {
				t.Error("resp.Error is empty, want a message")
			}
		})
	}
}

func TestWithCORSAllowsLocalFilePage(t *testing.T) {
	h := newHandler(nil, "")

	// 浏览器对 JSON POST 会先发 OPTIONS 预检；file:// 页面的 Origin 是 null。
	req := httptest.NewRequest(http.MethodOptions, "/api/chat", nil)
	req.Header.Set("Origin", "null")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, "*")
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(strings.ToLower(got), "content-type") {
		t.Errorf("Access-Control-Allow-Headers = %q, want to contain content-type", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "POST") {
		t.Errorf("Access-Control-Allow-Methods = %q, want to contain POST", got)
	}
}

func TestNewHandlerServesHandbookAndChat(t *testing.T) {
	webDir := webRoot()
	if webDir == "" {
		t.Fatal("webRoot() = empty, want path to the web directory")
	}
	h := newHandler(nil, webDir)

	// GET / 返回讲义入口页
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "Eino") {
		t.Error("GET / body does not look like the handbook index")
	}

	// GET /style.css 返回静态资源
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/style.css", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /style.css status = %d, want %d", rec.Code, http.StatusOK)
	}

	// POST /api/chat 仍然走接口（空 messages 返回 400，不会调用模型）
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(`{"messages":[]}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /api/chat status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
