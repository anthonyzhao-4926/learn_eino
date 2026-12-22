package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/gin-gonic/gin"
)

// handleChat 处理 POST /api/chat：把对话历史转成 []*schema.Message 后调用多轮对话模型。
func handleChat(chatModel model.BaseChatModel) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodyBytes)

		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
			return
		}

		messages, err := buildMessages(req.Messages)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
		defer cancel()

		reply, err := chatModel.Generate(ctx, messages)
		if err != nil {
			log.Printf("generate failed: %v", err)
			c.JSON(http.StatusBadGateway, errorResponse{Error: "调用模型失败：" + err.Error()})
			return
		}

		c.JSON(http.StatusOK, chatResponse{
			Reply:            reply.Content,
			ReasoningContent: reply.ReasoningContent,
			Usage:            usageOf(reply),
		})
	}
}

// handleMessages 处理 POST /api/messages：只做消息构造，不调用模型。
// 方便用 curl 查看浏览器请求会被转换成什么样的 []*schema.Message。
func handleMessages() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
			return
		}

		messages, err := buildMessages(req.Messages)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusOK, messagesResponse{Messages: messages})
	}
}

// handleExampleMessages 处理 GET /api/messages/example：
// 返回一组固定的示例消息（含 system、多模态 user、带 ReasoningContent 的 assistant）。
func handleExampleMessages() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, messagesResponse{Messages: buildExampleMessages()})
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
