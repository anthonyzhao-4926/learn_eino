package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// agenticAdapter 把消息式的 BaseChatModel 适配成 AgenticModel。
// 真实的 provider 级 AgenticModel 会直接处理 AgenticMessage 里的
// FunctionToolCall / FunctionToolResult 等内容块；DeepSeek 组件当前实现的是
// ToolCallingChatModel，这里用一个最小适配器演示 AgenticModel 的接口与消息形态。
type agenticAdapter struct {
	inner model.BaseChatModel
}

var _ model.AgenticModel = (*agenticAdapter)(nil)

func newAgenticAdapter(inner model.BaseChatModel) model.AgenticModel {
	return &agenticAdapter{inner: inner}
}

func (a *agenticAdapter) Generate(
	ctx context.Context,
	input []*schema.AgenticMessage,
	opts ...model.Option,
) (*schema.AgenticMessage, error) {
	msgs, err := agenticInputToMessages(input)
	if err != nil {
		return nil, err
	}
	reply, err := a.inner.Generate(ctx, msgs, opts...)
	if err != nil {
		return nil, fmt.Errorf("调用模型失败: %w", err)
	}
	if reply == nil {
		return nil, errors.New("模型返回了空消息")
	}
	return &schema.AgenticMessage{
		Role: schema.AgenticRoleTypeAssistant,
		ContentBlocks: []*schema.ContentBlock{
			schema.NewContentBlock(&schema.AssistantGenText{Text: reply.Content}),
		},
	}, nil
}

func (a *agenticAdapter) Stream(
	ctx context.Context,
	input []*schema.AgenticMessage,
	opts ...model.Option,
) (*schema.StreamReader[*schema.AgenticMessage], error) {
	msgs, err := agenticInputToMessages(input)
	if err != nil {
		return nil, err
	}
	sr, err := a.inner.Stream(ctx, msgs, opts...)
	if err != nil {
		return nil, fmt.Errorf("调用模型失败: %w", err)
	}
	return schema.StreamReaderWithConvert(sr, func(chunk *schema.Message) (*schema.AgenticMessage, error) {
		if chunk == nil || chunk.Content == "" {
			return nil, schema.ErrNoValue
		}
		return &schema.AgenticMessage{
			Role: schema.AgenticRoleTypeAssistant,
			ContentBlocks: []*schema.ContentBlock{
				schema.NewContentBlock(&schema.AssistantGenText{Text: chunk.Content}),
			},
		}, nil
	}), nil
}

func runAgentic(
	ctx context.Context,
	agenticModel model.AgenticModel,
	prompt string,
	opts ...model.Option,
) (string, error) {
	if agenticModel == nil {
		return "", errors.New("agentic model is nil")
	}
	input := []*schema.AgenticMessage{
		schema.SystemAgenticMessage(agenticSystemPrompt),
		schema.UserAgenticMessage(prompt),
	}
	out, err := agenticModel.Generate(ctx, input, opts...)
	if err != nil {
		return "", fmt.Errorf("调用 agentic 模型失败: %w", err)
	}
	if out == nil {
		return "", errors.New("模型返回了空消息")
	}
	reply := strings.TrimSpace(agenticText(out))
	if reply == "" {
		return "", errors.New("模型回复中没有文本块")
	}
	return reply, nil
}

func agenticInputToMessages(input []*schema.AgenticMessage) ([]*schema.Message, error) {
	if len(input) == 0 {
		return nil, errors.New("agentic 消息不能为空")
	}
	msgs := make([]*schema.Message, 0, len(input))
	for i, m := range input {
		if m == nil {
			return nil, fmt.Errorf("agentic 消息[%d] 为空", i)
		}
		text := agenticText(m)
		switch m.Role {
		case schema.AgenticRoleTypeSystem:
			msgs = append(msgs, schema.SystemMessage(text))
		case schema.AgenticRoleTypeUser:
			msgs = append(msgs, schema.UserMessage(text))
		case schema.AgenticRoleTypeAssistant:
			msgs = append(msgs, schema.AssistantMessage(text, nil))
		default:
			return nil, fmt.Errorf("不支持的 agentic 角色: %q", m.Role)
		}
	}
	return msgs, nil
}

func agenticText(m *schema.AgenticMessage) string {
	var b strings.Builder
	for _, block := range m.ContentBlocks {
		if block == nil {
			continue
		}
		switch {
		case block.UserInputText != nil:
			b.WriteString(block.UserInputText.Text)
		case block.AssistantGenText != nil:
			b.WriteString(block.AssistantGenText.Text)
		}
	}
	return b.String()
}
