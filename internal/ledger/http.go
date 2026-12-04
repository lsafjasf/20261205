package ledger

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

//go:embed occupancy.html
var occupancyPage string

type Server struct {
	Ledger             *Ledger
	Delivery           *DeliveryRouter
	Principals         *PrincipalRegistry
	DefaultPrincipalID string
	handler            http.Handler
}

type ServerOption func(*Server)

func WithPrincipalRegistry(registry *PrincipalRegistry) ServerOption {
	return func(server *Server) {
		if registry != nil {
			server.Principals = registry
		}
	}
}

func WithDefaultPrincipal(id string) ServerOption {
	return func(server *Server) {
		if strings.TrimSpace(id) != "" {
			server.DefaultPrincipalID = id
		}
	}
}

func NewServer(ledger *Ledger, delivery *DeliveryRouter, options ...ServerOption) *Server {
	server := &Server{
		Ledger:             ledger,
		Delivery:           delivery,
		Principals:         NewDefaultPrincipalRegistry(),
		DefaultPrincipalID: "finance-admin",
	}
	for _, option := range options {
		option(server)
	}
	server.handler = server.routes()
	return server
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /occupancy", s.handleOccupancyPage)
	mux.HandleFunc("GET /api/v1/occupancy", s.handleOccupancy)
	mux.HandleFunc("POST /api/v1/accounts", s.handleCreateAccount)
	mux.HandleFunc("GET /api/v1/accounts/{id}", s.handleGetAccount)
	mux.HandleFunc("POST /api/v1/reservations", s.handleCreateReservation)
	mux.HandleFunc("GET /api/v1/reservations/{id}", s.handleGetReservation)
	mux.HandleFunc("POST /api/v1/reservations/{id}/settle", s.handleSettle)
	mux.HandleFunc("POST /api/v1/timeouts/release", s.handleReleaseExpired)
	mux.HandleFunc("POST /api/v1/late-bills", s.handleAppendLateBill)
	mux.HandleFunc("GET /api/v1/late-bills", s.handleListLateBills)
	mux.HandleFunc("POST /api/v1/mock/late-bills", s.handleMockLateBills)
	mux.HandleFunc("GET /api/v1/audit", s.handleAudit)
	mux.HandleFunc("GET /api/v1/settlements", s.handleListSettlements)
	mux.HandleFunc("GET /api/v1/delivery/files", s.handleDeliveryFiles)
	return logRequests(mux)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "credit-ledger", "go": "1.24-stdlib"})
}

func (s *Server) handleOccupancyPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, occupancyPage)
}

func (s *Server) principal(r *http.Request) (Principal, bool) {
	if authorization := r.Header.Get("Authorization"); strings.HasPrefix(authorization, "Bearer ") {
		token := strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
		if principal, ok := s.Principals.Authenticate(token); ok {
			return principal, true
		}
		return Principal{}, false
	}
	if principalID := strings.TrimSpace(r.Header.Get("X-Principal-ID")); principalID != "" {
		principal, ok := s.Principals.Get(principalID)
		return principal, ok
	}
	principal, ok := s.Principals.Get(s.DefaultPrincipalID)
	if !ok {
		return Principal{ID: "anonymous"}, true
	}
	return principal, true
}

func (s *Server) requirePermission(w http.ResponseWriter, r *http.Request, permission Permission) (Principal, bool) {
	principal, ok := s.principal(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, errors.New("unauthenticated principal"))
		return Principal{}, false
	}
	if !principal.Can(permission) {
		writeError(w, http.StatusForbidden, fmt.Errorf("%w: principal=%s requires=%s", ErrPermissionDenied, principal.ID, permission))
		return Principal{}, false
	}
	return principal, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func decodeJSON(r *http.Request, destination any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("invalid JSON request body: %w", err)
	}
	return nil
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func statusForError(err error) int {
	switch {
	case errors.Is(err, ErrAccountNotFound), errors.Is(err, ErrReservationNotFound), errors.Is(err, ErrBillNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrPermissionDenied):
		return http.StatusForbidden
	case errors.Is(err, ErrCreditExhausted), errors.Is(err, ErrReservationNotOpen), errors.Is(err, ErrIdempotencyConflict):
		return http.StatusConflict
	case errors.Is(err, ErrInvalidAmount), errors.Is(err, ErrInvalidOutcome), errors.Is(err, ErrInvalidCharge):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func (s *Server) deliver(principal Principal, settlement Settlement) (DeliveryResult, error) {
	if s.Delivery == nil {
		return DeliveryResult{Record: settlement, Delivered: []DeliveryTarget{}, Skipped: []DeliveryTarget{}}, nil
	}
	return s.Delivery.Deliver(principal, settlement)
}
