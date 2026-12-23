package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/gin-gonic/gin"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Messages []chatMessage  `json:"messages"`
	Options  *modelSettings `json:"options,omitempty"`
}

type chatResponse struct {
	Reply            string           `json:"reply"`
	EffectiveOptions effectiveOptions `json:"effective_options"`
	ToolCalls        []toolCallTrace  `json:"tool_calls,omitempty"`
	Rounds           int              `json:"rounds,omitempty"`
}

type agenticRequest struct {
	Prompt  string         `json:"prompt"`
	Options *modelSettings `json:"options,omitempty"`
}

type agenticResponse struct {
	Reply string `json:"reply"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// buildMessages 把请求里的对话转成 Eino 消息，并在最前面补上 system 提示。
func buildMessages(req chatRequest) ([]*schema.Message, error) {
	if len(req.Messages) == 0 {
		return nil, errors.New("messages 不能为空")
	}
	if len(req.Messages) > maxHistoryMessages {
		return nil, fmt.Errorf("messages 过多（最多 %d 条）", maxHistoryMessages)
	}

	last := req.Messages[len(req.Messages)-1]
	if last.Role != string(schema.User) {
		return nil, fmt.Errorf("最后一条消息必须是 user（当前提问），实际是 %q", last.Role)
	}

	messages := make([]*schema.Message, 0, len(req.Messages)+1)
	messages = append(messages, schema.SystemMessage(systemPrompt))
	for i, m := range req.Messages {
		content := strings.TrimSpace(m.Content)
		if content == "" {
			return nil, fmt.Errorf("messages[%d] 内容为空", i)
		}
		switch m.Role {
		case string(schema.User):
			messages = append(messages, schema.UserMessage(content))
		case string(schema.Assistant):
			messages = append(messages, schema.AssistantMessage(content, nil))
		default:
			return nil, fmt.Errorf("messages[%d] 角色不支持: %q（只允许 user / assistant）", i, m.Role)
		}
	}
	return messages, nil
}

func handleChat(
	chatModel model.BaseChatModel,
	tools map[string]tool.InvokableTool,
	toolInfos []*schema.ToolInfo,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodyBytes)

		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
			return
		}
		messages, err := buildMessages(req)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}
		var settings modelSettings
		if req.Options != nil {
			settings = *req.Options
		}
		opts, effective, err := buildModelOptions(settings, toolInfos)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), defaultTimeout)
		defer cancel()

		result, err := runChat(ctx, chatModel, tools, messages, opts...)
		if err != nil {
			log.Printf("chat with options failed: %v", err)
			c.JSON(http.StatusBadGateway, errorResponse{Error: "调用模型失败：" + err.Error()})
			return
		}
		c.JSON(http.StatusOK, chatResponse{
			Reply:            result.Reply,
			EffectiveOptions: effective,
			ToolCalls:        result.ToolCalls,
			Rounds:           result.Rounds,
		})
	}
}

func handleAgentic(agenticModel model.AgenticModel) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodyBytes)

		var req agenticRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
			return
		}
		prompt := strings.TrimSpace(req.Prompt)
		if prompt == "" {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "prompt 不能为空"})
			return
		}
		if utf8.RuneCountInString(prompt) > maxPromptRunes {
			c.JSON(http.StatusBadRequest, errorResponse{Error: fmt.Sprintf("prompt 过长（最多 %d 个字符）", maxPromptRunes)})
			return
		}

		var settings modelSettings
		if req.Options != nil {
			settings = *req.Options
		}
		opts, _, err := buildModelOptions(settings, nil)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), defaultTimeout)
		defer cancel()

		reply, err := runAgentic(ctx, agenticModel, prompt, opts...)
		if err != nil {
			log.Printf("agentic chat failed: %v", err)
			c.JSON(http.StatusBadGateway, errorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusOK, agenticResponse{Reply: reply})
	}
}

// withCORS 允许用 file:// 或 IDE 预览打开的讲义页面跨域调用本地接口。
// 服务只监听本机回环地址，所以放开来源不会暴露到局域网。
func withCORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type")
		c.Header("Access-Control-Allow-Private-Network", "true")
		c.Header("Access-Control-Max-Age", "600")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
