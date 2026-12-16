// Package llm is a client for OpenAI-compatible chat completion APIs with tool calling.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Message is a wire chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Function describes a callable tool; Parameters is a JSON schema.
type Function struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// Tool is one entry of the request's tool list.
type Tool struct {
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

// Request is the body of POST /chat/completions.
type Request struct {
	Model           string    `json:"model"`
	Messages        []Message `json:"messages"`
	Tools           []Tool    `json:"tools,omitempty"`
	MaxTokens       int       `json:"max_tokens,omitempty"`
	Temperature     float64   `json:"temperature"`
	ReasoningEffort string    `json:"reasoning_effort,omitempty"`
}

// ToolCall is a tool the model asked for. Arguments is the raw JSON text it wrote.
type ToolCall struct {
	Name      string
	Arguments string
}

// Reply is the model's answer: text, tool calls or both.
type Reply struct {
	Content   string
	ToolCalls []ToolCall
}

// IClient sends one completion request.
type IClient interface {
	Complete(ctx context.Context, req Request) (*Reply, error)
}

type client struct {
	baseURL, apiKey string
	http            *http.Client
}

// NewClient builds a client for baseURL (".../v1") authenticating with apiKey.
func NewClient(baseURL, apiKey string, timeout time.Duration) IClient {
	return &client{baseURL: baseURL, apiKey: apiKey, http: &http.Client{Timeout: timeout}}
}

const maxResponse = 1 << 20

// Complete never returns the vendor's error body, which may echo the prompt.
func (c *client) Complete(ctx context.Context, req Request) (*Reply, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Authorization", "Bearer "+c.apiKey)
	resp, err := c.http.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model vendor returned %d", resp.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode model response: %w", err)
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("model returned no choices")
	}
	m := out.Choices[0].Message
	reply := &Reply{Content: m.Content}
	for _, t := range m.ToolCalls {
		reply.ToolCalls = append(reply.ToolCalls, ToolCall{Name: t.Function.Name, Arguments: t.Function.Arguments})
	}
	return reply, nil
}
