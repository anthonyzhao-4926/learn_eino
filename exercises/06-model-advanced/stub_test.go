package main

import (
	"context"
	"errors"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type stubChatModel struct {
	replies  []*schema.Message
	err      error
	streamFn func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error)
	calls    int
	got      [][]*schema.Message
	gotOpts  [][]model.Option
}

func (s *stubChatModel) Generate(_ context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	s.calls++
	s.got = append(s.got, append([]*schema.Message(nil), in...))
	s.gotOpts = append(s.gotOpts, append([]model.Option(nil), opts...))
	if s.err != nil {
		return nil, s.err
	}
	idx := s.calls - 1
	if idx >= len(s.replies) {
		return nil, errors.New("unexpected extra Generate call")
	}
	return s.replies[idx], nil
}

func (s *stubChatModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	s.calls++
	if s.streamFn != nil {
		return s.streamFn(ctx, in, opts...)
	}
	return nil, errors.New("Stream not implemented in stub")
}
