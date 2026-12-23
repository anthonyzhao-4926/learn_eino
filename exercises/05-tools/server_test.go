package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

func TestHandleChatRunsToolLoop(t *testing.T) {
	calcTool, err := newCalculatorTool()
	if err != nil {
		t.Fatalf("newCalculatorTool() error = %v", err)
	}
	tools := map[string]tool.InvokableTool{"calculator": calcTool}
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("", []schema.ToolCall{
			{ID: "call_1", Type: "function", Function: schema.FunctionCall{Name: "calculator", Arguments: `{"a":23,"b":47,"op":"multiply"}`}},
		}),
		schema.AssistantMessage("23 乘 47 等于 1081。", nil),
	}}
	h := newHandler(stub, tools, "")

	body := `{"messages":[{"role":"user","content":"23 乘 47 等于多少？"}]}`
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
	if resp.Reply != "23 乘 47 等于 1081。" {
		t.Errorf("resp.Reply = %q, want final reply", resp.Reply)
	}
	if resp.Rounds != 2 {
		t.Errorf("resp.Rounds = %d, want 2", resp.Rounds)
	}
	if len(resp.ToolCalls) != 1 {
		t.Fatalf("len(resp.ToolCalls) = %d, want 1", len(resp.ToolCalls))
	}
	call := resp.ToolCalls[0]
	if call.Name != "calculator" || call.Arguments != `{"a":23,"b":47,"op":"multiply"}` || call.Result != "1081" {
		t.Errorf("tool call trace = %+v, want calculator with result 1081", call)
	}

	if len(stub.got) != 2 {
		t.Fatalf("Generate calls = %d, want 2", len(stub.got))
	}
	second := stub.got[1]
	if len(second) != 4 {
		t.Fatalf("second request messages = %d, want 4", len(second))
	}
	if second[0].Role != schema.System || second[1].Role != schema.User || second[2].Role != schema.Assistant {
		t.Errorf("request roles = %s / %s / %s, want system / user / assistant", second[0].Role, second[1].Role, second[2].Role)
	}
	if len(second[2].ToolCalls) != 1 || second[2].ToolCalls[0].ID != "call_1" {
		t.Errorf("assistant ToolCalls = %+v, want call_1", second[2].ToolCalls)
	}
	toolMsg := second[3]
	if toolMsg.Role != schema.Tool || toolMsg.ToolCallID != "call_1" || toolMsg.ToolName != "calculator" || toolMsg.Content != "1081" {
		t.Errorf("tool message = %+v, want ToolMessage(call_1, 1081)", toolMsg)
	}
}

func TestHandleChatWithoutToolCall(t *testing.T) {
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("Eino 是一个 Go 的 LLM 应用开发框架。", nil),
	}}
	h := newHandler(stub, nil, "")

	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(`{"messages":[{"role":"user","content":"Eino 是什么？"}]}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp chatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if resp.Reply == "" {
		t.Error("resp.Reply is empty, want non-empty reply")
	}
	if resp.Rounds != 1 {
		t.Errorf("resp.Rounds = %d, want 1", resp.Rounds)
	}
	if len(resp.ToolCalls) != 0 {
		t.Errorf("resp.ToolCalls = %+v, want none", resp.ToolCalls)
	}
}

func TestHandleChatValidation(t *testing.T) {
	h := newHandler(nil, nil, "")
	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"empty messages", `{"messages":[]}`},
		{"last not user", `{"messages":[{"role":"assistant","content":"你好"}]}`},
		{"empty content", `{"messages":[{"role":"user","content":"  "}]}`},
		{"unsupported role", `{"messages":[{"role":"tool","content":"结果"}]}`},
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

func TestHandleChatReturnsErrorWhenToolFails(t *testing.T) {
	calcTool, err := newCalculatorTool()
	if err != nil {
		t.Fatalf("newCalculatorTool() error = %v", err)
	}
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("", []schema.ToolCall{
			{ID: "call_1", Type: "function", Function: schema.FunctionCall{Name: "calculator", Arguments: `{"a":1,"b":0,"op":"divide"}`}},
		}),
	}}
	h := newHandler(stub, map[string]tool.InvokableTool{"calculator": calcTool}, "")

	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(`{"messages":[{"role":"user","content":"1 除以 0"}]}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadGateway, rec.Body.String())
	}
	var resp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if !strings.Contains(resp.Error, "calculator") {
		t.Errorf("resp.Error = %q, want mention of calculator", resp.Error)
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
}

func TestNewHandlerServesHandbookAndEndpoints(t *testing.T) {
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
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET / Cache-Control = %q, want no-store", got)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/05-tools.html", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "工具调用") {
		t.Errorf("GET /05-tools.html = %d, want 200 with lesson page", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tool-demo.html", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /tool-demo.html status = %d, want %d", rec.Code, http.StatusOK)
	}
}
