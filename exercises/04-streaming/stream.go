package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const systemPrompt = "你是一个友好、细致的助手，请用 200 字左右分点回答，把关键信息讲清楚。"

const (
	maxRequestBodyBytes = 1 << 20 // 1 MiB：本课只处理文本消息
	maxHistoryMessages  = 100
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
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

// streamEvent 是 SSE 的 data 字段：每个 chunk 发一条 delta，结束时发一条 done。
type streamEvent struct {
	Delta  string             `json:"delta,omitempty"`
	Done   bool               `json:"done,omitempty"`
	Reply  string             `json:"reply,omitempty"`
	Chunks int                `json:"chunks,omitempty"`
	Usage  *schema.TokenUsage `json:"usage,omitempty"`
	Error  string             `json:"error,omitempty"`
}

type streamSummary struct {
	Reply  string
	Chunks int
	Usage  *schema.TokenUsage
}

type mergeDemoResponse struct {
	Chunks []string `json:"chunks"`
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

// streamChat 调用 model.Stream，把一份流复制成两份：
// 一份逐个 chunk 回调给调用方（SSE 实时转发），另一份后台合并成完整消息。
func streamChat(
	ctx context.Context,
	chatModel model.BaseChatModel,
	messages []*schema.Message,
	emit func(delta string) error,
) (*streamSummary, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// 1. Stream 立即返回 StreamReader，模型在后台继续生成。
	reader, err := chatModel.Stream(ctx, messages)
	if err != nil {
		return nil, fmt.Errorf("调用模型失败: %w", err)
	}
	if reader == nil {
		return nil, errors.New("调用模型失败：stream reader 为空")
	}

	// 2. 同一个流要读两次（一次推送、一次合并），先 Copy 成两份独立读取器。
	copies := reader.Copy(2)
	uiReader, collectReader := copies[0], copies[1]

	// 3. 后台把第二份流合并成完整消息；ConcatMessageStream 读完会自动 Close。
	type collectResult struct {
		msg *schema.Message
		err error
	}
	collected := make(chan collectResult, 1)
	go func() {
		defer close(collected)
		msg, err := schema.ConcatMessageStream(collectReader)
		collected <- collectResult{msg: msg, err: err}
	}()

	// 4. 主循环消费第一份流：每个非空 chunk 立刻交给 emit。
	chunks, err := consumeStream(uiReader, func(chunk *schema.Message) error {
		if chunk == nil || chunk.Content == "" || emit == nil {
			return nil
		}
		return emit(chunk.Content)
	})
	if err != nil {
		return nil, err
	}

	// 5. 等后台合并结果，拿到完整回复与 token 用量。
	res := <-collected
	if res.err != nil {
		return nil, fmt.Errorf("合并 chunk 失败: %w", res.err)
	}
	return &streamSummary{
		Reply:  res.msg.Content,
		Chunks: chunks,
		Usage:  usageOf(res.msg),
	}, nil
}

// consumeStream 循环 Recv 直到 io.EOF，并在退出时 Close。
// 回调返回错误（例如浏览器断开）时立即停止读取，不再等后续 chunk。
func consumeStream(
	sr *schema.StreamReader[*schema.Message],
	onChunk func(*schema.Message) error,
) (int, error) {
	if sr == nil {
		return 0, errors.New("stream reader 为空")
	}
	defer sr.Close()

	chunks := 0
	for {
		chunk, err := sr.Recv()
		if errors.Is(err, io.EOF) {
			return chunks, nil
		}
		if err != nil {
			return chunks, err
		}
		chunks++
		if onChunk != nil {
			if err := onChunk(chunk); err != nil {
				return chunks, err
			}
		}
	}
}

// usageOf 从合并后的消息里取 token 用量；流中途可能还没有用量。
func usageOf(msg *schema.Message) *schema.TokenUsage {
	if msg == nil || msg.ResponseMeta == nil {
		return nil
	}
	return msg.ResponseMeta.Usage
}

// mergedDemoChunks 用两段模拟的流演示 MergeStreamReaders：
// 合并流会读完所有来源才 EOF；数组来源按切片顺序拼接，真实并发流按到达顺序交错。
func mergedDemoChunks() ([]string, error) {
	first := schema.StreamReaderFromArray([]*schema.Message{
		schema.AssistantMessage("来自第一段流的 1；", nil),
		schema.AssistantMessage("来自第一段流的 2；", nil),
	})
	second := schema.StreamReaderFromArray([]*schema.Message{
		schema.AssistantMessage("来自第二段流的 1；", nil),
		schema.AssistantMessage("来自第二段流的 2。", nil),
	})

	merged := schema.MergeStreamReaders([]*schema.StreamReader[*schema.Message]{first, second})
	if merged == nil {
		return nil, errors.New("没有可合并的流")
	}
	defer merged.Close()

	var contents []string
	for {
		chunk, err := merged.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if chunk != nil && chunk.Content != "" {
			contents = append(contents, chunk.Content)
		}
	}
	return contents, nil
}
