package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func TestHandleChatGeneratesReply(t *testing.T) {
	stub := &stubMessageModel{reply: &schema.Message{Role: schema.Assistant, Content: "青色。"}}
	h := newHandler(stub, "")
	body := `{"messages":[{"role":"user","content":"我最喜欢什么颜色？"}]}`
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
	if len(stub.got) != 2 || stub.got[0].Role != schema.System || stub.got[1].Content != "我最喜欢什么颜色？" {
		t.Errorf("model messages = %+v, want system + user", stub.got)
	}
}

func TestHandleChatValidation(t *testing.T) {
	h := newHandler(nil, "")
	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"empty messages", `{"messages":[]}`},
		{"last not user", `{"messages":[{"role":"assistant","content":"你好"}]}`},
		{"empty content", `{"messages":[{"role":"user","content":"  "}]}`},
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

func TestHandleStreamSendsSSEEvents(t *testing.T) {
	stub := &stubMessageModel{chunks: []*schema.Message{
		schema.AssistantMessage("你", nil),
		schema.AssistantMessage("好", nil),
		{
			Role:    schema.Assistant,
			Content: "！",
			ResponseMeta: &schema.ResponseMeta{
				FinishReason: "stop",
				Usage:        &schema.TokenUsage{PromptTokens: 3, CompletionTokens: 2, TotalTokens: 5},
			},
		},
	}}
	h := newHandler(stub, "")
	body := `{"messages":[{"role":"user","content":"打个招呼"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/stream", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); !strings.Contains(contentType, "text/event-stream") {
		t.Errorf("Content-Type = %q, want text/event-stream", contentType)
	}
	events := parseSSEEvents(t, rec.Body.String())
	if len(events) != 4 {
		t.Fatalf("got %d events, want 3 delta + 1 done: %+v", len(events), events)
	}
	if events[0].Delta != "你" || events[1].Delta != "好" || events[2].Delta != "！" {
		t.Errorf("delta events = %+v, want 你 / 好 / ！", events[:3])
	}
	done := events[3]
	if !done.Done {
		t.Fatal("last event Done = false, want true")
	}
	if done.Reply != "你好！" {
		t.Errorf("done.Reply = %q, want %q", done.Reply, "你好！")
	}
	if done.Chunks != 3 {
		t.Errorf("done.Chunks = %d, want 3", done.Chunks)
	}
	if done.Usage == nil || done.Usage.TotalTokens != 5 {
		t.Errorf("done.Usage = %+v, want total tokens 5", done.Usage)
	}
}

func TestHandleStreamReturnsSSEErrorWhenModelFails(t *testing.T) {
	stub := &stubMessageModel{streamErr: errors.New("boom")}
	h := newHandler(stub, "")
	req := httptest.NewRequest(http.MethodPost, "/api/stream", strings.NewReader(`{"messages":[{"role":"user","content":"你好"}]}`))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	events := parseSSEEvents(t, rec.Body.String())
	if len(events) != 1 || !strings.Contains(events[0].Error, "boom") {
		t.Fatalf("events = %+v, want single error event containing boom", events)
	}
}

func TestHandleStreamValidation(t *testing.T) {
	h := newHandler(nil, "")
	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"empty messages", `{"messages":[]}`},
		{"last not user", `{"messages":[{"role":"assistant","content":"你好"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/stream", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}

func TestHandleMergeDemoReturnsMergedChunks(t *testing.T) {
	h := newHandler(nil, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stream/merge-demo", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp mergeDemoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if len(resp.Chunks) != 4 {
		t.Errorf("len(resp.Chunks) = %d, want 4: %+v", len(resp.Chunks), resp.Chunks)
	}
}

func TestWithCORSAllowsLocalFilePage(t *testing.T) {
	h := newHandler(nil, "")
	req := httptest.NewRequest(http.MethodOptions, "/api/stream", nil)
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

func TestNewHandlerServesHandbookAndEndpoints(t *testing.T) {
	webDir := webRoot()
	if webDir == "" {
		t.Fatal("webRoot() = empty, want path to the web directory")
	}
	h := newHandler(nil, webDir)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "Eino") {
		t.Error("GET / body does not look like the handbook index")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET / Cache-Control = %q, want no-store", got)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/04-streaming.html", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "流式输出") {
		t.Errorf("GET /04-streaming.html = %d, want 200 with lesson page", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stream-demo.html", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /stream-demo.html status = %d, want %d", rec.Code, http.StatusOK)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/stream/merge-demo", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /api/stream/merge-demo status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func parseSSEEvents(t *testing.T, body string) []streamEvent {
	t.Helper()
	var events []streamEvent
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var event streamEvent
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			t.Fatalf("invalid SSE data %q: %v", payload, err)
		}
		events = append(events, event)
	}
	return events
}

type stubMessageModel struct {
	reply       *schema.Message
	chunks      []*schema.Message
	generateErr error
	streamErr   error
	got         []*schema.Message
}

func (s *stubMessageModel) Generate(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	s.got = in
	return s.reply, s.generateErr
}

func (s *stubMessageModel) Stream(_ context.Context, in []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	s.got = in
	if s.streamErr != nil {
		return nil, s.streamErr
	}
	return schema.StreamReaderFromArray(s.chunks), nil
}
