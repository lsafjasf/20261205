package engine

import (
	"sort"
	"time"

	"multimodalchat/internal/attachment"
)

// PartView is the JSON-safe rendering of one message fragment.
type PartView struct {
	Kind       string           `json:"kind"`
	Text       string           `json:"text,omitempty"`
	Attachment *attachment.View `json:"attachment,omitempty"`
	ToolCall   string           `json:"toolCall,omitempty"`
	ToolOutput string           `json:"toolOutput,omitempty"`
	OK         bool             `json:"ok"`
	ArrivedAt  time.Time        `json:"arrivedAt"`
}

// MessageView is a message with rolled-up status and rendered fragments.
type MessageView struct {
	ID          string     `json:"id"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	Parts       []PartView `json:"parts"`
	FailedCount int        `json:"failedCount"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Views returns all messages in submission order for the conversation page.
func (e *Engine) Views() []MessageView {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := make([]MessageView, 0, len(e.order))
	for _, id := range e.order {
		msg := e.messages[id]
		view := MessageView{
			ID: msg.ID, Role: msg.Role, Status: msg.Status(),
			CreatedAt: msg.CreatedAt, UpdatedAt: msg.UpdatedAt,
			Parts: make([]PartView, 0, len(msg.Parts)),
		}
		for _, part := range msg.Parts {
			pv := PartView{Kind: part.Kind, OK: part.OK, ArrivedAt: part.ArrivedAt}
			switch part.Kind {
			case PartText:
				pv.Text = part.Text
			case PartAttachment:
				attView := part.Attachment.AsView()
				pv.Attachment = &attView
				if part.Attachment.Status == attachment.StatusFailed {
					view.FailedCount++
				}
			case PartToolResult:
				pv.ToolCall = part.ToolCall
				pv.ToolOutput = part.ToolOutput
			}
			view.Parts = append(view.Parts, pv)
		}
		out = append(out, view)
	}
	return out
}

// StreamSnapshot renders the ordered stream events for debugging/JSON API.
func (e *Engine) StreamSnapshot() []streamEventView {
	events := e.stream.Snapshot()
	out := make([]streamEventView, 0, len(events))
	for _, event := range events {
		out = append(out, streamEventView{Seq: event.Seq, Kind: event.Kind, Message: event.Message, Payload: event.Payload})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

type streamEventView struct {
	Seq     int64  `json:"seq"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Payload any    `json:"payload"`
}
