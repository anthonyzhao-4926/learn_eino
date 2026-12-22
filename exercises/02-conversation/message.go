package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/cloudwego/eino/schema"
)

// systemPrompt 由服务端固定；浏览器只负责携带 user / assistant 历史消息。
const systemPrompt = "你是一个简洁、友好的助手，回答尽量不超过三句话。"

type chatMessage struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}

type chatRequest struct {
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Reply            string      `json:"reply"`
	ReasoningContent string      `json:"reasoning_content,omitempty"`
	Usage            *tokenUsage `json:"usage,omitempty"`
}

type tokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type messagesResponse struct {
	Messages []*schema.Message `json:"messages"`
}

type errorResponse struct {
	Error string `json:"error"`
}

const (
	maxRequestBodyBytes  = 12 << 20 // 12 MiB：允许携带压缩后的 base64 图片
	maxHistoryMessages   = 100
	maxImagesPerMessage  = 4
	maxTotalImages       = 32
	maxImageDataURLBytes = 8 << 20
	maxImageDecodedBytes = 8 << 20
	maxImageURLLength    = 8192
)

// buildMessages 把浏览器传来的对话历史转成模型输入：
// 先转成 []*schema.Message，再把服务端固定的 system 提示放到最前面。
func buildMessages(in []chatMessage) ([]*schema.Message, error) {
	// 1. 把每条历史转成 Eino 消息。
	messages, err := toSchemaMessages(in)
	if err != nil {
		return nil, err
	}
	// 2. system 提示固定放在最前面；后面的 user / assistant 保持原始顺序。
	return append([]*schema.Message{schema.SystemMessage(systemPrompt)}, messages...), nil
}

// toSchemaMessages 把请求里的 role / content / images 转成 Eino 消息。
// 角色只允许 user / assistant：system 由服务端补齐，tool 消息留给工具课。
// user 消息带图片时改用 UserInputMultiContent 组装文本片段和 image_url 片段。
func toSchemaMessages(in []chatMessage) ([]*schema.Message, error) {
	if len(in) == 0 {
		return nil, errors.New("messages 不能为空")
	}
	if len(in) > maxHistoryMessages {
		return nil, fmt.Errorf("messages 过多（最多 %d 条）", maxHistoryMessages)
	}

	out := make([]*schema.Message, 0, len(in))
	totalImages := 0
	for i, m := range in {
		content := strings.TrimSpace(m.Content)
		switch m.Role {
		case string(schema.User):
			// user 消息：先检查图片数量，防止一次请求塞入过多图片。
			if len(m.Images) > maxImagesPerMessage {
				return nil, fmt.Errorf("messages[%d] 图片过多（最多 %d 张）", i, maxImagesPerMessage)
			}
			totalImages += len(m.Images)
			if totalImages > maxTotalImages {
				return nil, fmt.Errorf("图片总数过多（最多 %d 张）", maxTotalImages)
			}

			if len(m.Images) == 0 {
				// 纯文本消息：直接交给 UserMessage 构造。
				if content == "" {
					return nil, fmt.Errorf("messages[%d] 内容为空", i)
				}
				out = append(out, schema.UserMessage(content))
				continue
			}

			// 多模态消息：文字片段排前面，图片片段按顺序追加到后面。
			parts := make([]schema.MessageInputPart, 0, len(m.Images)+1)
			if content != "" {
				parts = append(parts, schema.MessageInputPart{
					Type: schema.ChatMessagePartTypeText,
					Text: content,
				})
			}
			for j, raw := range m.Images {
				part, err := buildImagePart(raw)
				if err != nil {
					return nil, fmt.Errorf("messages[%d].images[%d] %s", i, j, err)
				}
				parts = append(parts, part)
			}
			out = append(out, &schema.Message{
				Role:                  schema.User,
				UserInputMultiContent: parts,
			})
		case string(schema.Assistant):
			// assistant 历史只保留最终回答文本，图片和工具调用不在本课处理。
			if len(m.Images) > 0 {
				return nil, fmt.Errorf("messages[%d] assistant 消息不能携带图片", i)
			}
			if content == "" {
				return nil, fmt.Errorf("messages[%d] 内容为空", i)
			}
			out = append(out, schema.AssistantMessage(content, nil))
		default:
			return nil, fmt.Errorf("messages[%d] 角色不支持: %q（只允许 user / assistant）", i, m.Role)
		}
	}
	return out, nil
}

// buildImagePart 把浏览器传来的图片引用转换成 Eino 的图片输入片段：
// data:image/...;base64,... 放进 Base64Data + MIMEType，http(s) 链接放进 URL。
func buildImagePart(raw string) (schema.MessageInputPart, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return schema.MessageInputPart{}, errors.New("图片为空")
	}

	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "data:") {
		// 内联图片：data:image/...;base64,... 拆成 Base64Data + MIMEType。
		if len(raw) > maxImageDataURLBytes {
			return schema.MessageInputPart{}, fmt.Errorf("图片过大（data URL 最多 %d MiB）", maxImageDataURLBytes>>20)
		}
		mimeType, base64Data, err := parseImageDataURL(raw)
		if err != nil {
			return schema.MessageInputPart{}, err
		}
		return schema.MessageInputPart{
			Type: schema.ChatMessagePartTypeImageURL,
			Image: &schema.MessageInputImage{
				MessagePartCommon: schema.MessagePartCommon{
					Base64Data: &base64Data,
					MIMEType:   mimeType,
				},
				Detail: schema.ImageURLDetailAuto,
			},
		}, nil
	}

	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		// 远程图片：只校验 URL 合法性，把链接原样放进 URL 字段。
		if len(raw) > maxImageURLLength {
			return schema.MessageInputPart{}, fmt.Errorf("图片链接过长（最多 %d 个字符）", maxImageURLLength)
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return schema.MessageInputPart{}, errors.New("图片链接不合法")
		}
		imageURL := raw
		return schema.MessageInputPart{
			Type: schema.ChatMessagePartTypeImageURL,
			Image: &schema.MessageInputImage{
				MessagePartCommon: schema.MessagePartCommon{
					URL: &imageURL,
				},
				Detail: schema.ImageURLDetailAuto,
			},
		}, nil
	}

	// 其他来源（本地路径、不支持的 scheme）直接拒绝。
	return schema.MessageInputPart{}, errors.New("图片格式不支持：只允许 data:image/(jpeg|png|gif|webp);base64,... 或 http(s) 链接")
}

// parseImageDataURL 校验并解析 base64 图片 data URL，返回规范化后的 MIME 类型和 base64 数据。
func parseImageDataURL(raw string) (mimeType, base64Data string, err error) {
	meta, data, ok := strings.Cut(raw[5:], ",") // raw 以 data: 开头
	if !ok {
		return "", "", errors.New("图片 data URL 格式不合法")
	}
	if !strings.HasSuffix(strings.ToLower(meta), ";base64") {
		return "", "", errors.New("图片 data URL 必须使用 base64 编码")
	}
	mimeType = strings.ToLower(strings.TrimSpace(meta[:len(meta)-len(";base64")]))
	if mimeType == "image/jpg" {
		mimeType = "image/jpeg"
	}
	switch mimeType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		return "", "", fmt.Errorf("图片类型不支持: %q（只允许 JPEG/PNG/GIF/WebP）", mimeType)
	}

	base64Data = strings.TrimSpace(data)
	if base64Data == "" {
		return "", "", errors.New("图片数据为空")
	}
	decoded, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		return "", "", errors.New("图片 base64 数据不合法")
	}
	if len(decoded) == 0 {
		return "", "", errors.New("图片数据为空")
	}
	if len(decoded) > maxImageDecodedBytes {
		return "", "", fmt.Errorf("图片过大（单张最多 %d MiB）", maxImageDecodedBytes>>20)
	}
	return mimeType, base64Data, nil
}

// buildExampleMessages 构造一组固定的示例消息，用来对照查看 schema.Message 的各个字段：
// system 文本、带文字+图片片段的 user、带 ReasoningContent 的 assistant、以及后续 user。
func buildExampleMessages() []*schema.Message {
	imageURL := "https://example.com/demo.png"
	return []*schema.Message{
		// system：整个对话共享的行为说明。
		schema.SystemMessage(systemPrompt),
		// user：同时包含文字片段和图片片段。
		{
			Role: schema.User,
			UserInputMultiContent: []schema.MessageInputPart{
				{Type: schema.ChatMessagePartTypeText, Text: "这张图是什么颜色？"},
				{
					Type: schema.ChatMessagePartTypeImageURL,
					Image: &schema.MessageInputImage{
						MessagePartCommon: schema.MessagePartCommon{URL: &imageURL},
						Detail:            schema.ImageURLDetailAuto,
					},
				},
			},
		},
		// assistant：Content 是最终答案，ReasoningContent 是思考过程。
		{
			Role:             schema.Assistant,
			Content:          "红色。",
			ReasoningContent: "图片主体是一个红色方块，所以回答红色。",
		},
		// 后续 user：多轮对话里的下一次提问。
		schema.UserMessage("只回答一个颜色词。"),
	}
}
