package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const (
	visionBaseURL   = "https://api.deepseek.com"
	visionModelName = "deepseek-chat" // 当前会路由到支持图片理解的 DeepSeek Flash 模型
	visionMaxTokens = 512
)

// routedChatModel 复用 Eino 的 model.BaseChatModel 抽象：
// 纯文本消息交给 eino-ext 的 DeepSeek ChatModel，带图片的消息交给下面的最小适配器。
// 原因：eino-ext/components/model/deepseek v0.1.7 只接受文本内容片段，会拒绝 image_url。
type routedChatModel struct {
	text   model.BaseChatModel
	vision *visionChatModel
}

func (m *routedChatModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if hasImages(in) {
		return m.vision.Generate(ctx, in, opts...)
	}
	return m.text.Generate(ctx, in, opts...)
}

func (m *routedChatModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if hasImages(in) {
		return nil, errors.New("图片对话暂不支持流式调用")
	}
	return m.text.Stream(ctx, in, opts...)
}

func hasImages(in []*schema.Message) bool {
	for _, msg := range in {
		if msg == nil {
			continue
		}
		for _, part := range msg.UserInputMultiContent {
			if part.Type == schema.ChatMessagePartTypeImageURL {
				return true
			}
		}
	}
	return false
}

// visionChatModel 是一个最小的 Eino ChatModel 实现，按 DeepSeek 的 OpenAI 兼容格式
// 发送文本 + base64 图片。它只实现本课用到的非流式 Generate。
type visionChatModel struct {
	apiKey     string
	baseURL    string
	model      string
	maxTokens  int
	httpClient *http.Client
}

func newVisionChatModel(apiKey string) *visionChatModel {
	return &visionChatModel{
		apiKey:     apiKey,
		baseURL:    visionBaseURL,
		model:      visionModelName,
		maxTokens:  visionMaxTokens,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

func (m *visionChatModel) Generate(ctx context.Context, in []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	reqBody, err := buildVisionRequest(m.model, in, m.maxTokens)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("序列化 DeepSeek 请求失败: %w", err)
	}

	endpoint := strings.TrimRight(m.baseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("创建 DeepSeek 请求失败: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+m.apiKey)

	resp, err := m.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("调用 DeepSeek API 失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 DeepSeek 响应失败: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		detail := strings.TrimSpace(string(respBody))
		var apiErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			detail = apiErr.Error.Message
		}
		return nil, fmt.Errorf("DeepSeek API 返回 HTTP %d: %s", resp.StatusCode, detail)
	}

	var out chatCompletionResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, fmt.Errorf("解析 DeepSeek 响应失败: %w", err)
	}
	if len(out.Choices) == 0 {
		return nil, errors.New("DeepSeek 响应中没有 choices")
	}

	choice := out.Choices[0]
	reply := schema.AssistantMessage(choice.Message.Content, nil)
	reply.ReasoningContent = choice.Message.ReasoningContent
	return reply, nil
}

func (m *visionChatModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, errors.New("visionChatModel 不支持流式调用")
}

type chatCompletionRequest struct {
	Model     string                  `json:"model"`
	Messages  []chatCompletionMessage `json:"messages"`
	MaxTokens int                     `json:"max_tokens,omitempty"`
}

type chatCompletionMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type chatCompletionContentPart struct {
	Type     string                  `json:"type"`
	Text     string                  `json:"text,omitempty"`
	ImageURL *chatCompletionImageURL `json:"image_url,omitempty"`
}

type chatCompletionImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail,omitempty"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
	} `json:"choices"`
}

func buildVisionRequest(modelName string, in []*schema.Message, maxTokens int) (*chatCompletionRequest, error) {
	if len(in) == 0 {
		return nil, errors.New("messages 不能为空")
	}

	msgs := make([]chatCompletionMessage, 0, len(in))
	for i, msg := range in {
		if msg == nil {
			return nil, fmt.Errorf("messages[%d] 为空", i)
		}
		var role string
		switch msg.Role {
		case schema.System:
			role = "system"
		case schema.User:
			role = "user"
		case schema.Assistant:
			role = "assistant"
		default:
			return nil, fmt.Errorf("messages[%d] 角色不支持: %q", i, msg.Role)
		}

		content, err := visionMessageContent(msg)
		if err != nil {
			return nil, fmt.Errorf("messages[%d] %w", i, err)
		}
		msgs = append(msgs, chatCompletionMessage{Role: role, Content: content})
	}

	return &chatCompletionRequest{
		Model:     modelName,
		Messages:  msgs,
		MaxTokens: maxTokens,
	}, nil
}

func visionMessageContent(msg *schema.Message) (any, error) {
	if len(msg.UserInputMultiContent) == 0 {
		return msg.Content, nil
	}

	parts := make([]chatCompletionContentPart, 0, len(msg.UserInputMultiContent))
	for i, part := range msg.UserInputMultiContent {
		switch part.Type {
		case schema.ChatMessagePartTypeText:
			parts = append(parts, chatCompletionContentPart{
				Type: "text",
				Text: part.Text,
			})
		case schema.ChatMessagePartTypeImageURL:
			if part.Image == nil {
				return nil, fmt.Errorf("UserInputMultiContent[%d]: image 不能为空", i)
			}
			var imageURL string
			switch {
			case part.Image.Base64Data != nil:
				if part.Image.MIMEType == "" {
					return nil, fmt.Errorf("UserInputMultiContent[%d]: 缺少图片 MIMEType", i)
				}
				imageURL = "data:" + part.Image.MIMEType + ";base64," + *part.Image.Base64Data
			case part.Image.URL != nil:
				imageURL = *part.Image.URL
			default:
				return nil, fmt.Errorf("UserInputMultiContent[%d]: 图片缺少 URL 或 Base64Data", i)
			}
			parts = append(parts, chatCompletionContentPart{
				Type: "image_url",
				ImageURL: &chatCompletionImageURL{
					URL:    imageURL,
					Detail: string(part.Image.Detail),
				},
			})
		default:
			return nil, fmt.Errorf("UserInputMultiContent[%d]: 不支持的内容类型 %q", i, part.Type)
		}
	}
	return parts, nil
}
