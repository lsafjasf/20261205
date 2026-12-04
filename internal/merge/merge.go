package merge

import (
	"context"
	"fmt"
	"sync"

	"paragraphmerge/internal/content"
	"paragraphmerge/internal/source"
)

// maxParagraphWorkers bounds the goroutine pool used for concurrent
// paragraph merging.
const maxParagraphWorkers = 4

// MergeDocuments runs a paragraph-level three-way merge of two editors'
// drafts against their common base. Paragraphs are merged concurrently by a
// bounded goroutine pool, and every referenced source page is read through
// the provider interface.
func MergeDocuments(ctx context.Context, base, draftA, draftB content.Draft, provider source.Provider) (*Result, error) {
	if provider == nil {
		return nil, fmt.Errorf("merge: source provider is required")
	}

	baseMap := base.Map()
	mapA := draftA.Map()
	mapB := draftB.Map()
	ids := orderedMergeIDs(base, draftA, draftB)

	type job struct {
		index int
		id    string
	}
	merged := make([]MergedParagraph, len(ids))
	jobs := make(chan job)

	var workerWG sync.WaitGroup
	for range min(maxParagraphWorkers, len(ids)) {
		workerWG.Add(1)
		go func() {
			defer workerWG.Done()
			for j := range jobs {
				basePara, baseOK := baseMap[j.id]
				paraA, okA := mapA[j.id]
				paraB, okB := mapB[j.id]
				merged[j.index] = mergeParagraph(
					j.id,
					pointerOrNil(basePara, baseOK),
					pointerOrNil(paraA, okA),
					pointerOrNil(paraB, okB),
				)
			}
		}()
	}

	for index, id := range ids {
		jobs <- job{index: index, id: id}
	}
	close(jobs)
	workerWG.Wait()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	result := &Result{
		DocumentID: base.DocumentID,
		BaseID:     base.BaseID,
		EditorAID:  draftA.EditorID,
		EditorBID:  draftB.EditorID,
		Paragraphs: merged,
	}

	for index := range merged {
		if merged[index].Conflict != nil {
			result.ConflictIDs = append(result.ConflictIDs, merged[index].ID)
		}
	}

	sourceIDs := make([]string, 0)
	for _, paragraph := range merged {
		sourceIDs = append(sourceIDs, citationSourceIDs(paragraph.Citations)...)
	}
	pages, err := provider.GetPages(ctx, sourceIDs)
	if err != nil {
		return nil, fmt.Errorf("merge: load source pages: %w", err)
	}
	result.SourcePages = pages

	return result, nil
}

func pointerOrNil(paragraph content.Paragraph, ok bool) *content.Paragraph {
	if !ok {
		return nil
	}
	return &paragraph
}

// orderedMergeIDs preserves base document order, then appends paragraphs
// introduced by either editor in their own draft order.
func orderedMergeIDs(base, draftA, draftB content.Draft) []string {
	seen := make(map[string]struct{})
	ids := make([]string, 0)
	add := func(id string) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, id := range base.OrderedIDs() {
		add(id)
	}
	for _, id := range draftA.OrderedIDs() {
		add(id)
	}
	for _, id := range draftB.OrderedIDs() {
		add(id)
	}
	return ids
}
