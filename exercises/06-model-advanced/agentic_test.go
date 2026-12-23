package main

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func TestRunAgenticConvertsMessages(t *testing.T) {
	stub := &stubChatModel{replies: []*schema.Message{
		schema.AssistantMessage("AgenticModel 使用 AgenticMessage。", nil),
	}}
	adapter := newAgenticAdapter(stub)

	reply, err := runAgentic(context.Background(), adapter, "介绍一下 AgenticModel", model.WithTemperature(0.1))
	if err != nil {
		t.Fatalf("runAgentic() error = %v", err)
	}
	if reply != "AgenticModel 使用 AgenticMessage。" {
		t.Errorf("reply = %q, want agentic reply", reply)
	}
	if stub.calls != 1 {
		t.Fatalf("calls = %d, want 1", stub.calls)
	}
	if len(stub.got[0]) != 2 {
		t.Fatalf("inner got %d messages, want 2", len(stub.got[0]))
	}
	if stub.got[0][0].Role != schema.System || stub.got[0][0].Content != agenticSystemPrompt {
		t.Errorf("first inner message = %+v, want system prompt", stub.got[0][0])
	}
	if stub.got[0][1].Role != schema.User || stub.got[0][1].Content != "介绍一下 AgenticModel" {
		t.Errorf("second inner message = %+v, want user prompt", stub.got[0][1])
	}
	common := model.GetCommonOptions(nil, stub.gotOpts[0]...)
	if common.Temperature == nil || *common.Temperature != 0.1 {
		t.Errorf("forwarded Temperature = %v, want 0.1", common.Temperature)
	}
}

func TestAgenticAdapterStreamAndErrors(t *testing.T) {
	stub := &stubChatModel{streamFn: func(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		return schema.StreamReaderFromArray([]*schema.Message{
			schema.AssistantMessage("你", nil),
			schema.AssistantMessage("", nil),
			schema.AssistantMessage("好", nil),
		}), nil
	}}
	adapter := newAgenticAdapter(stub)
	sr, err := adapter.Stream(context.Background(), []*schema.AgenticMessage{
		schema.UserAgenticMessage("打个招呼"),
	})
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	defer sr.Close()
	var got string
	for {
		msg, err := sr.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("Recv() error = %v", err)
		}
		got += agenticText(msg)
	}
	if got != "你好" {
		t.Errorf("streamed text = %q, want 你好", got)
	}

	if _, err := adapter.Generate(context.Background(), nil); err == nil {
		t.Error("Generate(nil) error = nil, want error")
	}

	stubErr := &stubChatModel{err: errors.New("boom"), replies: []*schema.Message{schema.AssistantMessage("ok", nil)}}
	if _, err := newAgenticAdapter(stubErr).Generate(context.Background(), []*schema.AgenticMessage{schema.UserAgenticMessage("hi")}); err == nil {
		t.Error("Generate() error = nil, want inner model error")
	}
}
