package engine

import (
	"context"
	"time"

	"multimodalchat/internal/attachment"
)

// processAttachment is the fan-in worker for one attachment. The dedup check
// runs before parsing so duplicate content never creates a second parse, a
// second stream entry or a second unit of model context.
func (e *Engine) processAttachment(ctx context.Context, msgID string, att *attachment.Attachment) {
	defer e.wg.Done()

	if keptID, keptMsg := e.dedup.Lookup(att.Hash); keptID != "" {
		e.markDedup(msgID, att, keptID, keptMsg, "duplicate attachment merged before parsing")
		return
	}
	e.dedup.Remember(att.Hash, att.ID, msgID)
	e.archiveDedup(attachment.DedupRecord{
		Hash: att.Hash, KeptID: att.ID, KeptMessage: msgID,
		Reason: "first-seen attachment registered", At: e.now().Format(time.RFC3339Nano),
	})

	e.setStatus(msgID, att.ID, attachment.StatusPending)
	view, err := e.parser.Parse(ctx, att)
	if err != nil {
		e.markFailed(msgID, att, err)
		return
	}
	att.SetParse(view)
	e.setStatus(msgID, att.ID, attachment.StatusParsed)
}

func (e *Engine) setStatus(msgID, attID, status string) {
	att := e.attachmentByID(msgID, attID)
	if att == nil {
		return
	}
	e.mu.Lock()
	att.Status = status
	att.UpdatedAt = e.now()
	e.touchMessageLocked(msgID)
	e.mu.Unlock()
	e.publishAttachment(msgID, att)
}

func (e *Engine) markFailed(msgID string, att *attachment.Attachment, err error) {
	e.mu.Lock()
	att.Status = attachment.StatusFailed
	att.Error = err.Error()
	att.UpdatedAt = e.now()
	e.touchMessageLocked(msgID)
	e.mu.Unlock()

	record := FailedRecord{
		MessageID: msgID, AttachmentID: att.ID, Name: att.Name, Hash: att.Hash,
		Attempt: att.Attempts, Error: err.Error(), Recoverable: true,
		At: e.now().Format(time.RFC3339Nano),
	}
	if appendErr := e.failures.Append(record); appendErr != nil {
		logf("failed to archive failure record: %v", appendErr)
	}
	e.publishAttachment(msgID, att)
}

func (e *Engine) markDedup(msgID string, att *attachment.Attachment, keptID, keptMsg, reason string) {
	e.mu.Lock()
	att.Status = attachment.StatusDedupped
	att.Error = "same content as " + keptID
	att.UpdatedAt = e.now()
	e.touchMessageLocked(msgID)
	e.mu.Unlock()

	e.archiveDedup(attachment.DedupRecord{
		Hash: att.Hash, KeptID: keptID, KeptMessage: keptMsg,
		DuplicateID: att.ID, Reason: reason, At: e.now().Format(time.RFC3339Nano),
	})
	e.publishAttachment(msgID, att)
}

func (e *Engine) archiveDedup(record attachment.DedupRecord) {
	if err := e.dedupLog.Append(record); err != nil {
		logf("failed to archive dedup record: %v", err)
	}
}

func (e *Engine) publishAttachment(msgID string, att *attachment.Attachment) {
	e.stream.Publish("attachment", "attachment state: "+att.Status,
		AttachmentPayload{MessageID: msgID, Attachment: att.AsView()})
}

func (e *Engine) touchMessageLocked(msgID string) {
	if msg, ok := e.messages[msgID]; ok {
		msg.UpdatedAt = e.now()
	}
}

func (e *Engine) attachmentByID(msgID, attID string) *attachment.Attachment {
	e.mu.Lock()
	defer e.mu.Unlock()
	msg, ok := e.messages[msgID]
	if !ok {
		return nil
	}
	for _, part := range msg.Parts {
		if part.Attachment != nil && part.Attachment.ID == attID {
			return part.Attachment
		}
	}
	return nil
}
