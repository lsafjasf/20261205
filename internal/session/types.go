// Package session defines the core AI session data model.
// Only the Go standard library is used.
package session

import "time"

// Citation is a reference from an assistant message back to a source
// message or external URI. SourceMessageID lets citations keep pointing
// at their original source even after an import remaps message IDs.
type Citation struct {
	ID              string `json:"id"`
	MessageID       string `json:"message_id"`        // message that holds this citation
	SourceMessageID string `json:"source_message_id"` // original source message
	SourceURI       string `json:"source_uri,omitempty"`
	Title           string `json:"title"`
	Quote           string `json:"quote"`
	StartOffset     int    `json:"start_offset"`
	EndOffset       int    `json:"end_offset"`
}

// ToolCall records a single tool invocation made while producing a message.
type ToolCall struct {
	ID         string `json:"id"`
	MessageID  string `json:"message_id"`
	Name       string `json:"name"`
	Arguments  string `json:"arguments"` // raw JSON arguments
	Result     string `json:"result"`
	APIToken   string `json:"api_token,omitempty"` // sensitive
	DurationMs int64  `json:"duration_ms"`
}

// Message is one turn in the conversation.
type Message struct {
	ID             string     `json:"id"`
	Role           string     `json:"role"` // user | assistant | tool
	Content        string     `json:"content"`
	AuthorEmail    string     `json:"author_email,omitempty"` // sensitive
	ClientIP       string     `json:"client_ip,omitempty"`    // sensitive
	CreatedAt      time.Time  `json:"created_at"`
	ModelVersionID string     `json:"model_version_id,omitempty"`
	Citations      []Citation `json:"citations,omitempty"`
	ToolCalls      []ToolCall `json:"tool_calls,omitempty"`
}

// ModelVersion describes the model that produced assistant messages.
// The original records are served by the local mock server.
type ModelVersion struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Version          string `json:"version"`
	Provider         string `json:"provider"`
	InternalEndpoint string `json:"internal_endpoint,omitempty"` // sensitive
}

// HumanEditSummary summarizes a manual edit made to a message.
// The collection is stored in a standalone JSON file.
type HumanEditSummary struct {
	MessageID    string    `json:"message_id"`
	Editor       string    `json:"editor"` // sensitive
	EditedAt     time.Time `json:"edited_at"`
	Summary      string    `json:"summary"`
	WordsChanged int       `json:"words_changed"`
}

// Session is a full conversation.
type Session struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	OwnerID   string    `json:"owner_id"` // sensitive
	CreatedAt time.Time `json:"created_at"`
	Messages  []Message `json:"messages"`
}
