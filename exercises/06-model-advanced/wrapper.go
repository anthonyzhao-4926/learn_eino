package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const maxBackoff = 10 * time.Second

// resilientChatModel 是包在模型外面的一层封装：先对主模型按次数重试，
// 仍然失败时切换到备用模型。它只依赖 BaseChatModel 接口，所以任何模型都能包。
type resilientChatModel struct {
	primary     model.BaseChatModel
	fallback    model.BaseChatModel
	maxRetries  int
	baseDelay   time.Duration
	shouldRetry func(ctx context.Context, err error) bool
}

var _ model.BaseChatModel = (*resilientChatModel)(nil)

func newResilientChatModel(primary, fallback model.BaseChatModel, maxRetries int, baseDelay time.Duration) *resilientChatModel {
	if maxRetries < 0 {
		maxRetries = 0
	}
	if baseDelay < 0 {
		baseDelay = 0
	}
	return &resilientChatModel{
		primary:    primary,
		fallback:   fallback,
		maxRetries: maxRetries,
		baseDelay:  baseDelay,
		shouldRetry: func(ctx context.Context, err error) bool {
			if err == nil {
				return false
			}
			// 调用方已经取消或超时，不再重试。
			return ctx.Err() == nil
		},
	}
}

func (r *resilientChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if r.primary == nil {
		return nil, errors.New("resilientChatModel: primary model is nil")
	}
	msg, err := r.generateWithRetry(ctx, r.primary, input, opts...)
	if err == nil {
		return msg, nil
	}
	if r.fallback == nil || ctx.Err() != nil {
		return nil, fmt.Errorf("主模型调用失败: %w", err)
	}
	fallbackMsg, fallbackErr := r.generateWithRetry(ctx, r.fallback, input, opts...)
	if fallbackErr == nil {
		return fallbackMsg, nil
	}
	return nil, fmt.Errorf("主模型失败: %w；备用模型也失败: %w", err, fallbackErr)
}

func (r *resilientChatModel) generateWithRetry(
	ctx context.Context,
	target model.BaseChatModel,
	input []*schema.Message,
	opts ...model.Option,
) (*schema.Message, error) {
	var lastErr error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		if attempt > 0 {
			if err := sleepContext(ctx, r.backoff(attempt)); err != nil {
				return nil, err
			}
		}
		msg, err := target.Generate(ctx, input, opts...)
		if err == nil {
			return msg, nil
		}
		lastErr = err
		if !r.canRetry(ctx, err) {
			break
		}
	}
	return nil, lastErr
}

func (r *resilientChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if r.primary == nil {
		return nil, errors.New("resilientChatModel: primary model is nil")
	}
	reader, err := r.streamWithRetry(ctx, r.primary, input, opts...)
	if err == nil {
		return reader, nil
	}
	if r.fallback == nil || ctx.Err() != nil {
		return nil, fmt.Errorf("主模型调用失败: %w", err)
	}
	fallbackReader, fallbackErr := r.streamWithRetry(ctx, r.fallback, input, opts...)
	if fallbackErr == nil {
		return fallbackReader, nil
	}
	return nil, fmt.Errorf("主模型失败: %w；备用模型也失败: %w", err, fallbackErr)
}

// streamWithRetry 只在 Stream 建立失败时重试；流中途出错需要像 ADK 那样
// 先 Copy 一份检查完整结果，本课保持最小实现。
func (r *resilientChatModel) streamWithRetry(
	ctx context.Context,
	target model.BaseChatModel,
	input []*schema.Message,
	opts ...model.Option,
) (*schema.StreamReader[*schema.Message], error) {
	var lastErr error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		if attempt > 0 {
			if err := sleepContext(ctx, r.backoff(attempt)); err != nil {
				return nil, err
			}
		}
		reader, err := target.Stream(ctx, input, opts...)
		if err == nil {
			return reader, nil
		}
		lastErr = err
		if !r.canRetry(ctx, err) {
			break
		}
	}
	return nil, lastErr
}

func (r *resilientChatModel) canRetry(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	if r.shouldRetry == nil {
		return true
	}
	return r.shouldRetry(ctx, err)
}

func (r *resilientChatModel) backoff(attempt int) time.Duration {
	if r.baseDelay <= 0 {
		return 0
	}
	if attempt < 1 {
		attempt = 1
	}
	delay := r.baseDelay << (attempt - 1)
	if delay <= 0 || delay > maxBackoff {
		return maxBackoff
	}
	return delay
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
