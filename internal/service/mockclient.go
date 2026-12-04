package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// MockClient calls the local mock generator service over loopback HTTP.
type MockClient struct {
	BaseURL string
	HTTP    *http.Client
}

// NewMockClient builds a client pointed at the local mock generator.
func NewMockClient(baseURL string) *MockClient {
	return &MockClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 5 * time.Second},
	}
}

// Regenerate posts the sentence to the local mock and decodes its answer.
func (c *MockClient) Regenerate(req RegenRequest) (RegenResult, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return RegenResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.BaseURL+"/regenerate", bytes.NewReader(body))
	if err != nil {
		return RegenResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return RegenResult{}, fmt.Errorf("mock generator call failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return RegenResult{}, fmt.Errorf("mock generator status %d", resp.StatusCode)
	}
	var result RegenResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return RegenResult{}, err
	}
	return result, nil
}

// Ensure MockClient satisfies Generator.
var _ Generator = (*MockClient)(nil)
