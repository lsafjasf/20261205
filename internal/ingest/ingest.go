package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"costattribution/internal/domain"
)

func FromMock(ctx context.Context, baseURL string) (domain.EventsArchive, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	calls, err := fetchArchive(ctx, client, baseURL+"/v1/calls")
	if err != nil {
		return domain.EventsArchive{}, fmt.Errorf("fetch calls: %w", err)
	}
	tools, err := fetchArchive(ctx, client, baseURL+"/v1/tool-fees")
	if err != nil {
		return domain.EventsArchive{}, fmt.Errorf("fetch tool fees: %w", err)
	}
	events := append(calls.Events, tools.Events...)
	if err := domain.ValidateEvents(events); err != nil {
		return domain.EventsArchive{}, err
	}
	return domain.EventsArchive{
		SchemaVersion: 1,
		Source:        baseURL + " (local mock)",
		FetchedAt:     time.Now().UTC(),
		Events:        events,
	}, nil
}

func Merge(existing domain.EventsArchive, incoming domain.EventsArchive) domain.EventsArchive {
	byID := make(map[string]domain.Event, len(existing.Events))
	for _, event := range existing.Events {
		byID[event.ID] = event
	}
	for _, event := range incoming.Events {
		byID[event.ID] = event
	}
	var events []domain.Event
	for _, event := range byID {
		events = append(events, event)
	}
	domain.SortEvents(events)
	return domain.EventsArchive{
		SchemaVersion: 1,
		Source:        incoming.Source,
		FetchedAt:     time.Now().UTC(),
		Events:        events,
	}
}

func fetchArchive(ctx context.Context, client *http.Client, url string) (domain.EventsArchive, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return domain.EventsArchive{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return domain.EventsArchive{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return domain.EventsArchive{}, fmt.Errorf("%s returned %s", url, resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return domain.EventsArchive{}, err
	}
	var archive domain.EventsArchive
	if err := json.Unmarshal(raw, &archive); err != nil {
		return domain.EventsArchive{}, err
	}
	return archive, nil
}
