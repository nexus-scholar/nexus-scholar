package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

const defaultOpenAIBaseURL = "https://api.openai.com/v1"

// OpenAICompatibleConfig configures the chat-completions adapter. Name labels
// the underlying profile (for example "gemini" through Gemini's
// OpenAI-compatible endpoint) and defaults to openai_compatible.
type OpenAICompatibleConfig struct {
	Name       string
	BaseURL    string
	Model      string
	APIKey     string
	HTTPClient *http.Client
}

type OpenAICompatible struct {
	name    string
	baseURL string
	model   string
	apiKey  string
	client  *http.Client
}

func NewOpenAICompatible(config OpenAICompatibleConfig) *OpenAICompatible {
	name := strings.TrimSpace(config.Name)
	if name == "" {
		name = string(KindOpenAICompatible)
	}
	client := config.HTTPClient
	if client == nil {
		client = newHTTPClient()
	}
	return &OpenAICompatible{
		name:    name,
		baseURL: normalizeBaseURL(config.BaseURL, defaultOpenAIBaseURL),
		model:   strings.TrimSpace(config.Model),
		apiKey:  strings.TrimSpace(config.APIKey),
		client:  client,
	}
}

func (p *OpenAICompatible) Name() string  { return p.name }
func (p *OpenAICompatible) Model() string { return p.model }

func (p *OpenAICompatible) Complete(ctx context.Context, request Request) (Response, error) {
	if err := request.Validate(); err != nil {
		return Response{}, err
	}
	payload := openAIRequest{
		Model:       p.model,
		Messages:    make([]openAIMessage, 0, len(request.Messages)+1),
		MaxTokens:   request.maxTokens(),
		Temperature: request.Temperature,
	}
	if strings.TrimSpace(request.System) != "" {
		payload.Messages = append(payload.Messages, openAIMessage{Role: "system", Content: request.System})
	}
	for _, message := range request.Messages {
		payload.Messages = append(payload.Messages, openAIMessage{Role: string(message.Role), Content: message.Content})
	}
	if request.JSONMode {
		payload.ResponseFormat = &openAIResponseFormat{Type: "json_object"}
	}
	headers := http.Header{}
	if p.apiKey != "" {
		headers.Set("Authorization", "Bearer "+p.apiKey)
	}
	body, err := postJSON(ctx, p.client, p.name, p.baseURL+"/chat/completions", headers, payload)
	if err != nil {
		return Response{}, err
	}
	var envelope openAIResponse
	if err := json.Unmarshal(body, &envelope); err != nil {
		return Response{}, invalidResponse(p.name, "the provider returned a malformed response")
	}
	if len(envelope.Choices) == 0 {
		return Response{}, invalidResponse(p.name, "the provider returned no completion choices")
	}
	model := strings.TrimSpace(envelope.Model)
	if model == "" {
		model = p.model
	}
	choice := envelope.Choices[0]
	return Response{
		Text:       choice.Message.Content,
		Provider:   p.name,
		Model:      model,
		Usage:      Usage{InputTokens: max(envelope.Usage.PromptTokens, 0), OutputTokens: max(envelope.Usage.CompletionTokens, 0)},
		StopReason: openAIStopReason(choice.FinishReason),
	}, nil
}

type openAIRequest struct {
	Model          string                `json:"model"`
	Messages       []openAIMessage       `json:"messages"`
	MaxTokens      int                   `json:"max_tokens"`
	Temperature    *float64              `json:"temperature,omitempty"`
	ResponseFormat *openAIResponseFormat `json:"response_format,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponseFormat struct {
	Type string `json:"type"`
}

type openAIResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

func openAIStopReason(reason string) StopReason {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "stop":
		return StopEnd
	case "length":
		return StopLength
	case "content_filter":
		return StopContentFilter
	default:
		return StopOther
	}
}
