package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/gin-gonic/gin"
)

// handleChat 处理 POST /api/chat：阻塞式 Generate，供共享侧边栏调用。
func handleChat(chatModel model.BaseChatModel) gin.HandlerFunc {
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

// handleStream 处理 POST /api/stream：把模型的 chunk 通过 SSE 逐块推给浏览器。
func handleStream(chatModel model.BaseChatModel) gin.HandlerFunc {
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

		ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
		defer cancel()

		// 请求校验通过后再切到 SSE：之后即使模型出错，也用 error 事件返回。
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
		flusher, _ := c.Writer.(http.Flusher)

		emit := func(delta string) error {
			return writeSSE(c.Writer, flusher, streamEvent{Delta: delta})
		}
		summary, err := streamChat(ctx, chatModel, messages, emit)
		if err != nil {
			log.Printf("stream failed: %v", err)
			_ = writeSSE(c.Writer, flusher, streamEvent{Error: err.Error()})
			return
		}

		_ = writeSSE(c.Writer, flusher, streamEvent{
			Done:   true,
			Reply:  summary.Reply,
			Chunks: summary.Chunks,
			Usage:  summary.Usage,
		})
	}
}

// handleMergeDemo 处理 GET /api/stream/merge-demo：不调用模型，演示合并两条流。
func handleMergeDemo() gin.HandlerFunc {
	return func(c *gin.Context) {
		chunks, err := mergedDemoChunks()
		if err != nil {
			c.JSON(http.StatusInternalServerError, errorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusOK, mergeDemoResponse{Chunks: chunks})
	}
}

// writeSSE 把一条事件写成 `data: {...}\n\n` 并立即 Flush。
func writeSSE(w io.Writer, flusher http.Flusher, event streamEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return err
	}
	if flusher != nil {
		flusher.Flush()
	}
	return nil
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
