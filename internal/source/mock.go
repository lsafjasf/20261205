package source

import (
	"context"
	"sync"
)

// MockProvider serves source pages from an in-memory local mock.
type MockProvider struct {
	pages map[string]Page
}

// NewMockProvider builds a provider from an explicit page set.
func NewMockProvider(pages []Page) *MockProvider {
	m := &MockProvider{pages: make(map[string]Page, len(pages))}
	for _, p := range pages {
		m.pages[p.SourceID] = p
	}
	return m
}

// DefaultMockProvider returns the local mock pages referenced by the mock
// drafts in the content package.
func DefaultMockProvider() *MockProvider {
	return NewMockProvider([]Page{
		{SourceID: "src-1", Title: "Go 同步原语文档", URL: "https://example.test/sync", Domain: "example.test", Excerpt: "sync 包提供 Mutex、WaitGroup 等同步原语。", Retrieved: "2026-12-05T09:00:00Z"},
		{SourceID: "src-2", Title: "结构化合并实践", URL: "https://example.test/merge", Domain: "example.test", Excerpt: "三路合并按结构化单元降低冲突范围。", Retrieved: "2026-12-05T09:01:00Z"},
		{SourceID: "src-3", Title: "context 包指南", URL: "https://example.test/context", Domain: "example.test", Excerpt: "context 负责跨 API 边界传递取消信号与截止时间。", Retrieved: "2026-12-05T09:02:00Z"},
		{SourceID: "src-4", Title: "标准库能力清单", URL: "https://example.test/stdlib", Domain: "example.test", Excerpt: "net/http、encoding/json、sync 等均为标准库内置能力。", Retrieved: "2026-12-05T09:03:00Z"},
		{SourceID: "src-5", Title: "新增段落审计", URL: "https://example.test/audit", Domain: "example.test", Excerpt: "新增内容需要记录创建者与创建时间。", Retrieved: "2026-12-05T09:04:00Z"},
	})
}

// GetPage implements Provider.
func (m *MockProvider) GetPage(_ context.Context, sourceID string) (Page, error) {
	page, ok := m.pages[sourceID]
	if !ok {
		return Page{}, ErrNotFound
	}
	return page, nil
}

// GetPages implements Provider, fetching every requested page concurrently
// with goroutines coordinated through sync.WaitGroup.
func (m *MockProvider) GetPages(ctx context.Context, sourceIDs []string) (map[string]Page, error) {
	return FetchConcurrently(ctx, m, sourceIDs)
}

// FetchConcurrently runs provider.GetPage for each source ID in its own
// goroutine. It is shared by all Provider implementations and relies only
// on standard-library synchronization.
func FetchConcurrently(ctx context.Context, provider Provider, sourceIDs []string) (map[string]Page, error) {
	ids := DedupIDs(sourceIDs)
	type result struct {
		id   string
		page Page
		err  error
	}

	results := make(chan result, len(ids))
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(sourceID string) {
			defer wg.Done()
			page, err := provider.GetPage(ctx, sourceID)
			results <- result{id: sourceID, page: page, err: err}
		}(id)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	out := make(map[string]Page, len(ids))
	for res := range results {
		if res.err != nil {
			return nil, res.err
		}
		out[res.id] = res.page
	}
	return out, nil
}
