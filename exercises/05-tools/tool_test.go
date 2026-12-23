package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

func TestCalculatorToolSchemaAndRun(t *testing.T) {
	calcTool, err := newCalculatorTool()
	if err != nil {
		t.Fatalf("newCalculatorTool() error = %v", err)
	}

	info, err := calcTool.Info(context.Background())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}
	if info.Name != "calculator" {
		t.Errorf("info.Name = %q, want calculator", info.Name)
	}
	if info.Desc == "" {
		t.Error("info.Desc is empty, want a description for the model")
	}
	if info.ParamsOneOf == nil {
		t.Fatal("info.ParamsOneOf is nil, want inferred JSON schema")
	}
	js, err := info.ParamsOneOf.ToJSONSchema()
	if err != nil {
		t.Fatalf("ToJSONSchema() error = %v", err)
	}
	raw, err := json.Marshal(js)
	if err != nil {
		t.Fatalf("marshal schema error = %v", err)
	}
	schemaText := string(raw)
	for _, want := range []string{`"a"`, `"b"`, `"op"`, `"required"`, `"enum"`, `"add"`, `"divide"`} {
		if !strings.Contains(schemaText, want) {
			t.Errorf("inferred schema missing %s: %s", want, schemaText)
		}
	}

	cases := []struct {
		name string
		args string
		want string
	}{
		{"add", `{"a":2,"b":3,"op":"add"}`, "5"},
		{"subtract", `{"a":2,"b":3,"op":"subtract"}`, "-1"},
		{"multiply", `{"a":23,"b":47,"op":"multiply"}`, "1081"},
		{"divide", `{"a":7,"b":2,"op":"divide"}`, "3.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := calcTool.InvokableRun(context.Background(), tc.args)
			if err != nil {
				t.Fatalf("InvokableRun() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("InvokableRun() = %q, want %q", got, tc.want)
			}
		})
	}

	errorCases := []struct {
		name string
		args string
	}{
		{"divide by zero", `{"a":1,"b":0,"op":"divide"}`},
		{"unsupported op", `{"a":1,"b":2,"op":"power"}`},
		{"invalid json", `{"a":`},
	}
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := calcTool.InvokableRun(context.Background(), tc.args); err == nil {
				t.Fatal("InvokableRun() error = nil, want error")
			}
		})
	}
}

func TestBindToolUsesWithTools(t *testing.T) {
	base := &stubChatModel{}
	calcTool, err := newCalculatorTool()
	if err != nil {
		t.Fatalf("newCalculatorTool() error = %v", err)
	}

	bound, err := bindTool(context.Background(), base, calcTool)
	if err != nil {
		t.Fatalf("bindTool() error = %v", err)
	}
	if bound == nil {
		t.Fatal("bindTool() returned nil model")
	}
	if bound == base {
		t.Error("bindTool() returned the same model instance, want a new one from WithTools")
	}
	if len(base.boundTools) != 0 {
		t.Errorf("base.boundTools = %+v, want untouched", base.boundTools)
	}
	stubBound, ok := bound.(*stubChatModel)
	if !ok {
		t.Fatalf("bound model type = %T, want *stubChatModel", bound)
	}
	if len(stubBound.boundTools) != 1 || stubBound.boundTools[0].Name != "calculator" {
		t.Errorf("boundTools = %+v, want single calculator tool", stubBound.boundTools)
	}

	base.withToolsErr = errors.New("boom")
	if _, err := bindTool(context.Background(), base, calcTool); err == nil {
		t.Fatal("bindTool() error = nil, want WithTools error")
	}
}

func TestRunWithToolsHandlesMultipleCalls(t *testing.T) {
	calcTool, err := newCalculatorTool()
	if err != nil {
		t.Fatalf("newCalculatorTool() error = %v", err)
	}
	tools := map[string]tool.InvokableTool{"calculator": calcTool}

	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("", []schema.ToolCall{
			{ID: "call_1", Type: "function", Function: schema.FunctionCall{Name: "calculator", Arguments: `{"a":1,"b":2,"op":"add"}`}},
			{ID: "call_2", Type: "function", Function: schema.FunctionCall{Name: "calculator", Arguments: `{"a":3,"b":4,"op":"multiply"}`}},
		}),
		schema.AssistantMessage("答案是 3 和 12。", nil),
	}}
	input := []*schema.Message{schema.UserMessage("算一下")}

	result, err := runWithTools(context.Background(), stub, tools, input)
	if err != nil {
		t.Fatalf("runWithTools() error = %v", err)
	}
	if result.Reply != "答案是 3 和 12。" {
		t.Errorf("result.Reply = %q, want final reply", result.Reply)
	}
	if result.Rounds != 2 {
		t.Errorf("result.Rounds = %d, want 2", result.Rounds)
	}
	if len(result.ToolCalls) != 2 {
		t.Fatalf("len(result.ToolCalls) = %d, want 2", len(result.ToolCalls))
	}
	if result.ToolCalls[0].Result != "3" || result.ToolCalls[1].Result != "12" {
		t.Errorf("tool results = %+v, want 3 and 12", result.ToolCalls)
	}
	if len(input) != 1 {
		t.Errorf("input slice was mutated: len = %d, want 1", len(input))
	}

	if len(stub.got) != 2 {
		t.Fatalf("Generate calls = %d, want 2", len(stub.got))
	}
	second := stub.got[1]
	if len(second) != 4 {
		t.Fatalf("second request messages = %d, want 4 (user, assistant, 2 tool)", len(second))
	}
	if second[1].Role != schema.Assistant || len(second[1].ToolCalls) != 2 {
		t.Errorf("second[1] = %+v, want assistant message with 2 tool calls", second[1])
	}
	for i, wantID := range []string{"call_1", "call_2"} {
		msg := second[2+i]
		if msg.Role != schema.Tool || msg.ToolCallID != wantID || msg.ToolName != "calculator" {
			t.Errorf("second[%d] = %+v, want tool message with id %s", 2+i, msg, wantID)
		}
	}
}

func TestRunWithToolsPassesCallTimeToolsOption(t *testing.T) {
	calcTool, err := newCalculatorTool()
	if err != nil {
		t.Fatalf("newCalculatorTool() error = %v", err)
	}
	info, err := calcTool.Info(context.Background())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}
	tools := map[string]tool.InvokableTool{"calculator": calcTool}
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("好的。", nil),
	}}

	// 不在模型实例上绑定工具，而是通过调用期选项 model.WithTools 传入。
	_, err = runWithTools(
		context.Background(),
		stub,
		tools,
		[]*schema.Message{schema.UserMessage("你好")},
		model.WithTools([]*schema.ToolInfo{info}),
	)
	if err != nil {
		t.Fatalf("runWithTools() error = %v", err)
	}
	if len(stub.gotOpts) != 1 {
		t.Fatalf("recorded options = %d, want 1 Generate call", len(stub.gotOpts))
	}
	common := model.GetCommonOptions(nil, stub.gotOpts[0]...)
	if len(common.Tools) != 1 || common.Tools[0].Name != "calculator" {
		t.Fatalf("call-time options.Tools = %+v, want calculator", common.Tools)
	}

	// model.WithTools(nil) 会被规范化为非 nil 的空切片，用于临时不提供工具。
	empty := model.GetCommonOptions(nil, model.WithTools(nil))
	if empty.Tools == nil || len(empty.Tools) != 0 {
		t.Errorf("WithTools(nil).Tools = %#v, want non-nil empty slice", empty.Tools)
	}
}

func TestRunWithToolsErrors(t *testing.T) {
	calcTool, err := newCalculatorTool()
	if err != nil {
		t.Fatalf("newCalculatorTool() error = %v", err)
	}
	tools := map[string]tool.InvokableTool{"calculator": calcTool}

	t.Run("unknown tool", func(t *testing.T) {
		stub := &stubChatModel{replies: []*schema.Message{
			schema.AssistantMessage("", []schema.ToolCall{
				{ID: "call_1", Type: "function", Function: schema.FunctionCall{Name: "unknown", Arguments: `{}`}},
			}),
		}}
		if _, err := runWithTools(context.Background(), stub, tools, []*schema.Message{schema.UserMessage("hi")}); err == nil {
			t.Fatal("runWithTools() error = nil, want unknown tool error")
		}
	})

	t.Run("tool error", func(t *testing.T) {
		stub := &stubChatModel{replies: []*schema.Message{
			schema.AssistantMessage("", []schema.ToolCall{
				{ID: "call_1", Type: "function", Function: schema.FunctionCall{Name: "calculator", Arguments: `{"a":1,"b":0,"op":"divide"}`}},
			}),
		}}
		if _, err := runWithTools(context.Background(), stub, tools, []*schema.Message{schema.UserMessage("hi")}); err == nil {
			t.Fatal("runWithTools() error = nil, want tool execution error")
		}
	})

	t.Run("max rounds", func(t *testing.T) {
		replies := make([]*schema.Message, maxToolRounds)
		for i := range replies {
			replies[i] = schema.AssistantMessage("", []schema.ToolCall{
				{ID: "call", Type: "function", Function: schema.FunctionCall{Name: "calculator", Arguments: `{"a":1,"b":1,"op":"add"}`}},
			})
		}
		stub := &stubChatModel{replies: replies}
		if _, err := runWithTools(context.Background(), stub, tools, []*schema.Message{schema.UserMessage("hi")}); err == nil {
			t.Fatal("runWithTools() error = nil, want max rounds error")
		}
		if len(stub.got) != maxToolRounds {
			t.Errorf("Generate calls = %d, want %d", len(stub.got), maxToolRounds)
		}
	})

	t.Run("model error", func(t *testing.T) {
		stub := &stubChatModel{err: errors.New("boom")}
		if _, err := runWithTools(context.Background(), stub, tools, []*schema.Message{schema.UserMessage("hi")}); err == nil {
			t.Fatal("runWithTools() error = nil, want model error")
		}
	})
}

// stubChatModel 是测试用的 ToolCallingChatModel：
// 按 replies 顺序返回消息，并记录每次 Generate 收到的消息与 WithTools 绑定的工具。
type stubChatModel struct {
	replies      []*schema.Message
	err          error
	withToolsErr error
	boundTools   []*schema.ToolInfo
	got          [][]*schema.Message
	gotOpts      [][]model.Option
}

func (s *stubChatModel) Generate(_ context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	s.got = append(s.got, append([]*schema.Message(nil), in...))
	s.gotOpts = append(s.gotOpts, opts)
	if s.err != nil {
		return nil, s.err
	}
	idx := len(s.got) - 1
	if idx >= len(s.replies) {
		return nil, errors.New("unexpected extra Generate call")
	}
	return s.replies[idx], nil
}

func (s *stubChatModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, errors.New("Stream not implemented in stub")
}

func (s *stubChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if s.withToolsErr != nil {
		return nil, s.withToolsErr
	}
	copied := *s
	copied.got = nil
	copied.gotOpts = nil
	copied.boundTools = append([]*schema.ToolInfo(nil), tools...)
	return &copied, nil
}
