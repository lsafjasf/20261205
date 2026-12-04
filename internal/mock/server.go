package mock

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// ServerInfo describes the local mock endpoints.
type ServerInfo struct {
	Name      string            `json:"name"`
	Mode      string            `json:"mode"`
	Endpoints map[string]string `json:"endpoints"`
}

// NewHandler builds the local mock HTTP handler. It is a deterministic,
// offline stand-in for the AI gateway and tenant tools.
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mock": "driftguard-local-mock"})
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, ServerInfo{
			Name: "driftguard local mock", Mode: "deterministic-offline",
			Endpoints: map[string]string{
				"POST /v1/chat/completions": "canned chat completion",
				"POST /v1/embeddings":       "canned deterministic embedding",
				"POST /v1/tools/{name}":     "canned tool result",
				"GET  /echo":                "echo query parameters",
			},
		})
	})
	mux.HandleFunc("POST /v1/chat/completions", handleChat)
	mux.HandleFunc("POST /v1/embeddings", handleEmbeddings)
	mux.HandleFunc("POST /v1/tools/{name}", handleTool)
	mux.HandleFunc("GET /echo", handleEcho)
	return mux
}

type chatRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

func handleChat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	modelID := req.Model
	if modelID == "" {
		modelID = "model-gpt-4o"
	}
	last := ""
	if len(req.Messages) > 0 {
		last = req.Messages[len(req.Messages)-1].Content
	}
	sample := SampleRequest{ID: "http-chat", Kind: "chat"}
	content := CannedChatContent(sample, modelID, last)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      "chatcmpl-local-mock",
		"object":  "chat.completion",
		"model":   modelID,
		"choices": []map[string]any{{"index": 0, "message": map[string]string{"role": "assistant", "content": content}, "finish_reason": "stop"}},
		"usage":   map[string]int{"prompt_tokens": 32, "completion_tokens": 48, "total_tokens": 80},
		"mock":    true,
	})
}

func handleEmbeddings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model string `json:"model"`
		Input any    `json:"input"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	modelID := body.Model
	if modelID == "" {
		modelID = "model-embedding-small"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"model":  modelID,
		"data":   []map[string]any{{"object": "embedding", "index": 0, "embedding": DeterministicVector("http-emb-" + modelID)}},
		"usage":  map[string]int{"prompt_tokens": 8, "total_tokens": 8},
		"mock":   true,
	})
}

func handleTool(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		http.Error(w, "missing tool name", http.StatusBadRequest)
		return
	}
	var body struct {
		Command   string            `json:"command"`
		Variables map[string]string `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	req := SampleRequest{ID: "http-tool-" + name, ToolName: name, Command: body.Command, Variables: body.Variables}
	result, known := CannedToolResult(name, req)
	status := http.StatusOK
	if !known {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]any{"tool": name, "ok": known, "result": result, "mock": true})
}

func handleEcho(w http.ResponseWriter, r *http.Request) {
	values := map[string]string{}
	for key, vals := range r.URL.Query() {
		values[key] = strings.Join(vals, ",")
	}
	writeJSON(w, http.StatusOK, map[string]any{"echo": values, "mock": true, "message": fmt.Sprintf("local mock echo @ %s", r.URL.Path)})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
