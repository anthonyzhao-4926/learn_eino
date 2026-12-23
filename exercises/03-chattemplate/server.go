package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/prompt"
	"github.com/gin-gonic/gin"
)

// handleChat 处理 POST /api/chat：先用 ChatTemplate 渲染消息，再调用模型。
func handleChat(chatModel model.BaseChatModel, tmpl *prompt.DefaultChatTemplate) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodyBytes)

		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
			return
		}

		// 1. 把请求交给 ChatTemplate，得到 system + 历史 + 当前提问。
		messages, err := buildMessages(c.Request.Context(), tmpl, req)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
		defer cancel()

		// 2. 渲染结果就是第 01 课认识的 []*schema.Message，直接交给 Generate。
		reply, err := chatModel.Generate(ctx, messages)
		if err != nil {
			log.Printf("generate failed: %v", err)
			c.JSON(http.StatusBadGateway, errorResponse{Error: "调用模型失败：" + err.Error()})
			return
		}

		c.JSON(http.StatusOK, chatResponse{Reply: reply.Content})
	}
}

// handleTemplate 处理 POST /api/template：只渲染模板并返回消息切片，不调用模型。
func handleTemplate(tmpl *prompt.DefaultChatTemplate) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
			return
		}

		messages, err := buildMessages(c.Request.Context(), tmpl, req)
		if err != nil {
			c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}

		c.JSON(http.StatusOK, messagesResponse{Messages: messages})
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
