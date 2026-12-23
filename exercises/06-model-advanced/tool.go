package main

import (
	"context"
	"strconv"
	"unicode/utf8"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

const systemPrompt = "你是一个中文助手。需要精确统计一段文本的字符数时，先调用 char_count 工具，再根据工具返回的结果简洁回答。"

const agenticSystemPrompt = "你是一个中文助手，请用简洁的语言回答。"

const (
	maxRequestBodyBytes = 1 << 20 // 1 MiB：本课只处理文本消息
	maxHistoryMessages  = 100
	maxToolRounds       = 5 // 防止模型无限请求工具
	maxPromptRunes      = 4000
)

type charCountInput struct {
	Text string `json:"text" jsonschema:"required" jsonschema_description:"要统计字符数的文本"`
}

// newCharCountTool 用 utils.InferTool 定义本课的小工具：
// 模型可以通过它精确统计文本包含多少个 Unicode 字符。
func newCharCountTool() (tool.InvokableTool, error) {
	return utils.InferTool(
		"char_count",
		"统计一段文本包含多少个 Unicode 字符（字母、汉字、数字、空格和标点都各算一个）；需要精确字符数时使用。",
		func(_ context.Context, in charCountInput) (string, error) {
			return strconv.Itoa(utf8.RuneCountInString(in.Text)), nil
		},
	)
}
