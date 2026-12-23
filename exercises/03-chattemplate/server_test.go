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

func TestHandleTemplateReturnsRenderedMessages(t *testing.T) {
	h := newHandler(nil, newChatTemplate(), "")
	body := `{
		"messages":[
			{"role":"user","content":"我最喜欢的颜色是青色。"},
			{"role":"assistant","content":"好的，我记住了。"},
			{"role":"user","content":"我最喜欢什么颜色？"}
		],
		"variables":{"assistant_name":"小艾","tone":"活泼地"}
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/template", strings.NewReader(body))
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
	system := resp.Messages[0].Content
	if !strings.Contains(system, "小艾") || !strings.Contains(system, "活泼地") {
		t.Errorf("system = %q, want overridden variables", system)
	}
	if resp.Messages[1].Content != "我最喜欢的颜色是青色。" || resp.Messages[3].Content != "我最喜欢什么颜色？" {
		t.Errorf("unexpected messages: %+v", resp.Messages)
	}
}

func TestHandleTemplateValidation(t *testing.T) {
	h := newHandler(nil, newChatTemplate(), "")
	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"empty messages", `{"messages":[]}`},
		{"last not user", `{"messages":[{"role":"assistant","content":"你好"}]}`},
		{"empty question", `{"messages":[{"role":"user","content":"  "}]}`},
		{"unsupported history role", `{"messages":[{"role":"system","content":"x"},{"role":"user","content":"问题"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/template", strings.NewReader(tc.body))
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

func TestHandleChatRendersTemplateBeforeGenerate(t *testing.T) {
	stub := &stubMessageModel{reply: &schema.Message{Role: schema.Assistant, Content: "青色。"}}
	h := newHandler(stub, newChatTemplate(), "")
	body := `{
		"messages":[
			{"role":"user","content":"记住：我最喜欢的颜色是青色。"},
			{"role":"assistant","content":"好的。"},
			{"role":"user","content":"我最喜欢什么颜色？"}
		],
		"variables":{"assistant_name":"小艾"}
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp chatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if resp.Reply != "青色。" {
		t.Errorf("resp.Reply = %q, want 青色。", resp.Reply)
	}
	if len(stub.got) != 4 {
		t.Fatalf("model received %d messages, want 4", len(stub.got))
	}
	if !strings.Contains(stub.got[0].Content, "小艾") {
		t.Errorf("model system message = %q, want variable rendered", stub.got[0].Content)
	}
	if stub.got[1].Content != "记住：我最喜欢的颜色是青色。" || stub.got[3].Content != "我最喜欢什么颜色？" {
		t.Errorf("model received unexpected messages: %+v", stub.got)
	}
}

func TestHandleChatValidation(t *testing.T) {
	h := newHandler(nil, newChatTemplate(), "")
	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"empty messages", `{"messages":[]}`},
		{"empty question", `{"messages":[{"role":"user","content":"  "}]}`},
		{"image unsupported", `{"messages":[{"role":"user","content":"看图","images":["data:image/png;base64,AA=="]}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}

func TestWithCORSAllowsLocalFilePage(t *testing.T) {
	h := newHandler(nil, newChatTemplate(), "")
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
}

func TestNewHandlerServesHandbookAndTemplate(t *testing.T) {
	webDir := webRoot()
	if webDir == "" {
		t.Fatal("webRoot() = empty, want path to the web directory")
	}
	h := newHandler(nil, newChatTemplate(), webDir)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "Eino") {
		t.Error("GET / body does not look like the handbook index")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/template", strings.NewReader(`{"messages":[{"role":"user","content":"你好"}]}`)))
	if rec.Code != http.StatusOK {
		t.Errorf("POST /api/template status = %d, want %d", rec.Code, http.StatusOK)
	}
}

type stubMessageModel struct {
	reply *schema.Message
	got   []*schema.Message
}

func (s *stubMessageModel) Generate(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	s.got = in
	return s.reply, nil
}

func (s *stubMessageModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}
