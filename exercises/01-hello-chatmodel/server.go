package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/gin-gonic/gin"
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
	Reply string `json:"reply"`
}

type errorResponse struct {
	Error string `json:"error"`
}

const (
	maxRequestBodyBytes  = 12 << 20 // 12 MiB：允许携带压缩后的 base64 图片
	maxImagesPerMessage  = 4
	maxTotalImages       = 32
	maxImageDataURLBytes = 8 << 20
	maxImageDecodedBytes = 8 << 20
	maxImageURLLength    = 8192
)

// handleChat 处理 POST /api/chat：
// 把浏览器传来的对话历史转成 Eino 的 []*schema.Message，拼接 system 提示后调用 Generate。
func handleChat(chatModel model.BaseChatModel) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 限制请求体大小，避免超大 body。
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodyBytes)

		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
			return
		}

		messages, err := toSchemaMessages(req.Messages)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}

		// 服务端补上 system 提示；user / assistant 的历史由浏览器携带（服务端无状态）。
		messages = append([]*schema.Message{schema.SystemMessage(systemPrompt)}, messages...)

		ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
		defer cancel()

		reply, err := chatModel.Generate(ctx, messages)
		if err != nil {
			log.Printf("generate failed: %v", err)
			c.JSON(http.StatusBadGateway, errorResponse{Error: "调用模型失败：" + err.Error()})
			return
		}

		c.JSON(http.StatusOK, chatResponse{Reply: reply.Content})
	}
}

// toSchemaMessages 把浏览器 JSON 里的消息转换成 Eino 的 schema.Message。
// 纯文本 user 消息用 schema.UserMessage；带图片的 user 消息用 UserInputMultiContent
// 组装成多模态消息（文本部分可选）。角色只允许 user / assistant。
func toSchemaMessages(in []chatMessage) ([]*schema.Message, error) {
	if len(in) == 0 {
		return nil, errors.New("messages 不能为空")
	}
	if len(in) > 100 {
		return nil, errors.New("messages 过多（最多 100 条）")
	}

	out := make([]*schema.Message, 0, len(in))
	totalImages := 0
	for i, m := range in {
		content := strings.TrimSpace(m.Content)
		switch m.Role {
		case string(schema.User):
			if len(m.Images) > maxImagesPerMessage {
				return nil, fmt.Errorf("messages[%d] 图片过多（最多 %d 张）", i, maxImagesPerMessage)
			}
			totalImages += len(m.Images)
			if totalImages > maxTotalImages {
				return nil, fmt.Errorf("图片总数过多（最多 %d 张）", maxTotalImages)
			}

			if len(m.Images) == 0 {
				if content == "" {
					return nil, fmt.Errorf("messages[%d] 内容为空", i)
				}
				out = append(out, schema.UserMessage(content))
				continue
			}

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

// buildImagePart 把浏览器传来的图片引用转换成 Eino 的图片消息片段。
// 支持两种来源：data:image/...;base64,... 内联图片，以及 http(s) 图片链接。
func buildImagePart(raw string) (schema.MessageInputPart, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return schema.MessageInputPart{}, errors.New("图片为空")
	}

	lower := strings.ToLower(raw)
	// 内联图片：data:image/...;base64,... 拆成 Base64Data + MIMEType 两个字段，
	// 而不是把整段 data URL 直接放进 URL。
	if strings.HasPrefix(lower, "data:") {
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

// withCORS 允许用 file:// 或 IDE 预览打开的讲义页面跨域调用 /api/chat。
// 服务只监听本机回环地址，所以放开来源不会暴露到局域网。
func withCORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "POST, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type")
		c.Header("Access-Control-Allow-Private-Network", "true")
		c.Header("Access-Control-Max-Age", "600")

		// 浏览器对 JSON POST 会先发 OPTIONS 预检请求，直接返回 204。
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
