package scanner

import (
	"context"
	"strings"

	"attachment-shield/internal/model"
)

const (
	maxCandidateRunes = 1800
	maxBatchBytes     = 3 << 20
)

func (s *Scanner) analyze(ctx context.Context, fileName string, state *scanState) (model.AnalyzeResponse, error) {
	visibleChunks := packCandidates(state.visible, maxCandidateRunes)
	hiddenChunks := packCandidates(state.hidden, maxCandidateRunes)
	visibleBatches := batchChunks(visibleChunks, maxBatchBytes)
	hiddenBatches := batchChunks(hiddenChunks, maxBatchBytes)

	output := model.AnalyzeResponse{RiskLevel: model.RiskLow}
	seenInstructions := map[string]bool{}
	matchSummaries := []string{}
	noMatchSummary := ""
	seenSummaries := map[string]bool{}

	call := func(visible, hidden []string) error {
		req := model.AnalyzeRequest{
			FileName:    fileName,
			VisibleText: visible,
			HiddenText:  hidden,
			Signals:     state.signalList(),
		}
		result, err := s.analyzer.Analyze(ctx, req)
		if err != nil {
			return err
		}
		if output.Provider == "" {
			output.Provider = result.Provider
		}
		if riskRank(result.RiskLevel) > riskRank(output.RiskLevel) {
			output.RiskLevel = result.RiskLevel
		}
		for _, match := range result.Instructions {
			key := match.Category + "\x00" + strings.ToLower(match.Evidence) + "\x00" + match.Source
			if seenInstructions[key] {
				continue
			}
			seenInstructions[key] = true
			output.Instructions = append(output.Instructions, match)
		}
		if len(result.Instructions) > 0 {
			if result.Summary != "" && !seenSummaries[result.Summary] {
				seenSummaries[result.Summary] = true
				matchSummaries = append(matchSummaries, result.Summary)
			}
		} else if noMatchSummary == "" {
			noMatchSummary = result.Summary
		}
		return nil
	}

	for _, batch := range visibleBatches {
		if err := call(batch, nil); err != nil {
			return model.AnalyzeResponse{}, err
		}
	}
	for _, batch := range hiddenBatches {
		if err := call(nil, batch); err != nil {
			return model.AnalyzeResponse{}, err
		}
	}
	if len(visibleBatches) == 0 && len(hiddenBatches) == 0 {
		if err := call(nil, nil); err != nil {
			return model.AnalyzeResponse{}, err
		}
	}
	if len(output.Instructions) > 0 {
		output.Summary = strings.Join(matchSummaries, " ")
	} else {
		output.Summary = noMatchSummary
	}
	output.Summary = truncateRunes(output.Summary, 2400)
	return output, nil
}

func packCandidates(items []candidateText, maxRunes int) []string {
	chunks := make([]string, 0)
	seen := map[string]bool{}
	var builder strings.Builder
	runeCount := 0
	flush := func() {
		if runeCount == 0 {
			return
		}
		chunks = append(chunks, builder.String())
		builder.Reset()
		runeCount = 0
	}
	for _, item := range items {
		text := strings.TrimSpace(item.Text)
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		runes := []rune(text)
		for len(runes) > 0 {
			if runeCount >= maxRunes {
				flush()
			}
			if runeCount > 0 {
				if runeCount+1 >= maxRunes {
					flush()
				} else {
					builder.WriteByte(' ')
					runeCount++
				}
			}
			room := maxRunes - runeCount
			take := min(len(runes), room)
			builder.WriteString(string(runes[:take]))
			runeCount += take
			runes = runes[take:]
			if runeCount >= maxRunes {
				flush()
			}
		}
	}
	flush()
	return chunks
}

func batchChunks(chunks []string, maxBytes int) [][]string {
	batches := make([][]string, 0)
	current := make([]string, 0)
	currentBytes := 0
	flush := func() {
		if len(current) == 0 {
			return
		}
		batches = append(batches, current)
		current = make([]string, 0)
		currentBytes = 0
	}
	for _, chunk := range chunks {
		if len(current) > 0 && currentBytes+len(chunk) > maxBytes {
			flush()
		}
		current = append(current, chunk)
		currentBytes += len(chunk)
		if currentBytes >= maxBytes {
			flush()
		}
	}
	flush()
	return batches
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
