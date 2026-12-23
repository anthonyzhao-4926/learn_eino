package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

func newTestTools(t *testing.T) (map[string]tool.InvokableTool, []*schema.ToolInfo) {
	t.Helper()
	charTool, err := newCharCountTool()
	if err != nil {
		t.Fatalf("newCharCountTool() error = %v", err)
	}
	info, err := charTool.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}
	return map[string]tool.InvokableTool{info.Name: charTool}, []*schema.ToolInfo{info}
}

func TestHandleChatAppliesOptionsAndToolLoop(t *testing.T) {
	tools, infos := newTestTools(t)
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("", []schema.ToolCall{{
			ID:       "call_1",
			Type:     "function",
			Function: schema.FunctionCall{Name: "char_count", Arguments: `{"text":"Eino"}`},
		}}),
		schema.AssistantMessage("Eino 有 4 个字符。", nil),
	}}
	h := newHandler(stub, nil, tools, infos, "")

	body := `{
		"messages": [{"role": "user", "content": "Eino 有几个字符？"}],
		"options": {
			"temperature": 0.2,
			"max_tokens": 128,
			"top_p": 0.9,
			"stop": ["\n\n"],
			"tool_choice": "forced",
			"extra_fields": {"custom_flag": "demo"}
		}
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
	if resp.Reply != "Eino 有 4 个字符。" {
		t.Errorf("resp.Reply = %q, want final reply", resp.Reply)
	}
	if resp.Rounds != 2 {
		t.Errorf("resp.Rounds = %d, want 2", resp.Rounds)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "char_count" || resp.ToolCalls[0].Result != "4" {
		t.Errorf("resp.ToolCalls = %+v, want char_count result 4", resp.ToolCalls)
	}
	if resp.EffectiveOptions.Temperature == nil || *resp.EffectiveOptions.Temperature != 0.2 {
		t.Errorf("effective temperature = %v, want 0.2", resp.EffectiveOptions.Temperature)
	}
	if resp.EffectiveOptions.MaxTokens == nil || *resp.EffectiveOptions.MaxTokens != 128 {
		t.Errorf("effective max_tokens = %v, want 128", resp.EffectiveOptions.MaxTokens)
	}
	if resp.EffectiveOptions.ToolChoice != "forced" {
		t.Errorf("effective tool_choice = %q, want forced", resp.EffectiveOptions.ToolChoice)
	}
	if len(resp.EffectiveOptions.Tools) != 1 || resp.EffectiveOptions.Tools[0] != "char_count" {
		t.Errorf("effective tools = %+v, want char_count", resp.EffectiveOptions.Tools)
	}
	if resp.EffectiveOptions.ExtraFields["custom_flag"] != "demo" {
		t.Errorf("effective extra_fields = %+v, want custom_flag=demo", resp.EffectiveOptions.ExtraFields)
	}

	if len(stub.gotOpts) != 2 {
		t.Fatalf("Generate calls = %d, want 2", len(stub.gotOpts))
	}
	first := model.GetCommonOptions(nil, stub.gotOpts[0]...)
	if first.Temperature == nil || *first.Temperature != 0.2 || first.MaxTokens == nil || *first.MaxTokens != 128 {
		t.Errorf("first round options = %+v, want temperature=0.2 max_tokens=128", first)
	}
	if first.ToolChoice == nil || *first.ToolChoice != schema.ToolChoiceForced {
		t.Errorf("first round ToolChoice = %v, want forced", first.ToolChoice)
	}
	if len(first.Tools) != 1 || first.Tools[0].Name != "char_count" {
		t.Errorf("first round Tools = %+v, want char_count", first.Tools)
	}
	second := model.GetCommonOptions(nil, stub.gotOpts[1]...)
	if second.ToolChoice == nil || *second.ToolChoice != schema.ToolChoiceAllowed {
		t.Errorf("second round ToolChoice = %v, want allowed", second.ToolChoice)
	}
	if second.MaxTokens == nil || *second.MaxTokens != 128 {
		t.Errorf("second round MaxTokens = %v, want 128 (options still forwarded)", second.MaxTokens)
	}
	if len(stub.got[1]) != 4 {
		t.Fatalf("second request messages = %d, want 4", len(stub.got[1]))
	}
	toolMsg := stub.got[1][3]
	if toolMsg.Role != schema.Tool || toolMsg.ToolCallID != "call_1" || toolMsg.Content != "4" {
		t.Errorf("tool message = %+v, want ToolMessage(call_1, 4)", toolMsg)
	}
}

func TestHandleChatForbiddenToolChoice(t *testing.T) {
	tools, infos := newTestTools(t)
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("不调用工具，直接回答。", nil),
	}}
	h := newHandler(stub, nil, tools, infos, "")

	body := `{"messages":[{"role":"user","content":"你好"}],"options":{"tool_choice":"forbidden"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	common := model.GetCommonOptions(nil, stub.gotOpts[0]...)
	if common.ToolChoice == nil || *common.ToolChoice != schema.ToolChoiceForbidden {
		t.Errorf("ToolChoice = %v, want forbidden", common.ToolChoice)
	}
}

func TestHandleChatValidation(t *testing.T) {
	tools, infos := newTestTools(t)
	h := newHandler(nil, nil, tools, infos, "")
	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"empty messages", `{"messages":[]}`},
		{"last not user", `{"messages":[{"role":"assistant","content":"你好"}]}`},
		{"empty content", `{"messages":[{"role":"user","content":"  "}]}`},
		{"unsupported role", `{"messages":[{"role":"tool","content":"结果"}]}`},
		{"temperature out of range", `{"messages":[{"role":"user","content":"hi"}],"options":{"temperature":3}}`},
		{"max tokens zero", `{"messages":[{"role":"user","content":"hi"}],"options":{"max_tokens":0}}`},
		{"max tokens too large", `{"messages":[{"role":"user","content":"hi"}],"options":{"max_tokens":9000}}`},
		{"top p out of range", `{"messages":[{"role":"user","content":"hi"}],"options":{"top_p":1.5}}`},
		{"invalid tool choice", `{"messages":[{"role":"user","content":"hi"}],"options":{"tool_choice":"auto"}}`},
		{"empty stop", `{"messages":[{"role":"user","content":"hi"}],"options":{"stop":[""]}}`},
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

func TestHandleAgentic(t *testing.T) {
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("AgenticModel 用 AgenticMessage 表示消息。", nil),
	}}
	h := newHandler(nil, newAgenticAdapter(stub), nil, nil, "")

	body := `{"prompt":"介绍一下 AgenticModel","options":{"temperature":0.1,"max_tokens":64}}`
	req := httptest.NewRequest(http.MethodPost, "/api/agentic", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp agenticResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if resp.Reply != "AgenticModel 用 AgenticMessage 表示消息。" {
		t.Errorf("resp.Reply = %q, want agentic reply", resp.Reply)
	}
	common := model.GetCommonOptions(nil, stub.gotOpts[0]...)
	if common.Temperature == nil || *common.Temperature != 0.1 {
		t.Errorf("Temperature = %v, want 0.1", common.Temperature)
	}
	if common.MaxTokens == nil || *common.MaxTokens != 64 {
		t.Errorf("MaxTokens = %v, want 64", common.MaxTokens)
	}
	if len(stub.got[0]) != 2 || stub.got[0][0].Role != schema.System || stub.got[0][1].Role != schema.User {
		t.Errorf("converted messages = %+v, want system + user", stub.got[0])
	}
}

func TestHandleAgenticValidation(t *testing.T) {
	h := newHandler(nil, newAgenticAdapter(&stubChatModel{}), nil, nil, "")
	cases := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"empty prompt", `{"prompt":"   "}`},
		{"too long prompt", `{"prompt":"` + strings.Repeat("字", maxPromptRunes+1) + `"}`},
		{"tool choice without tools", `{"prompt":"hi","options":{"tool_choice":"forced"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/agentic", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}

func TestHandleChatReturnsErrorWhenToolFails(t *testing.T) {
	tools, infos := newTestTools(t)
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("", []schema.ToolCall{{
			ID:       "call_1",
			Type:     "function",
			Function: schema.FunctionCall{Name: "unknown_tool", Arguments: `{}`},
		}}),
	}}
	h := newHandler(stub, nil, tools, infos, "")

	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(`{"messages":[{"role":"user","content":"调用工具"}]}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadGateway, rec.Body.String())
	}
	var resp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response is not valid JSON: %v; body = %s", err, rec.Body.String())
	}
	if !strings.Contains(resp.Error, "unknown_tool") {
		t.Errorf("resp.Error = %q, want mention of unknown_tool", resp.Error)
	}
}

func TestWithCORSAllowsLocalFilePage(t *testing.T) {
	h := newHandler(nil, nil, nil, nil, "")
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
	h := newHandler(nil, nil, nil, nil, webDir)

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
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/06-model-advanced.html", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Model 组件进阶") {
		t.Errorf("GET /06-model-advanced.html = %d, want 200 with lesson page", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/model-demo.html", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /model-demo.html status = %d, want %d", rec.Code, http.StatusOK)
	}
}
