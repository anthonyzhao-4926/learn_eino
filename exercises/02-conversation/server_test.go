package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// 校验失败的路径不会调用模型，所以这里可以传 nil 模型而不触发真实 API。
func TestHandleChatValidation(t *testing.T) {
	h := newHandler(nil, nil, "")

	cases := []struct {
		name string
		path string
		body string
	}{
		{"chat invalid json", "/api/chat", `{`},
		{"chat empty messages", "/api/chat", `{"messages":[]}`},
		{"chat empty content", "/api/chat", `{"messages":[{"role":"user","content":"  "}]}`},
		{"chat unsupported role", "/api/chat", `{"messages":[{"role":"system","content":"x"}]}`},
		{"chat invalid image", "/api/chat", `{"messages":[{"role":"user","content":"x","images":["not-an-image"]}]}`},
		{"reason invalid json", "/api/reason", `{`},
		{"reason empty messages", "/api/reason", `{"messages":[]}`},
		{"messages invalid json", "/api/messages", `{`},
		{"messages empty content", "/api/messages", `{"messages":[{"role":"assistant","content":"  "}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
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

func TestHandleReasonRejectsImages(t *testing.T) {
	h := newHandler(nil, nil, "")
	body := `{"messages":[{"role":"user","images":["data:image/png;base64,` + testPNGBase64 + `"]}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/reason", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestHandleMessagesReturnsConstructedMessages(t *testing.T) {
	h := newHandler(nil, nil, "")
	body := `{"messages":[{"role":"user","content":"第一句"},{"role":"assistant","content":"第一句的回复"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/messages", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp messagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if len(resp.Messages) != 3 {
		t.Fatalf("len(resp.Messages) = %d, want 3", len(resp.Messages))
	}
	if resp.Messages[0].Role != schema.System || resp.Messages[1].Content != "第一句" || resp.Messages[2].Role != schema.Assistant {
		t.Errorf("unexpected built messages: %+v", resp.Messages)
	}
}

func TestHandleExampleMessages(t *testing.T) {
	h := newHandler(nil, nil, "")
	req := httptest.NewRequest(http.MethodGet, "/api/messages/example", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp messagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if len(resp.Messages) != 4 {
		t.Fatalf("len(resp.Messages) = %d, want 4", len(resp.Messages))
	}
	if len(resp.Messages[1].UserInputMultiContent) != 2 {
		t.Errorf("user message = %+v, want 2 input parts", resp.Messages[1])
	}
	if resp.Messages[2].ReasoningContent == "" {
		t.Error("assistant ReasoningContent is empty, want non-empty reasoning")
	}
}

func TestHandleReasonReturnsReasoningAndUsage(t *testing.T) {
	stub := &stubMessageModel{reply: &schema.Message{
		Role:             schema.Assistant,
		Content:          "4",
		ReasoningContent: "2 + 2 = 4",
		ResponseMeta: &schema.ResponseMeta{
			FinishReason: "stop",
			Usage: &schema.TokenUsage{
				PromptTokens:     10,
				CompletionTokens: 20,
				TotalTokens:      30,
			},
		},
	}}
	h := newHandler(nil, stub, "")
	req := httptest.NewRequest(http.MethodPost, "/api/reason", strings.NewReader(`{"messages":[{"role":"user","content":"2+2=?"}]}`))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp chatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if resp.Reply != "4" || resp.ReasoningContent != "2 + 2 = 4" {
		t.Errorf("resp = %+v, want reply 4 with reasoning", resp)
	}
	if resp.Usage == nil || resp.Usage.TotalTokens != 30 {
		t.Errorf("resp.Usage = %+v, want total_tokens 30", resp.Usage)
	}
}

func TestWithCORSAllowsLocalFilePage(t *testing.T) {
	h := newHandler(nil, nil, "")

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
	h := newHandler(nil, nil, webDir)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "Eino") {
		t.Error("GET / body does not look like the handbook index")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/style.css", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /style.css status = %d, want %d", rec.Code, http.StatusOK)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(`{"messages":[]}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /api/chat status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

type stubMessageModel struct {
	reply *schema.Message
}

func (s *stubMessageModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return s.reply, nil
}

func (s *stubMessageModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}
