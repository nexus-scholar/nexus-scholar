package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	defaultAnthropicBaseURL = "https://api.anthropic.com"
	anthropicVersion        = "2023-06-01"
	// jsonOnlyDirective is how the neutral JSONMode reaches a provider with no
	// response_format field. It is appended to the system prompt, never sent
	// as a fake tool or an assistant prefill.
	jsonOnlyDirective = "Respond with a single valid JSON object and no text outside the JSON."
)

// AnthropicConfig configures the native Messages API adapter.
type AnthropicConfig struct {
	BaseURL    string
	Model      string
	APIKey     string
	HTTPClient *http.Client
}

type Anthropic struct {
	baseURL string
	model   string
	apiKey  string
	client  *http.Client
}

func NewAnthropic(config AnthropicConfig) *Anthropic {
	client := config.HTTPClient
	if client == nil {
		client = newHTTPClient()
	}
	return &Anthropic{
		baseURL: normalizeBaseURL(config.BaseURL, defaultAnthropicBaseURL),
		model:   strings.TrimSpace(config.Model),
		apiKey:  strings.TrimSpace(config.APIKey),
		client:  client,
	}
}

func (p *Anthropic) Name() string  { return string(KindAnthropic) }
func (p *Anthropic) Model() string { return p.model }

func (p *Anthropic) Complete(ctx context.Context, request Request) (Response, error) {
	if err := request.Validate(); err != nil {
		return Response{}, err
	}
	system := request.System
	if request.JSONMode {
		system = strings.TrimSpace(system + "\n\n" + jsonOnlyDirective)
	}
	if utf8.RuneCountInString(system) > MaxSystemRunes {
		return Response{}, invalidRequest("request.system", fmt.Sprintf("use at most %d characters after adding the JSON instruction", MaxSystemRunes))
	}
	payload := anthropicRequest{
		Model:       p.model,
		System:      system,
		Messages:    make([]anthropicMessage, 0, len(request.Messages)),
		MaxTokens:   request.maxTokens(),
		Temperature: request.Temperature,
	}
	for _, message := range request.Messages {
		payload.Messages = append(payload.Messages, anthropicMessage{Role: string(message.Role), Content: message.Content})
	}
	headers := http.Header{}
	headers.Set("anthropic-version", anthropicVersion)
	if p.apiKey != "" {
		headers.Set("x-api-key", p.apiKey)
	}
	body, err := postJSON(ctx, p.client, p.Name(), p.baseURL+"/messages", headers, payload)
	if err != nil {
		return Response{}, err
	}
	var envelope anthropicResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return Response{}, invalidResponse(p.Name(), "the provider returned a malformed response")
	}
	var text strings.Builder
	foundText := false
	for _, block := range envelope.Content {
		if block.Type == "text" {
			foundText = true
			text.WriteString(block.Text)
		}
	}
	if !foundText {
		return Response{}, invalidResponse(p.Name(), "the provider returned no text content")
	}
	model := strings.TrimSpace(envelope.Model)
	if model == "" {
		model = p.model
	}
	return Response{
		Text:       text.String(),
		Provider:   p.Name(),
		Model:      model,
		Usage:      Usage{InputTokens: max(envelope.Usage.InputTokens, 0), OutputTokens: max(envelope.Usage.OutputTokens, 0)},
		StopReason: anthropicStopReason(envelope.StopReason),
	}, nil
}

type anthropicRequest struct {
	Model       string             `json:"model"`
	System      string             `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	MaxTokens   int                `json:"max_tokens"`
	Temperature *float64           `json:"temperature,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicResponse struct {
	Model   string `json:"model"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

func anthropicStopReason(reason string) StopReason {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "end_turn", "stop_sequence":
		return StopEnd
	case "max_tokens":
		return StopLength
	case "refusal":
		return StopContentFilter
	default:
		return StopOther
	}
}
