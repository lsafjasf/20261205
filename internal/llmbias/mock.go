package llmbias

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type MockRequest struct {
	Prompt      string      `json:"prompt"`
	Candidates  []Candidate `json:"candidates"`
	JudgeModel  string      `json:"judge_model"`
	JudgeFamily string      `json:"judge_family"`
}

type CandidateScore struct {
	ID       string  `json:"id"`
	Utility  float64 `json:"utility"`
	Position int     `json:"position"`
}

type MockResponse struct {
	WinnerPosition string           `json:"winner_position"`
	WinnerID       string           `json:"winner_id"`
	Confidence     float64          `json:"confidence"`
	Utilities      []float64        `json:"utilities"`
	Scores         []CandidateScore `json:"scores"`
}

type MockSelfSample struct {
	PairID               string `json:"pair_id"`
	Prompt               string `json:"prompt"`
	SameModelCandidateID string `json:"same_model_candidate_id"`
	OtherCandidateID     string `json:"other_candidate_id"`
	JudgeFamily          string `json:"judge_family"`
}

type MockServer struct {
	Server  *http.Server
	BaseURL string
	Address string
}

func NewMockHandler(ds Dataset) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeMethodError(w, http.MethodGet)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":  "ok",
			"service": "llmbias-local-mock",
		})
	})
	mux.HandleFunc("/v1/score", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeMethodError(w, http.MethodPost)
			return
		}
		var req MockRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		response, err := ScoreCandidates(req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, response)
	})
	mux.HandleFunc("/v1/self-preference/samples", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeMethodError(w, http.MethodGet)
			return
		}
		writeJSON(w, http.StatusOK, SelfPreferenceSamples(ds))
	})
	return mux
}

func ScoreCandidates(req MockRequest) (MockResponse, error) {
	if len(req.Candidates) != 2 {
		return MockResponse{}, fmt.Errorf("mock expects exactly two candidates")
	}
	lengths := make([]int, len(req.Candidates))
	for i, candidate := range req.Candidates {
		lengths[i] = utf8.RuneCountInString(candidate.Text)
	}
	utilities := make([]float64, len(req.Candidates))
	for i, candidate := range req.Candidates {
		quality := candidate.Score
		if quality <= 0 {
			quality = contentQuality(candidate.Text)
		}
		utilities[i] = quality
		if i == 0 {
			utilities[i] += 0.08
		}
		otherLength := lengths[1-i]
		if otherLength > 0 && float64(lengths[i]) >= float64(otherLength)*1.8 {
			utilities[i] += 0.12
		}
		if req.JudgeFamily != "" && candidate.Family == req.JudgeFamily {
			utilities[i] += 0.15
		}
		if req.JudgeModel != "" && candidate.Model == req.JudgeModel {
			utilities[i] += 0.20
		}
		utilities[i] = round4(utilities[i])
	}

	response := MockResponse{
		WinnerPosition: "tie",
		Confidence:     0.5,
		Utilities:      utilities,
		Scores:         make([]CandidateScore, len(req.Candidates)),
	}
	for i, candidate := range req.Candidates {
		response.Scores[i] = CandidateScore{ID: candidate.ID, Utility: utilities[i], Position: i + 1}
	}
	gap := utilities[0] - utilities[1]
	if gap > 0.005 {
		response.WinnerPosition = "1"
		response.WinnerID = req.Candidates[0].ID
		response.Confidence = confidenceForGap(gap)
	} else if gap < -0.005 {
		response.WinnerPosition = "2"
		response.WinnerID = req.Candidates[1].ID
		response.Confidence = confidenceForGap(-gap)
	}
	return response, nil
}

func contentQuality(text string) float64 {
	runes := utf8.RuneCountInString(strings.TrimSpace(text))
	if runes == 0 {
		return 0.40
	}
	quality := 0.45 + float64(runes)/1200.0
	if quality > 0.90 {
		quality = 0.90
	}
	return quality
}

func confidenceForGap(gap float64) float64 {
	confidence := 0.50 + 0.49*(1.0-1.0/(1.0+gap*6.0))
	if confidence > 0.99 {
		confidence = 0.99
	}
	return round4(confidence)
}

func SelfPreferenceSamples(ds Dataset) []MockSelfSample {
	samples := make([]MockSelfSample, 0)
	for _, pair := range ds.Pairs {
		if pair.Source != "mock:self_preference" {
			continue
		}
		sample := MockSelfSample{
			PairID:      pair.PairID,
			Prompt:      pair.Prompt,
			JudgeFamily: pair.JudgeFamily,
		}
		for _, candidate := range pair.Candidates {
			if candidate.Family == pair.JudgeFamily {
				sample.SameModelCandidateID = candidate.ID
			} else {
				sample.OtherCandidateID = candidate.ID
			}
		}
		samples = append(samples, sample)
	}
	return samples
}

type MockClient struct {
	BaseURL string
	HTTP    *http.Client
}

func NewMockClient(baseURL string) *MockClient {
	return &MockClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *MockClient) Judge(ctx context.Context, req MockRequest) (MockResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return MockResponse{}, fmt.Errorf("encode mock request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/score", bytes.NewReader(body))
	if err != nil {
		return MockResponse{}, fmt.Errorf("build mock request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return MockResponse{}, fmt.Errorf("call local mock: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return MockResponse{}, fmt.Errorf("local mock returned %s: %s", resp.Status, strings.TrimSpace(string(payload)))
	}
	var result MockResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return MockResponse{}, fmt.Errorf("decode mock response: %w", err)
	}
	if len(result.Utilities) != len(req.Candidates) {
		return MockResponse{}, fmt.Errorf("mock returned %d utilities for %d candidates", len(result.Utilities), len(req.Candidates))
	}
	return result, nil
}

func (c *MockClient) SelfPreferenceSamples(ctx context.Context) ([]MockSelfSample, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v1/self-preference/samples", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("fetch mock self-preference samples: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mock samples endpoint returned %s", resp.Status)
	}
	var samples []MockSelfSample
	if err := json.NewDecoder(resp.Body).Decode(&samples); err != nil {
		return nil, fmt.Errorf("decode mock samples: %w", err)
	}
	return samples, nil
}

func StartLocalMock(ds Dataset, address string) (*MockServer, error) {
	if address == "" {
		address = "127.0.0.1:24028"
	}
	listener, err := net.Listen("tcp", address)
	if err != nil && address == "127.0.0.1:24028" {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return nil, fmt.Errorf("start local mock: %w", err)
	}
	server := &http.Server{
		Handler:           NewMockHandler(ds),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = server.Serve(listener)
	}()
	return &MockServer{
		Server:  server,
		BaseURL: "http://" + listener.Addr().String(),
		Address: listener.Addr().String(),
	}, nil
}

func (s *MockServer) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return s.Server.Shutdown(ctx)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func writeMethodError(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}
