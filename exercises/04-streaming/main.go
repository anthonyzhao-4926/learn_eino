package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/components/model"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	ctx := context.Background()

	// 0. 加载 .env 里的 DEEPSEEK_API_KEY。
	loadDotEnv()
	apiKey := os.Getenv("DEEPSEEK_API_KEY")

	// 1. 构造 DeepSeek ChatModel；本课会在它上面分别调用 Generate 和 Stream。
	chatModel, err := newChatModel(ctx, apiKey)
	if err != nil {
		log.Fatalf("create chat model failed: %v", err)
	}

	// 2. 注册路由，并把 web/ 目录作为静态站点挂到根路径。
	webDir := webRoot()
	addr := listenAddr()
	handler := newHandler(chatModel, webDir)

	// 3. 只监听本机回环地址，避免把服务和 API Key 暴露到局域网。
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if webDir != "" {
		fmt.Printf("讲义入口（点击打开）：http://%s/\n", addr)
	} else if link := handbookURL(); link != "" {
		fmt.Printf("讲义入口（点击打开）：%s\n", link)
	} else {
		fmt.Println("未找到 web/index.html，请手动打开学习讲义。")
	}
	fmt.Println("按 Ctrl+C 停止服务。")
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server failed: %v", err)
	}
}

// newHandler 组装路由：
//   - POST /api/chat：阻塞式 Generate，供侧边栏使用；
//   - POST /api/stream：SSE 流式接口，逐块推送 chunk；
//   - GET  /api/stream/merge-demo：不调用模型，演示 MergeStreamReaders 合并两段流。
func newHandler(chatModel model.BaseChatModel, webDir string) http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), withCORS())

	r.POST("/api/chat", handleChat(chatModel))
	r.POST("/api/stream", handleStream(chatModel))
	r.GET("/api/stream/merge-demo", handleMergeDemo())

	// 静态讲义用 NoRoute 兜底，避免 GET /*filepath 与接口冲突。
	if webDir != "" {
		fs := http.FileServer(http.Dir(webDir))
		r.NoRoute(func(c *gin.Context) {
			if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
				c.JSON(http.StatusNotFound, errorResponse{Error: "not found"})
				return
			}
			// 本地讲义经常在改完后立即刷新查看，禁用缓存避免浏览器继续用旧 JS / HTML。
			c.Header("Cache-Control", "no-store")
			fs.ServeHTTP(c.Writer, c.Request)
		})
	}
	return r
}

// listenAddr 默认监听 127.0.0.1:8080，可用环境变量 PORT 覆盖。
func listenAddr() string {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	return "127.0.0.1:" + port
}

// webRoot 从当前目录寻找学习讲义所在的 web 目录（要求里面含 index.html）。
func webRoot() string {
	candidates := []string{
		"../../web", // 在 exercises/04-streaming 下执行 go run .
		"web",       // 在练习册根目录执行 go run ./exercises/04-streaming
	}
	for _, candidate := range candidates {
		abs, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(abs, "index.html")); err != nil {
			continue
		}
		return abs
	}
	return ""
}

// handbookURL 返回讲义的 file:// 链接，作为无法托管静态站点时的兜底。
func handbookURL() string {
	dir := webRoot()
	if dir == "" {
		return ""
	}
	return (&url.URL{Scheme: "file", Path: filepath.Join(dir, "index.html")}).String()
}

// newChatModel 构造用于对话和流式输出的 DeepSeek ChatModel。
func newChatModel(ctx context.Context, apiKey string) (model.BaseChatModel, error) {
	if apiKey == "" {
		return nil, errors.New("DEEPSEEK_API_KEY 为空：请在练习册根目录 .env 中配置，或先 export DEEPSEEK_API_KEY")
	}

	cm, err := deepseek.NewChatModel(ctx, &deepseek.ChatModelConfig{
		APIKey:    apiKey,
		Model:     "deepseek-chat",
		Timeout:   60 * time.Second,
		MaxTokens: 512,
	})
	if err != nil {
		return nil, err
	}
	return cm, nil
}

// loadDotEnv 依次尝试当前目录的 .env 和练习册根目录的 ../../.env。
func loadDotEnv() {
	_ = godotenv.Load()
	if os.Getenv("DEEPSEEK_API_KEY") == "" {
		_ = godotenv.Load("../../.env")
	}
}
