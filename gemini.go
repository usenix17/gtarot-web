package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	geminiBaseURL = "https://generativelanguage.googleapis.com"
	// geminiTimeout bounds a whole streamed reply, not just the connect.
	geminiTimeout = 3 * time.Minute
	// maxSSELine is the largest single SSE line accepted from Gemini.
	maxSSELine = 1 << 20
)

// gemini is a minimal streaming client for the Gemini generateContent API.
type gemini struct {
	baseURL string
	model   string
	apiKey  string
	client  *http.Client
}

func newGemini(model, apiKey string) *gemini {
	return &gemini{
		baseURL: geminiBaseURL,
		model:   model,
		apiKey:  apiKey,
		client:  &http.Client{Timeout: geminiTimeout},
	}
}

// open starts a streaming generation and returns the SSE body.
// The key travels in a header so it never appears in URLs or error strings.
func (g *gemini) open(ctx context.Context, prompt string) (io.ReadCloser, error) {
	body, err := json.Marshal(map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]string{{"text": prompt}}},
		},
	})
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:streamGenerateContent?alt=sse",
		g.baseURL, url.PathEscape(g.model))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini request: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		return nil, fmt.Errorf("gemini status %d: %s", resp.StatusCode, detail)
	}
	return resp.Body, nil
}

// readStream parses Gemini SSE events and calls emit for each text chunk.
func readStream(r io.Reader, emit func(string) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxSSELine)
	for scanner.Scan() {
		jsonData, ok := strings.CutPrefix(scanner.Text(), "data: ")
		if !ok {
			continue
		}

		var chunk struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(jsonData), &chunk); err != nil {
			return fmt.Errorf("decode gemini chunk: %w", err)
		}
		if chunk.Error != nil {
			return fmt.Errorf("gemini stream error: %s", chunk.Error.Message)
		}

		for _, candidate := range chunk.Candidates {
			for _, part := range candidate.Content.Parts {
				if part.Text == "" {
					continue
				}
				if err := emit(part.Text); err != nil {
					return err
				}
			}
		}
	}
	return scanner.Err()
}
