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
	//    已经通过 export 设置过同名环境变量时，环境变量优先。
	loadDotEnv()
	apiKey := os.Getenv("DEEPSEEK_API_KEY")

	// 1. 构造真实的 DeepSeek ChatModel（组件实现位于 eino-ext）。
	chatModel, err := newChatModel(ctx, apiKey)
	if err != nil {
		log.Fatalf("create chat model failed: %v", err)
	}

	// 2. 注册路由：POST /api/chat 供讲义侧边栏调用；
	//    同时把 web/ 目录作为静态站点挂到根路径，讲义和聊天接口共用一个端口。
	webDir := webRoot()
	addr := listenAddr()
	// 带图片的消息交给 visionChatModel（eino-ext 的 deepseek 组件暂不支持图片输入），
	// 纯文本消息仍走 eino-ext 的 DeepSeek ChatModel。
	handler := newHandler(&routedChatModel{text: chatModel, vision: newVisionChatModel(apiKey)}, webDir)

	// 3. 只监听本机回环地址，避免把服务和 API Key 暴露到局域网。
	//    仍保留 CORS，兼容直接用 file:// 或 IDE 预览打开讲义的情况。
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

// newHandler 组装路由：POST /api/chat 调用模型；webDir 非空时把讲义作为静态站点挂到根路径。
func newHandler(chatModel model.BaseChatModel, webDir string) http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), withCORS())

	// 把 web/ 讲义作为静态站点托管在根路径（/ → index.html，其余文件按路径访问）。
	if webDir != "" {
		r.StaticFS("/", http.Dir(webDir))
	}

	// POST /api/chat 调用 Eino 模型。
	r.POST("/api/chat", handleChat(chatModel))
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
		"../../web", // 在 exercises/01-hello-chatmodel 下执行 go run .
		"web",       // 在练习册根目录执行 go run ./exercises/01-hello-chatmodel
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

// newChatModel 把“构造真实模型”收拢成一个函数：
// 它返回 Eino 的抽象接口 model.BaseChatModel，调用方不依赖具体实现。
// 以后要换成 OpenAI、Ark 等其他模型，只需要换掉这个构造函数。
func newChatModel(ctx context.Context, apiKey string) (model.BaseChatModel, error) {
	if apiKey == "" {
		return nil, errors.New("DEEPSEEK_API_KEY 为空：请在练习册根目录 .env 中配置，或先 export DEEPSEEK_API_KEY")
	}

	// deepseek.ChatModel 实现了 model.ToolCallingChatModel（内嵌 BaseChatModel），
	// 因此可以直接当作 model.BaseChatModel 使用。
	cm, err := deepseek.NewChatModel(ctx, &deepseek.ChatModelConfig{
		APIKey:    apiKey,
		Model:     "deepseek-chat", // 可换成 deepseek-reasoner 体验推理模型
		Timeout:   60 * time.Second,
		MaxTokens: 512,
	})
	if err != nil {
		return nil, err
	}
	return cm, nil
}

// loadDotEnv 依次尝试当前目录的 .env 和练习册根目录的 ../../.env。
// godotenv.Load 不会覆盖已经存在的环境变量，所以 export 的方式优先级更高。
func loadDotEnv() {
	_ = godotenv.Load()
	if os.Getenv("DEEPSEEK_API_KEY") == "" {
		_ = godotenv.Load("../../.env")
	}
}
