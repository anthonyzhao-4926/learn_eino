package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/prompt"
	"github.com/cloudwego/eino/schema"
)

// systemPromptTemplate 使用 FString 语法：花括号里的名字对应 Format 的变量表。
const systemPromptTemplate = "你是{assistant_name}，请用{language}{tone}回答，尽量不超过三句话。"

const (
	maxRequestBodyBytes = 1 << 20 // 1 MiB：本课只处理文本消息
	maxHistoryMessages  = 100
)

type chatMessage struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}

type chatRequest struct {
	Messages  []chatMessage      `json:"messages"`
	Variables *templateVariables `json:"variables,omitempty"`
}

type chatResponse struct {
	Reply string `json:"reply"`
}

type messagesResponse struct {
	Messages []*schema.Message `json:"messages"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// templateVariables 是请求里可以覆盖的模板变量，留空则使用默认值。
type templateVariables struct {
	AssistantName string `json:"assistant_name,omitempty"`
	Language      string `json:"language,omitempty"`
	Tone          string `json:"tone,omitempty"`
}

// newChatTemplate 用 prompt.FromMessages 把三段消息模板串成一个 ChatTemplate。
func newChatTemplate() *prompt.DefaultChatTemplate {
	return prompt.FromMessages(schema.FString,
		// 1. system：变量决定助手身份、语言和语气。
		schema.SystemMessage(systemPromptTemplate),
		// 2. 历史消息：optional=true，没有提供 history 时渲染为空。
		schema.MessagesPlaceholder("history", true),
		// 3. 当前提问：{question} 会在 Format 时被变量表里的值替换。
		schema.UserMessage("{question}"),
	)
}

// defaultVariables 返回模板默认变量；请求里的 variables 可以逐项覆盖。
func defaultVariables() map[string]any {
	return map[string]any{
		"assistant_name": "Eino 助教",
		"language":       "中文",
		"tone":           "简洁、友好地",
	}
}

// buildMessages 把请求转成模板变量，再调用 ChatTemplate.Format 渲染出最终消息切片。
func buildMessages(ctx context.Context, tmpl *prompt.DefaultChatTemplate, req chatRequest) ([]*schema.Message, error) {
	if len(req.Messages) == 0 {
		return nil, errors.New("messages 不能为空")
	}
	if len(req.Messages) > maxHistoryMessages {
		return nil, fmt.Errorf("messages 过多（最多 %d 条）", maxHistoryMessages)
	}

	// 1. 最后一条是当前提问，前面的消息作为历史注入 MessagesPlaceholder。
	last := req.Messages[len(req.Messages)-1]
	if last.Role != string(schema.User) {
		return nil, fmt.Errorf("最后一条消息必须是 user（当前提问），实际是 %q", last.Role)
	}
	if len(last.Images) > 0 {
		return nil, errors.New("本课 ChatTemplate 演示只处理文本消息")
	}
	question := strings.TrimSpace(last.Content)
	if question == "" {
		return nil, errors.New("当前提问内容为空")
	}
	history, err := toSchemaMessages(req.Messages[:len(req.Messages)-1])
	if err != nil {
		return nil, err
	}

	// 2. 准备变量表：默认值 → 请求覆盖 → 当前提问 / 历史消息。
	vars := defaultVariables()
	if req.Variables != nil {
		overrideVariables(vars, req.Variables)
	}
	vars["question"] = question
	if len(history) > 0 {
		vars["history"] = history
	}

	// 3. 一次性渲染出发给模型的完整消息切片。
	messages, err := tmpl.Format(ctx, vars)
	if err != nil {
		return nil, fmt.Errorf("渲染 ChatTemplate 失败: %w", err)
	}
	return messages, nil
}

// overrideVariables 只覆盖请求里非空的变量，其余继续使用默认值。
func overrideVariables(vars map[string]any, in *templateVariables) {
	if v := strings.TrimSpace(in.AssistantName); v != "" {
		vars["assistant_name"] = v
	}
	if v := strings.TrimSpace(in.Language); v != "" {
		vars["language"] = v
	}
	if v := strings.TrimSpace(in.Tone); v != "" {
		vars["tone"] = v
	}
}

// toSchemaMessages 把历史消息转成 []*schema.Message，供 MessagesPlaceholder 注入。
func toSchemaMessages(in []chatMessage) ([]*schema.Message, error) {
	out := make([]*schema.Message, 0, len(in))
	for i, m := range in {
		if len(m.Images) > 0 {
			return nil, fmt.Errorf("messages[%d]：本课 ChatTemplate 演示只处理文本消息", i)
		}
		content := strings.TrimSpace(m.Content)
		if content == "" {
			return nil, fmt.Errorf("messages[%d] 内容为空", i)
		}
		switch m.Role {
		case string(schema.User):
			out = append(out, schema.UserMessage(content))
		case string(schema.Assistant):
			out = append(out, schema.AssistantMessage(content, nil))
		default:
			return nil, fmt.Errorf("messages[%d] 角色不支持: %q（只允许 user / assistant）", i, m.Role)
		}
	}
	return out, nil
}
