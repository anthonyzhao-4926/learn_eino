package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func TestResilientModelRetriesThenSucceeds(t *testing.T) {
	attempts := 0
	primaryModel := &funcChatModel{generate: func(_ context.Context, _ []*schema.Message, opts ...model.Option) (*schema.Message, error) {
		attempts++
		if attempts < 3 {
			return nil, errors.New("transient error")
		}
		return schema.AssistantMessage("ok after retry", nil), nil
	}}
	r := newResilientChatModel(primaryModel, nil, 2, 0)
	msg, err := r.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if msg.Content != "ok after retry" {
		t.Errorf("msg.Content = %q, want ok after retry", msg.Content)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3 (1 initial + 2 retries)", attempts)
	}
}

func TestResilientModelFailsOverAfterRetriesExhausted(t *testing.T) {
	primaryErr := errors.New("primary down")
	primaryCalls := 0
	primary := &funcChatModel{generate: func(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
		primaryCalls++
		return nil, primaryErr
	}}
	fallbackCalls := 0
	fallback := &funcChatModel{generate: func(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
		fallbackCalls++
		return schema.AssistantMessage("from fallback", nil), nil
	}}

	r := newResilientChatModel(primary, fallback, 2, 0)
	msg, err := r.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if msg.Content != "from fallback" {
		t.Errorf("msg.Content = %q, want from fallback", msg.Content)
	}
	if primaryCalls != 3 {
		t.Errorf("primaryCalls = %d, want 3 (1 initial + 2 retries)", primaryCalls)
	}
	if fallbackCalls != 1 {
		t.Errorf("fallbackCalls = %d, want 1", fallbackCalls)
	}
}

func TestResilientModelReturnsBothErrors(t *testing.T) {
	primaryErr := errors.New("primary down")
	fallbackErr := errors.New("fallback down")
	primary := &funcChatModel{generate: func(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
		return nil, primaryErr
	}}
	fallback := &funcChatModel{generate: func(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
		return nil, fallbackErr
	}}

	r := newResilientChatModel(primary, fallback, 1, 0)
	_, err := r.Generate(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err == nil {
		t.Fatal("Generate() error = nil, want error")
	}
	if !errors.Is(err, primaryErr) || !errors.Is(err, fallbackErr) {
		t.Errorf("error = %v, want both primaryErr and fallbackErr", err)
	}
}

func TestResilientModelStopsWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	primary := &funcChatModel{generate: func(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
		calls++
		return nil, ctx.Err()
	}}

	r := newResilientChatModel(primary, nil, 3, 10*time.Millisecond)
	_, err := r.Generate(ctx, []*schema.Message{schema.UserMessage("hi")})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Generate() error = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1 (no retry after cancellation)", calls)
	}
}

func TestResilientModelStreamRetriesAndForwardsOptions(t *testing.T) {
	var gotOpts []model.Option
	calls := 0
	primary := &funcChatModel{stream: func(_ context.Context, _ []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		calls++
		gotOpts = opts
		if calls == 1 {
			return nil, errors.New("stream open failed")
		}
		return schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("stream ok", nil)}), nil
	}}

	r := newResilientChatModel(primary, nil, 1, 0)
	sr, err := r.Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")}, model.WithTemperature(0.3))
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	defer sr.Close()
	chunk, err := sr.Recv()
	if err != nil {
		t.Fatalf("Recv() error = %v", err)
	}
	if chunk.Content != "stream ok" {
		t.Errorf("chunk.Content = %q, want stream ok", chunk.Content)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
	common := model.GetCommonOptions(nil, gotOpts...)
	if common.Temperature == nil || *common.Temperature != 0.3 {
		t.Errorf("forwarded Temperature = %v, want 0.3", common.Temperature)
	}
}

type funcChatModel struct {
	generate func(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error)
	stream   func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error)
}

func (f *funcChatModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if f.generate == nil {
		return nil, errors.New("generate not implemented")
	}
	return f.generate(ctx, in, opts...)
}

func (f *funcChatModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if f.stream == nil {
		return nil, errors.New("stream not implemented")
	}
	return f.stream(ctx, in, opts...)
}
