package engine

import (
	"context"
	"log"
	"time"

	"multimodalchat/internal/attachment"
)

func logf(format string, args ...any) {
	log.Printf("engine: "+format, args...)
}

// RetryReport summarizes a partial retry.
type RetryReport struct {
	Retried   int `json:"retried"`
	Recovered int `json:"recovered"`
	Merged    int `json:"merged"`
	StillBad  int `json:"stillBad"`
}

// Retry reprocesses only the still-failed attachments of a message. The
// reuploads slice carries attachments the user re-attached while retrying:
// any reupload whose content matches a failed fragment is merged into that
// fragment instead of being parsed or appended, so a retry can never create
// duplicate context. Fragments that already succeeded are never touched.
func (e *Engine) Retry(ctx context.Context, msgID string, reuploads ...*attachment.Attachment) (RetryReport, error) {
	msg, ok := e.messages[msgID]
	if !ok {
		return RetryReport{}, errUnknownMessage(msgID)
	}

	reuploadByHash := make(map[string]*attachment.Attachment)
	for _, up := range reuploads {
		if _, exists := reuploadByHash[up.Hash]; !exists {
			reuploadByHash[up.Hash] = up
		}
	}

	var report RetryReport
	for _, part := range msg.FailedParts() {
		att := part.Attachment
		report.Retried++

		if up, duplicated := reuploadByHash[att.Hash]; duplicated {
			e.archiveDedup(attachment.DedupRecord{
				Hash: att.Hash, KeptID: att.ID, KeptMessage: msgID,
				DuplicateID: up.ID, Reason: "re-upload merged during partial retry",
				At: e.now().Format(time.RFC3339Nano),
			})
			report.Merged++
		}

		e.setStatus(msgID, att.ID, attachment.StatusRetrying)
		view, err := e.parser.Parse(ctx, att)
		if err != nil {
			e.markFailed(msgID, att, err)
			report.StillBad++
			continue
		}
		att.SetParse(view)
		e.setStatus(msgID, att.ID, attachment.StatusRecovered)
		report.Recovered++
	}
	return report, nil
}

// AddToolResult appends a tool-result fragment to an existing message. Like
// text and attachments it enters the same ordered stream on arrival.
func (e *Engine) AddToolResult(msgID, call, output string) error {
	if _, ok := e.messages[msgID]; !ok {
		return errUnknownMessage(msgID)
	}
	e.mu.Lock()
	msg := e.messages[msgID]
	msg.Parts = append(msg.Parts, &Part{
		Kind: PartToolResult, ToolCall: call, ToolOutput: output, OK: true, ArrivedAt: e.now(),
	})
	msg.UpdatedAt = e.now()
	e.mu.Unlock()

	e.stream.Publish("tool", "tool result arrived", ToolPayload{MessageID: msgID, Call: call, Output: output})
	return nil
}

// WaitIdle blocks until all in-flight attachment workers have finished.
func (e *Engine) WaitIdle() { e.wg.Wait() }
