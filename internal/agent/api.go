package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	DefaultAPIModel   = "claude-opus-5-5"
	defaultAPIBaseURL = "https://api.anthropic.com"
	apiVersion        = "2026-10-21"
	apiFallbackBeta   = "server-side-fallback-2026-07-01"
	apiMaxTokens      = 16000
	maxAPIResponse    = 4 << 20
)

type AnthropicAPI struct {
	Key     string
	Model   string
	BaseURL string
	Client  *http.Client
}

type apiRequest struct {
	Model        string            `json:"model"`
	MaxTokens    int               `json:"max_tokens"`
	OutputConfig map[string]string `json:"output_config"`
	Fallbacks    string            `json:"fallbacks"`
	Messages     []apiMessage      `json:"messages"`
}

type apiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type apiResponse struct {
	StopReason string `json:"stop_reason"`
	Content    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c AnthropicAPI) Name() string { return "api" }

func (c AnthropicAPI) String() string {
	return fmt.Sprintf("AnthropicAPI{Model: %q, BaseURL: %q, Key: [hidden]}", c.model(), c.baseURL())
}

func (c AnthropicAPI) Complete(ctx context.Context, prompt string) (string, error) {
	if c.Key == "" {
		return "", fmt.Errorf("%w: ANTHROPIC_API_KEY is not set", ErrUnavailable)
	}
	body, err := json.Marshal(apiRequest{
		Model:        c.model(),
		MaxTokens:    apiMaxTokens,
		OutputConfig: map[string]string{"effort": "low"},
		Fallbacks:    "default",
		Messages:     []apiMessage{{Role: "user", Content: prompt}},
	})
	if err != nil {
		return "", fmt.Errorf("%w: encode request: %v", ErrFailed, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL()+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("%w: build request: %v", ErrFailed, err)
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", c.Key)
	req.Header.Set("anthropic-version", apiVersion)
	req.Header.Set("anthropic-beta", apiFallbackBeta)
	resp, err := c.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%w: call the API: %v", ErrFailed, err)
	}
	defer resp.Body.Close()
	return readAPIResponse(resp)
}

func readAPIResponse(resp *http.Response) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponse))
	if err != nil {
		return "", fmt.Errorf("%w: read API response: %v", ErrFailed, err)
	}
	var parsed apiResponse
	decodeErr := json.Unmarshal(raw, &parsed)
	if resp.StatusCode != http.StatusOK {
		detail := parsed.Error.Message
		if detail == "" {
			detail = string(raw)
		}
		return "", fmt.Errorf("%w: API status %d: %s", ErrFailed, resp.StatusCode, snippet([]byte(detail)))
	}
	if decodeErr != nil {
		return "", fmt.Errorf("%w: read API JSON: %v", ErrFailed, decodeErr)
	}
	if parsed.StopReason == "refusal" {
		return "", fmt.Errorf("%w: the model declined the request", ErrFailed)
	}
	var text strings.Builder
	for _, block := range parsed.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return text.String(), nil
}

func (c AnthropicAPI) model() string {
	if c.Model == "" {
		return DefaultAPIModel
	}
	return c.Model
}

func (c AnthropicAPI) baseURL() string {
	if c.BaseURL == "" {
		return defaultAPIBaseURL
	}
	return strings.TrimRight(c.BaseURL, "/")
}

func (c AnthropicAPI) client() *http.Client {
	if c.Client == nil {
		return http.DefaultClient
	}
	return c.Client
}
