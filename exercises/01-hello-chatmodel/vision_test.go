package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func TestBuildVisionRequest(t *testing.T) {
	base64Data := testPNGBase64
	req, err := buildVisionRequest("deepseek-chat", []*schema.Message{
		schema.SystemMessage("system prompt"),
		{
			Role: schema.User,
			UserInputMultiContent: []schema.MessageInputPart{
				{Type: schema.ChatMessagePartTypeText, Text: "这张图是什么颜色？"},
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
		schema.AssistantMessage("红色", nil),
	}, 512)
	if err != nil {
		t.Fatalf("buildVisionRequest() error = %v", err)
	}
	if req.Model != "deepseek-chat" || req.MaxTokens != 512 {
		t.Fatalf("req = %+v, want model deepseek-chat and max_tokens 512", req)
	}
	if len(req.Messages) != 3 {
		t.Fatalf("len(req.Messages) = %d, want 3", len(req.Messages))
	}
	if req.Messages[0].Role != "system" || req.Messages[0].Content != "system prompt" {
		t.Errorf("req.Messages[0] = %+v", req.Messages[0])
	}

	parts, ok := req.Messages[1].Content.([]chatCompletionContentPart)
	if !ok {
		t.Fatalf("req.Messages[1].Content type = %T, want []chatCompletionContentPart", req.Messages[1].Content)
	}
	if len(parts) != 2 {
		t.Fatalf("len(parts) = %d, want 2", len(parts))
	}
	if parts[0].Type != "text" || parts[0].Text != "这张图是什么颜色？" {
		t.Errorf("parts[0] = %+v, want text part", parts[0])
	}
	if parts[1].Type != "image_url" || parts[1].ImageURL == nil {
		t.Fatalf("parts[1] = %+v, want image_url part", parts[1])
	}
	wantURL := "data:image/png;base64," + base64Data
	if parts[1].ImageURL.URL != wantURL {
		t.Errorf("image url = %q, want prefix data:image/png;base64,...", parts[1].ImageURL.URL)
	}
	if parts[1].ImageURL.Detail != "low" {
		t.Errorf("image detail = %q, want %q", parts[1].ImageURL.Detail, "low")
	}
}

func TestVisionChatModelGenerate(t *testing.T) {
	base64Data := testPNGBase64
	var gotBody map[string]any
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"红色"}}]}`)
	}))
	defer srv.Close()

	m := &visionChatModel{
		apiKey:     "test-key",
		baseURL:    srv.URL,
		model:      "deepseek-chat",
		maxTokens:  512,
		httpClient: srv.Client(),
	}
	reply, err := m.Generate(context.Background(), []*schema.Message{{
		Role: schema.User,
		UserInputMultiContent: []schema.MessageInputPart{
			{Type: schema.ChatMessagePartTypeText, Text: "这是什么颜色？"},
			{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{
						Base64Data: &base64Data,
						MIMEType:   "image/png",
					},
				},
			},
		},
	}})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if reply.Role != schema.Assistant || reply.Content != "红色" {
		t.Errorf("reply = %s:%q, want assistant:红色", reply.Role, reply.Content)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer test-key")
	}
	raw, _ := json.Marshal(gotBody)
	if !strings.Contains(string(raw), `"type":"image_url"`) {
		t.Errorf("request body does not contain image_url part: %s", raw)
	}
	if !strings.Contains(string(raw), "data:image/png;base64,") {
		t.Errorf("request body does not contain data URL image: %s", raw)
	}
}

func TestVisionChatModelGenerateReportsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"invalid image"}}`)
	}))
	defer srv.Close()

	m := &visionChatModel{
		apiKey:     "test-key",
		baseURL:    srv.URL,
		model:      "deepseek-chat",
		httpClient: srv.Client(),
	}
	_, err := m.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err == nil || !strings.Contains(err.Error(), "invalid image") {
		t.Fatalf("Generate() error = %v, want error containing API message", err)
	}
}

func TestRoutedChatModel(tt *testing.T) {
	// 纯文本走 text 分支，图片走 vision 分支。
	textModel := &stubChatModel{reply: "text"}
	visionSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"vision"}}]}`)
	}))
	defer visionSrv.Close()
	visionModel := &visionChatModel{
		apiKey:     "test-key",
		baseURL:    visionSrv.URL,
		model:      "deepseek-chat",
		httpClient: visionSrv.Client(),
	}
	routed := &routedChatModel{text: textModel, vision: visionModel}

	msg, err := routed.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		tt.Fatalf("Generate() error = %v", err)
	}
	if msg.Content != "text" {
		tt.Errorf("msg.Content = %q, want %q", msg.Content, "text")
	}

	base64Data := testPNGBase64
	msg, err = routed.Generate(context.Background(), []*schema.Message{{
		Role: schema.User,
		UserInputMultiContent: []schema.MessageInputPart{{
			Type: schema.ChatMessagePartTypeImageURL,
			Image: &schema.MessageInputImage{
				MessagePartCommon: schema.MessagePartCommon{
					Base64Data: &base64Data,
					MIMEType:   "image/png",
				},
			},
		}},
	}})
	if err != nil {
		tt.Fatalf("Generate() error = %v", err)
	}
	if msg.Content != "vision" {
		tt.Errorf("msg.Content = %q, want %q", msg.Content, "vision")
	}
}

type stubChatModel struct {
	reply string
}

func (s *stubChatModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return schema.AssistantMessage(s.reply, nil), nil
}

func (s *stubChatModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}
