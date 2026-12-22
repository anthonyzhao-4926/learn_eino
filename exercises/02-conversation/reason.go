package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/gin-gonic/gin"
)

// newReasoningModel 构造 DeepSeek 的推理模型：它会在 Content 之外返回 ReasoningContent。
func newReasoningModel(ctx context.Context, apiKey string) (model.BaseChatModel, error) {
	if apiKey == "" {
		return nil, errors.New("DEEPSEEK_API_KEY 为空：请在练习册根目录 .env 中配置，或先 export DEEPSEEK_API_KEY")
	}

	cm, err := deepseek.NewChatModel(ctx, &deepseek.ChatModelConfig{
		APIKey:    apiKey,
		Model:     "deepseek-reasoner", // 推理模型：返回 Content + ReasoningContent
		Timeout:   120 * time.Second,
		MaxTokens: 2048, // 思考过程也占 token，预留更充足的上限
	})
	if err != nil {
		return nil, err
	}
	return cm, nil
}

// handleReason 处理 POST /api/reason：用推理模型回答一次，
// 把最终答案 Content、思考过程 ReasoningContent 和 token 用量一起返回。
func handleReason(reasoner model.BaseChatModel) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. 解析请求体；输入格式与 /api/chat 完全一致。
		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
			return
		}

		// 2. 复用同一套消息构造逻辑，得到 system + 多轮历史。
		messages, err := buildMessages(req.Messages)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}
		// 本接口只演示推理模型的文本调用，图片消息留给 /api/messages 观察构造结果。
		if hasImages(messages) {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "推理模型只演示文本消息；图片消息构造结果可用 /api/messages 查看"})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 120*time.Second)
		defer cancel()

		// 3. 调用推理模型：reply.Content 是最终答案，reply.ReasoningContent 是思考过程。
		reply, err := reasoner.Generate(ctx, messages)
		if err != nil {
			log.Printf("reason generate failed: %v", err)
			c.JSON(http.StatusBadGateway, errorResponse{Error: "调用推理模型失败：" + err.Error()})
			return
		}

		// 4. 把答案、思考过程和 token 用量一起返回给前端。
		c.JSON(http.StatusOK, chatResponse{
			Reply:            reply.Content,
			ReasoningContent: reply.ReasoningContent,
			Usage:            usageOf(reply),
		})
	}
}

// usageOf 从回复的 ResponseMeta 里取出 token 用量；模型没有返回时为 nil。
func usageOf(reply *schema.Message) *tokenUsage {
	if reply == nil || reply.ResponseMeta == nil || reply.ResponseMeta.Usage == nil {
		return nil
	}
	u := reply.ResponseMeta.Usage
	return &tokenUsage{
		PromptTokens:     u.PromptTokens,
		CompletionTokens: u.CompletionTokens,
		TotalTokens:      u.TotalTokens,
	}
}
