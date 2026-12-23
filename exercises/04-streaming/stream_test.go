package main

import (
	"context"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func TestBuildMessages(t *testing.T) {
	messages, err := buildMessages(chatRequest{
		Messages: []chatMessage{
			{Role: "user", Content: "记住：我最喜欢的颜色是青色。"},
			{Role: "assistant", Content: "好的，我记住了。"},
			{Role: "user", Content: " 我最喜欢什么颜色？ "},
		},
	})
	if err != nil {
		t.Fatalf("buildMessages() error = %v", err)
	}
	if len(messages) != 4 {
		t.Fatalf("len(messages) = %d, want 4", len(messages))
	}
	wantRoles := []schema.RoleType{schema.System, schema.User, schema.Assistant, schema.User}
	for i, want := range wantRoles {
		if messages[i].Role != want {
			t.Errorf("messages[%d].Role = %q, want %q", i, messages[i].Role, want)
		}
	}
	if messages[3].Content != "我最喜欢什么颜色？" {
		t.Errorf("messages[3].Content = %q, want trimmed question", messages[3].Content)
	}
}

func TestBuildMessagesRejectsInvalidInput(t *testing.T) {
	tooMany := make([]chatMessage, 0, maxHistoryMessages+1)
	for i := 0; i < maxHistoryMessages; i++ {
		tooMany = append(tooMany, chatMessage{Role: "user", Content: "x"})
	}
	tooMany = append(tooMany, chatMessage{Role: "user", Content: "最后一句"})

	cases := []struct {
		name string
		req  chatRequest
	}{
		{"empty messages", chatRequest{}},
		{"last not user", chatRequest{Messages: []chatMessage{{Role: "assistant", Content: "你好"}}}},
		{"empty content", chatRequest{Messages: []chatMessage{{Role: "user", Content: "  "}}}},
		{"unsupported role", chatRequest{Messages: []chatMessage{{Role: "system", Content: "x"}, {Role: "user", Content: "问"}}}},
		{"too many messages", chatRequest{Messages: tooMany}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := buildMessages(tc.req); err == nil {
				t.Fatal("buildMessages() error = nil, want error")
			}
		})
	}
}

func TestConsumeStreamReadsAllChunksAndCloses(t *testing.T) {
	sr := schema.StreamReaderFromArray([]*schema.Message{
		schema.AssistantMessage("你", nil),
		schema.AssistantMessage("好", nil),
		schema.AssistantMessage("！", nil),
	})
	var got []string
	chunks, err := consumeStream(sr, func(chunk *schema.Message) error {
		got = append(got, chunk.Content)
		return nil
	})
	if err != nil {
		t.Fatalf("consumeStream() error = %v", err)
	}
	if chunks != 3 {
		t.Errorf("chunks = %d, want 3", chunks)
	}
	if strings.Join(got, "") != "你好！" {
		t.Errorf("got = %v, want chunks in order", got)
	}
}

func TestStreamChatEmitsDeltasAndMergesChunks(t *testing.T) {
	stub := &stubMessageModel{chunks: []*schema.Message{
		schema.AssistantMessage("你", nil),
		schema.AssistantMessage("好", nil),
		{
			Role:    schema.Assistant,
			Content: "！",
			ResponseMeta: &schema.ResponseMeta{
				FinishReason: "stop",
				Usage:        &schema.TokenUsage{PromptTokens: 4, CompletionTokens: 3, TotalTokens: 7},
			},
		},
	}}
	var deltas []string
	summary, err := streamChat(context.Background(), stub, []*schema.Message{schema.UserMessage("你好")}, func(delta string) error {
		deltas = append(deltas, delta)
		return nil
	})
	if err != nil {
		t.Fatalf("streamChat() error = %v", err)
	}
	if strings.Join(deltas, "") != "你好！" {
		t.Errorf("deltas = %v, want [你 好 ！]", deltas)
	}
	if summary.Reply != "你好！" {
		t.Errorf("summary.Reply = %q, want %q", summary.Reply, "你好！")
	}
	if summary.Chunks != 3 {
		t.Errorf("summary.Chunks = %d, want 3", summary.Chunks)
	}
	if summary.Usage == nil || summary.Usage.TotalTokens != 7 {
		t.Errorf("summary.Usage = %+v, want total tokens 7", summary.Usage)
	}
}

// 验证 Copy 出来的两份读取器可以各自完整消费同一份流。
func TestStreamReaderCopyReadsIndependently(t *testing.T) {
	source := schema.StreamReaderFromArray([]*schema.Message{
		schema.AssistantMessage("A", nil),
		schema.AssistantMessage("B", nil),
		schema.AssistantMessage("C", nil),
	})
	copies := source.Copy(2)
	if len(copies) != 2 {
		t.Fatalf("Copy(2) returned %d readers, want 2", len(copies))
	}

	// 第一份：逐块读取。
	var ui strings.Builder
	if _, err := consumeStream(copies[0], func(chunk *schema.Message) error {
		ui.WriteString(chunk.Content)
		return nil
	}); err != nil {
		t.Fatalf("consumeStream() error = %v", err)
	}
	// 第二份：用 ConcatMessageStream 合并成完整消息。
	merged, err := schema.ConcatMessageStream(copies[1])
	if err != nil {
		t.Fatalf("ConcatMessageStream() error = %v", err)
	}
	if ui.String() != "ABC" || merged.Content != "ABC" {
		t.Errorf("copy reads = %q / %q, want both ABC", ui.String(), merged.Content)
	}
}

func TestMergedDemoChunks(t *testing.T) {
	chunks, err := mergedDemoChunks()
	if err != nil {
		t.Fatalf("mergedDemoChunks() error = %v", err)
	}
	if len(chunks) != 4 {
		t.Fatalf("len(chunks) = %d, want 4", len(chunks))
	}
	if !strings.Contains(strings.Join(chunks, ""), "第一段") || !strings.Contains(strings.Join(chunks, ""), "第二段") {
		t.Errorf("chunks = %v, want content from both source streams", chunks)
	}
}

// 合并流遇到任意来源的 EOF 都不会提前结束，直到所有来源都耗尽。
func TestMergeStreamReadersWaitsForAllSources(t *testing.T) {
	first := schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("1", nil)})
	second := schema.StreamReaderFromArray([]*schema.Message{schema.AssistantMessage("2", nil)})
	merged := schema.MergeStreamReaders([]*schema.StreamReader[*schema.Message]{first, second})
	defer merged.Close()

	var contents []string
	for {
		chunk, err := merged.Recv()
		if err != nil {
			break
		}
		contents = append(contents, chunk.Content)
	}
	if strings.Join(contents, "") != "12" {
		t.Errorf("merged contents = %v, want both chunks", contents)
	}
}

var _ model.BaseChatModel = (*stubMessageModel)(nil)
