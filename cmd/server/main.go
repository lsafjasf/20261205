// Command server runs a local mock streaming Markdown renderer.
//
// It serves a streaming render page, streams confirmed Markdown blocks over
// SSE, persists confirmed paragraphs plus the interruption offset to a JSON
// checkpoint file, and supports resuming an interrupted stream.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"streammd/internal/mock"
	"streammd/internal/streammd"
)

type config struct {
	addr      string
	ckptPath  string
	chunkSize int
	interval  time.Duration
	genPath   string
}

func main() {
	var cfg config
	flag.StringVar(&cfg.addr, "addr", ":8080", "listen address")
	flag.StringVar(&cfg.ckptPath, "ckpt", "artifacts/checkpoint.json", "checkpoint JSON file")
	flag.IntVar(&cfg.chunkSize, "chunk", 24, "mock packet size in bytes")
	flag.DurationVar(&cfg.interval, "interval", 60*time.Millisecond, "delay between packets")
	flag.StringVar(&cfg.genPath, "gen", "", "generate a standalone HTML snapshot to this path and exit")
	flag.Parse()

	src := mock.NewSource(cfg.chunkSize)

	if cfg.genPath != "" {
		if err := generateSnapshot(cfg.genPath, cfg.ckptPath, src); err != nil {
			log.Fatal(err)
		}
		log.Printf("snapshot written to %s", cfg.genPath)
		return
	}

	srv := &server{cfg: cfg, src: src}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", srv.handlePage)
	mux.HandleFunc("GET /stream", srv.handleStream)
	mux.HandleFunc("GET /snapshot", srv.handleSnapshot)
	log.Printf("listening on %s (chunk=%dB, ckpt=%s)", cfg.addr, cfg.chunkSize, cfg.ckptPath)
	log.Fatal(http.ListenAndServe(cfg.addr, mux))
}

type server struct {
	cfg config
	src *mock.Source
}

func (s *server) handlePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, renderPage)
}

func (s *server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	blocks, done := s.currentBlocks()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, snapshotHTML(streammd.RenderBlocks(blocks), done))
}

// currentBlocks returns the confirmed blocks from the checkpoint, or the
// fully parsed document when no checkpoint exists.
func (s *server) currentBlocks() ([]string, bool) {
	if ck, _ := streammd.LoadCheckpoint(s.cfg.ckptPath); ck != nil {
		return ck.Blocks, ck.Done
	}
	var p streammd.Parser
	for _, chunk := range s.src.ChunksFrom(0) {
		p.Feed(chunk)
	}
	p.Finalize()
	return p.Confirmed(), true
}

func generateSnapshot(path, ckptPath string, src *mock.Source) error {
	s := &server{cfg: config{ckptPath: ckptPath}, src: src}
	blocks, done := s.currentBlocks()
	return os.WriteFile(path, []byte(snapshotHTML(streammd.RenderBlocks(blocks), done)), 0o644)
}

type sseEvent struct {
	Blocks []string `json:"blocks,omitempty"`
	HTML   string   `json:"html,omitempty"`
	Offset int      `json:"offset,omitempty"`
	Done   bool     `json:"done,omitempty"`
}

func (s *server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	send := func(event string, payload sseEvent) bool {
		data, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	var parser streammd.Parser
	offset := 0
	if r.URL.Query().Get("resume") == "1" {
		ck, err := streammd.LoadCheckpoint(s.cfg.ckptPath)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if ck != nil {
			// ck.Tail already covers the unconfirmed bytes right after
			// ck.Offset, so streaming resumes past both.
			offset = ck.Offset + len(ck.Tail)
			parser.Restore(ck.Offset, ck.Blocks, ck.Tail)
			// Replay confirmed blocks so the client keeps pre-interruption
			// content.
			if !send("restore", sseEvent{Blocks: renderEach(ck.Blocks), Offset: ck.Offset, Done: ck.Done}) {
				return
			}
		}
	}

	cut, _ := strconv.Atoi(r.URL.Query().Get("cut"))
	save := func(done bool) {
		if err := streammd.SaveCheckpoint(s.cfg.ckptPath, parser.Snapshot(done)); err != nil {
			log.Printf("checkpoint save failed: %v", err)
		}
	}

	for i, chunk := range s.src.ChunksFrom(offset) {
		if cut > 0 && i >= cut {
			save(false)
			send("interrupted", sseEvent{Offset: parser.Offset()})
			return
		}
		for _, block := range parser.Feed(chunk) {
			if !send("block", sseEvent{HTML: streammd.RenderBlock(block)}) {
				save(false)
				return
			}
		}
		save(false)
		select {
		case <-r.Context().Done():
			save(false)
			return
		case <-time.After(s.cfg.interval):
		}
	}

	for _, block := range parser.Finalize() {
		if !send("block", sseEvent{HTML: streammd.RenderBlock(block)}) {
			save(false)
			return
		}
	}
	save(true)
	send("done", sseEvent{Offset: parser.Offset(), Done: true})
}

func renderEach(blocks []string) []string {
	out := make([]string, len(blocks))
	for i, block := range blocks {
		out[i] = streammd.RenderBlock(block)
	}
	return out
}
