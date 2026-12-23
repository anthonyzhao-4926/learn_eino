package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const (
	defaultModelName      = "deepseek-chat"
	defaultMaxTokens      = 512
	defaultTemperature    = float32(0.7)
	defaultTopP           = float32(1.0)
	defaultTimeout        = 60 * time.Second
	maxStopSequences      = 4
	maxStopSequenceLength = 32
	minTemperature        = 0.0
	maxTemperature        = 2.0
	minTopP               = 0.0
	maxTopP               = 1.0
	minMaxTokens          = 1
	maxMaxTokens          = 8192
)

// modelSettings 是请求里可选的模型配置，对应调用期 model.Option。
// 指针字段用来区分「没有传」和「传了零值」。
type modelSettings struct {
	Temperature *float32       `json:"temperature,omitempty"`
	MaxTokens   *int           `json:"max_tokens,omitempty"`
	TopP        *float32       `json:"top_p,omitempty"`
	Stop        []string       `json:"stop,omitempty"`
	ToolChoice  string         `json:"tool_choice,omitempty"`
	ExtraFields map[string]any `json:"extra_fields,omitempty"`
}

// effectiveOptions 是本次请求最终生效的配置，方便在响应里对照。
type effectiveOptions struct {
	Temperature *float32       `json:"temperature,omitempty"`
	MaxTokens   *int           `json:"max_tokens,omitempty"`
	TopP        *float32       `json:"top_p,omitempty"`
	Stop        []string       `json:"stop,omitempty"`
	ToolChoice  string         `json:"tool_choice,omitempty"`
	Tools       []string       `json:"tools,omitempty"`
	ExtraFields map[string]any `json:"extra_fields,omitempty"`
}

// newChatModel 构造一个 DeepSeek ChatModel，它实现了 ToolCallingChatModel。
func newChatModel(ctx context.Context, apiKey string) (model.ToolCallingChatModel, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, errors.New("DEEPSEEK_API_KEY 为空：请在练习册根目录 .env 中配置，或先 export DEEPSEEK_API_KEY")
	}
	return deepseek.NewChatModel(ctx, newDeepSeekConfig(apiKey))
}

func newDeepSeekConfig(apiKey string) *deepseek.ChatModelConfig {
	return &deepseek.ChatModelConfig{
		APIKey:      apiKey,
		Model:       defaultModelName,
		Timeout:     defaultTimeout,
		MaxTokens:   defaultMaxTokens,
		Temperature: defaultTemperature,
		TopP:        defaultTopP,
	}
}

// buildModelOptions 把请求里的配置翻译成 model.Option，并返回最终生效的配置。
// 通用选项由 components/model 定义，实现专属选项由具体组件定义（这里是 deepseek.WithExtraFields）。
func buildModelOptions(settings modelSettings, toolInfos []*schema.ToolInfo) ([]model.Option, effectiveOptions, error) {
	if err := validateModelSettings(settings, toolInfos); err != nil {
		return nil, effectiveOptions{}, err
	}

	temperature := defaultTemperature
	maxTokens := defaultMaxTokens
	topP := defaultTopP
	effective := effectiveOptions{
		Temperature: &temperature,
		MaxTokens:   &maxTokens,
		TopP:        &topP,
	}

	var opts []model.Option

	if settings.Temperature != nil {
		t := *settings.Temperature
		opts = append(opts, model.WithTemperature(t))
		effective.Temperature = &t
	}
	if settings.MaxTokens != nil {
		n := *settings.MaxTokens
		opts = append(opts, model.WithMaxTokens(n))
		effective.MaxTokens = &n
	}
	if settings.TopP != nil {
		p := *settings.TopP
		opts = append(opts, model.WithTopP(p))
		effective.TopP = &p
	}
	if len(settings.Stop) > 0 {
		stop := append([]string(nil), settings.Stop...)
		opts = append(opts, model.WithStop(stop))
		effective.Stop = stop
	}

	if len(toolInfos) > 0 {
		names := make([]string, 0, len(toolInfos))
		for _, info := range toolInfos {
			names = append(names, info.Name)
		}
		// 调用期传入工具列表：不派生也不修改模型实例，同一个基础模型可被并发请求共享。
		opts = append(opts, model.WithTools(toolInfos))
		effective.Tools = names
	}

	choice := strings.ToLower(strings.TrimSpace(settings.ToolChoice))
	if choice == "" && len(toolInfos) > 0 {
		choice = string(schema.ToolChoiceAllowed)
	}
	if choice != "" {
		opts = append(opts, model.WithToolChoice(schema.ToolChoice(choice)))
		effective.ToolChoice = choice
	}

	if len(settings.ExtraFields) > 0 {
		extra := make(map[string]any, len(settings.ExtraFields))
		for k, v := range settings.ExtraFields {
			extra[k] = v
		}
		// deepseek.WithExtraFields 返回的也是 model.Option，实现专属选项可以和通用选项混用。
		opts = append(opts, deepseek.WithExtraFields(extra))
		effective.ExtraFields = extra
	}

	return opts, effective, nil
}

func validateModelSettings(settings modelSettings, toolInfos []*schema.ToolInfo) error {
	if settings.Temperature != nil {
		t := *settings.Temperature
		if math.IsNaN(float64(t)) || t < minTemperature || t > maxTemperature {
			return fmt.Errorf("temperature 必须在 %.1f 到 %.1f 之间，实际是 %v", minTemperature, maxTemperature, t)
		}
	}
	if settings.MaxTokens != nil {
		n := *settings.MaxTokens
		if n < minMaxTokens || n > maxMaxTokens {
			return fmt.Errorf("max_tokens 必须在 %d 到 %d 之间，实际是 %d", minMaxTokens, maxMaxTokens, n)
		}
	}
	if settings.TopP != nil {
		p := *settings.TopP
		if math.IsNaN(float64(p)) || p < minTopP || p > maxTopP {
			return fmt.Errorf("top_p 必须在 %.1f 到 %.1f 之间，实际是 %v", minTopP, maxTopP, p)
		}
	}
	if len(settings.Stop) > 0 {
		if len(settings.Stop) > maxStopSequences {
			return fmt.Errorf("stop 最多 %d 个，实际是 %d 个", maxStopSequences, len(settings.Stop))
		}
		for i, s := range settings.Stop {
			if s == "" {
				return fmt.Errorf("stop[%d] 不能为空字符串", i)
			}
			if utf8.RuneCountInString(s) > maxStopSequenceLength {
				return fmt.Errorf("stop[%d] 超过 %d 个字符", i, maxStopSequenceLength)
			}
		}
	}
	for i, info := range toolInfos {
		if info == nil || strings.TrimSpace(info.Name) == "" {
			return fmt.Errorf("toolInfos[%d] 缺少工具名", i)
		}
	}
	choice := strings.ToLower(strings.TrimSpace(settings.ToolChoice))
	switch choice {
	case "":
	case string(schema.ToolChoiceAllowed), string(schema.ToolChoiceForced), string(schema.ToolChoiceForbidden):
		if len(toolInfos) == 0 && choice != string(schema.ToolChoiceForbidden) {
			return fmt.Errorf("没有可用工具时不能设置 tool_choice=%q", choice)
		}
	default:
		return fmt.Errorf("tool_choice 只能是 allowed / forced / forbidden，实际是 %q", settings.ToolChoice)
	}
	return nil
}
