// Package web wires the ledger, circuit controller, local mock model and
// pipeline into the HTTP dashboard: /budget and /availability pages plus the
// JSON APIs used by the zero-dependency static front-end.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"runtime"
	"time"

	"ebudget/internal/advisor"
	"ebudget/internal/budget"
	"ebudget/internal/circuit"
	"ebudget/internal/model"
	"ebudget/internal/pipeline"
)

//go:embed assets
var assetsFS embed.FS

// Options configures the web Server.
type Options struct {
	OverridePath  string
	BaseURL       string // loopback base URL used by the pipeline -> mock calls
	ProbeInterval time.Duration
	RecoverPause  time.Duration
	Logger        *log.Logger
	Now           func() time.Time
}

// Server holds all runtime components.
type Server struct {
	ledger *budget.Ledger
	ctrl   *circuit.Controller
	mock   *model.Mock
	exec   *pipeline.Executor
	store  *circuit.Store
	logger *log.Logger
	now    func() time.Time

	probeInterval time.Duration
	recoverPause  time.Duration

	budgetPage     []byte
	availabilityPg []byte
}

// New constructs a Server with default in-memory components.
func New(opts Options) *Server {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = log.New(os.Stderr, "", log.LstdFlags)
	}
	overridePath := opts.OverridePath
	if overridePath == "" {
		overridePath = "override.json"
	}
	store := circuit.NewStore(overridePath)
	ctrl := circuit.New(circuit.DefaultConfig())
	if saved, err := store.Load(); err == nil && saved != nil {
		// A previously persisted override (even expired) is restored so the
		// page can show its recorded expiry; Active() gates enforcement.
		ctrl.SetOverride(saved)
	}
	mockModel := model.New(model.DefaultConfig())
	baseURL := opts.BaseURL
	if baseURL == "" {
		baseURL = "http://127.0.0.1:18091"
	}
	probeInterval := opts.ProbeInterval
	if probeInterval <= 0 {
		probeInterval = time.Second
	}
	recoverPause := opts.RecoverPause
	if recoverPause <= 0 {
		recoverPause = 600 * time.Millisecond
	}
	budgetPage, _ := assetsFS.ReadFile("assets/budget.html")
	availabilityPage, _ := assetsFS.ReadFile("assets/availability.html")

	return &Server{
		ledger:         budget.NewLedger(),
		ctrl:           ctrl,
		mock:           mockModel,
		exec:           pipeline.NewExecutor(baseURL),
		store:          store,
		logger:         logger,
		now:            now,
		probeInterval:  probeInterval,
		recoverPause:   recoverPause,
		budgetPage:     budgetPage,
		availabilityPg: availabilityPage,
	}
}

// Ledger exposes the budget ledger (tests / tooling).
func (s *Server) Ledger() *budget.Ledger { return s.ledger }

// Controller exposes the circuit controller.
func (s *Server) Controller() *circuit.Controller { return s.ctrl }

// Mock exposes the local mock model.
func (s *Server) Mock() *model.Mock { return s.mock }

// Executor exposes the pipeline executor so tests can repoint BaseURL.
func (s *Server) Executor() *pipeline.Executor { return s.exec }

// OverridePath returns the persisted override JSON path.
func (s *Server) OverridePath() string { return s.store.Path() }

// Routes builds the authenticated-free dashboard mux with request logging.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.handleRoot)
	mux.HandleFunc("GET /budget", s.handleBudgetPage)
	mux.HandleFunc("GET /availability", s.handleAvailabilityPage)

	staticSub, err := fs.Sub(assetsFS, "assets/static")
	if err != nil {
		s.logger.Fatalf("embedded static assets: %v", err)
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))

	mux.HandleFunc("GET /api/healthz", s.handleHealthz)
	mux.HandleFunc("GET /api/budget", s.handleBudget)
	mux.HandleFunc("GET /api/availability", s.handleAvailability)
	mux.HandleFunc("GET /api/overview", s.handleOverview)

	mux.HandleFunc("POST /api/invoke", s.handleInvoke)
	mux.HandleFunc("POST /api/simulate", s.handleSimulate)
	mux.HandleFunc("POST /api/reset", s.handleReset)

	mux.HandleFunc("GET /api/mock/config", s.handleMockGet)
	mux.HandleFunc("POST /api/mock/config", s.handleMockSet)

	mux.HandleFunc("GET /api/override", s.handleOverrideGet)
	mux.HandleFunc("POST /api/override", s.handleOverrideSet)
	mux.HandleFunc("DELETE /api/override", s.handleOverrideClear)

	mux.HandleFunc("GET /api/circuit/config", s.handleCircuitConfigGet)
	mux.HandleFunc("POST /api/circuit/config", s.handleCircuitConfig)
	mux.HandleFunc("POST /api/circuit/reset", s.handleCircuitReset)

	mux.Handle("/mock/v1/infer", s.mock)

	return s.withLogging(mux)
}

// statusWriter captures the status code for the access log.
type statusWriter struct {
	http.ResponseWriter
	status int
	header bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.header {
		w.status = code
		w.header = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.header {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		s.logger.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status,
			time.Since(start).Round(time.Millisecond))
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func decodeBody(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/budget", http.StatusFound)
}

func (s *Server) handleBudgetPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(s.budgetPage)
}

func (s *Server) handleAvailabilityPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(s.availabilityPg)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"go":            "1.24",
		"runtime":       runtime.Version(),
		"stdlib_only":   true,
		"mock":          "local",
		"budget_window": "10m0s",
		"time":          s.now(),
	})
}

func (s *Server) handleBudget(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	rep := s.ledger.Snapshot(now)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"budget":      rep,
		"suggestions": advisor.ForBudget(rep),
	})
}

func (s *Server) handleAvailability(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	av := s.ctrl.Snapshot(now)
	rep := s.ledger.Snapshot(now)
	mockCfg := s.mock.GetConfig()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                   true,
		"availability":         av,
		"budget":               rep,
		"mock":                 mockCfg,
		"override_file":        s.store.Path(),
		"override_file_exists": s.store.FileExists(),
		"suggestions":          advisor.ForAvailability(av, rep, mockCfg),
	})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                   true,
		"budget":               s.ledger.Snapshot(now),
		"availability":         s.ctrl.Snapshot(now),
		"mock":                 s.mock.GetConfig(),
		"override_file":        s.store.Path(),
		"override_file_exists": s.store.FileExists(),
	})
}
