package source

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// HTTPProvider reads source pages from a REST endpoint using only the
// standard-library net/http client. It expects GET {BaseURL}/sources/{id}
// to return a JSON object matching the Page type.
type HTTPProvider struct {
	BaseURL string
	Client  *http.Client
}

// NewHTTPProvider constructs a provider with a sane default timeout.
func NewHTTPProvider(baseURL string) *HTTPProvider {
	return &HTTPProvider{
		BaseURL: baseURL,
		Client:  &http.Client{Timeout: 5 * time.Second},
	}
}

// GetPage implements Provider.
func (p *HTTPProvider) GetPage(ctx context.Context, sourceID string) (Page, error) {
	endpoint, err := url.JoinPath(p.BaseURL, "sources", url.PathEscape(sourceID))
	if err != nil {
		return Page{}, fmt.Errorf("build source url: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Page{}, fmt.Errorf("build source request: %w", err)
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return Page{}, fmt.Errorf("fetch source %s: %w", sourceID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return Page{}, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("fetch source %s: unexpected status %d", sourceID, resp.StatusCode)
	}

	var page Page
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return Page{}, fmt.Errorf("decode source %s: %w", sourceID, err)
	}
	return page, nil
}

// GetPages implements Provider via the shared concurrent fetch helper.
func (p *HTTPProvider) GetPages(ctx context.Context, sourceIDs []string) (map[string]Page, error) {
	return FetchConcurrently(ctx, p, sourceIDs)
}
