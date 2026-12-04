// Package engine orchestrates the shared multimodal message stream: text,
// attachments and tool results all enter one ordered stream, attachment
// parsing runs through a local mock, and retries only reprocess the failed
// fragments while duplicate content is merged instead of re-added.
package engine

import (
	"context"
	"fmt"
	"sync"
	"time"

	"multimodalchat/internal/archive"
	"multimodalchat/internal/attachment"
	"multimodalchat/internal/stream"
)

// Engine wires the stream, mock parser, dedup table and JSON archives.
type Engine struct {
	mu       sync.Mutex
	messages map[string]*Message
	order    []string
	idSeq    int

	stream   *stream.Stream
	parser   attachment.Parser
	dedup    *attachment.DedupTable
	failures *archive.JSONFile[FailedRecord]
	dedupLog *archive.JSONFile[attachment.DedupRecord]

	wg  sync.WaitGroup
	now func() time.Time
}

// New constructs an engine with injectable clock and dependencies.
func New(s *stream.Stream, parser attachment.Parser, dedup *attachment.DedupTable,
	failures *archive.JSONFile[FailedRecord],
	dedupLog *archive.JSONFile[attachment.DedupRecord]) *Engine {
	return &Engine{
		messages: make(map[string]*Message),
		stream:   s,
		parser:   parser,
		dedup:    dedup,
		failures: failures,
		dedupLog: dedupLog,
		now:      time.Now,
	}
}

// Stream exposes the shared ordered stream for SSE subscriptions.
func (e *Engine) Stream() *stream.Stream { return e.stream }

// FailureArchive exposes the failed-attachment JSON archive.
func (e *Engine) FailureArchive() *archive.JSONFile[FailedRecord] { return e.failures }

// DedupArchive exposes the attachment dedup JSON archive.
func (e *Engine) DedupArchive() *archive.JSONFile[attachment.DedupRecord] {
	return e.dedupLog
}

// SendInput is one user submission: text plus zero or more attachments.
type SendInput struct {
	Role        string
	Text        string
	Attachments []*attachment.Attachment
}

// Send creates a message, publishes the text fragment first and then fans the
// attachments out to the local mock parser. All entries land on the same
// stream in arrival order regardless of producer concurrency.
func (e *Engine) Send(ctx context.Context, in SendInput) string {
	e.mu.Lock()
	e.idSeq++
	msgID := fmt.Sprintf("msg-%d", e.idSeq)
	now := e.now()
	if in.Role == "" {
		in.Role = "user"
	}
	msg := &Message{ID: msgID, Role: in.Role, CreatedAt: now, UpdatedAt: now}
	if in.Text != "" {
		msg.Parts = append(msg.Parts, &Part{Kind: PartText, Text: in.Text, OK: true, ArrivedAt: now})
	}
	for _, att := range in.Attachments {
		msg.Parts = append(msg.Parts, &Part{Kind: PartAttachment, Attachment: att, ArrivedAt: att.CreatedAt})
	}
	e.messages[msgID] = msg
	e.order = append(e.order, msgID)
	e.mu.Unlock()

	if in.Text != "" {
		e.stream.Publish("text", "text fragment arrived", TextPayload{MessageID: msgID, Text: in.Text})
	}
	for _, att := range in.Attachments {
		e.wg.Add(1)
		go e.processAttachment(ctx, msgID, att)
	}
	return msgID
}
