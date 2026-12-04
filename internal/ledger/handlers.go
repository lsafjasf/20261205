package ledger

import (
	"net/http"
	"time"
)

type createAccountRequest struct {
	ID          string   `json:"id"`
	CreditLimit int64    `json:"credit_limit"`
	Currency    Currency `json:"currency"`
}

type settleResponse struct {
	Settlement Settlement     `json:"settlement"`
	Delivery   DeliveryResult `json:"delivery"`
}

type releaseTimeoutResponse struct {
	Count       int           `json:"count"`
	Released    []Reservation `json:"released"`
	GeneratedAt time.Time     `json:"generated_at"`
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionAccountWrite); !ok {
		return
	}
	var request createAccountRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	account, err := s.Ledger.CreateAccount(request.ID, request.CreditLimit, request.Currency)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, account)
}

func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionOccupancyRead); !ok {
		return
	}
	account, err := s.Ledger.GetAccount(r.PathValue("id"))
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (s *Server) handleOccupancy(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionOccupancyRead); !ok {
		return
	}
	report, err := s.Ledger.Occupancy(r.URL.Query().Get("account_id"))
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleCreateReservation(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionReservationCreate); !ok {
		return
	}
	var request ReserveRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if request.Source.Type == "" {
		request.Source.Type = "api_request"
	}
	reservation, err := s.Ledger.Reserve(request)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, reservation)
}

func (s *Server) handleGetReservation(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionOccupancyRead); !ok {
		return
	}
	reservation, err := s.Ledger.GetReservation(r.PathValue("id"))
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, reservation)
}

func (s *Server) handleSettle(w http.ResponseWriter, r *http.Request) {
	var request SettleRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if request.ReservationID == "" {
		request.ReservationID = r.PathValue("id")
	}
	principal, ok := s.principal(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, ErrPermissionDenied)
		return
	}
	if !CanSettleSettlement(principal, request.Outcome) {
		err := ErrPermissionDenied
		writeError(w, http.StatusForbidden, err)
		return
	}
	if request.ActorID == "" {
		request.ActorID = principal.ID
	}
	settlement, err := s.Ledger.Settle(request)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	delivery, err := s.deliver(principal, settlement)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, settleResponse{Settlement: settlement, Delivery: delivery})
}

func (s *Server) handleReleaseExpired(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionReservationCreate); !ok {
		return
	}
	released, err := s.Ledger.ReleaseExpired(time.Time{})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, releaseTimeoutResponse{
		Count:       len(released),
		Released:    released,
		GeneratedAt: time.Now().UTC(),
	})
}

type lateBillResponse struct {
	Result LateBillResult `json:"result"`
}

func (s *Server) handleAppendLateBill(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionLateBillAppend); !ok {
		return
	}
	var request LateBillRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, err := s.Ledger.AppendLateBill(request)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	status := http.StatusCreated
	if result.Duplicate {
		status = http.StatusOK
	}
	writeJSON(w, status, lateBillResponse{Result: result})
}

func (s *Server) handleListLateBills(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionOccupancyRead); !ok {
		return
	}
	bills := s.Ledger.ListLateBills(r.URL.Query().Get("account_id"))
	writeJSON(w, http.StatusOK, map[string]any{"bills": bills, "count": len(bills)})
}

type mockLateBillResponse struct {
	Scenario *MockLateBillScenario `json:"scenario"`
	Delivery DeliveryResult        `json:"delivery"`
}

func (s *Server) handleMockLateBills(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requirePermission(w, r, PermissionLateBillAppend)
	if !ok {
		return
	}
	scenario, err := s.Ledger.RunLateBillMock(principal.ID)
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	delivery, err := s.deliver(principal, scenario.Settlement)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, mockLateBillResponse{Scenario: scenario, Delivery: delivery})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionAuditRead); !ok {
		return
	}
	events := s.Ledger.ListAudit()
	writeJSON(w, http.StatusOK, map[string]any{"events": events, "count": len(events)})
}

func (s *Server) handleListSettlements(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionSettlementWrite); !ok {
		return
	}
	outcome := Outcome(r.URL.Query().Get("outcome"))
	if outcome != "" {
		if _, err := reservationStatusForOutcome(outcome); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	settlements := s.Ledger.ListSettlements(r.URL.Query().Get("account_id"), outcome)
	writeJSON(w, http.StatusOK, map[string]any{"settlements": settlements, "count": len(settlements)})
}

type deliveryFileView struct {
	Outcome Outcome      `json:"outcome"`
	Path    string       `json:"path"`
	Count   int          `json:"count"`
	Records []Settlement `json:"records"`
}

func (s *Server) handleDeliveryFiles(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, PermissionSettlementWrite); !ok {
		return
	}
	if s.Delivery == nil {
		writeJSON(w, http.StatusOK, map[string]any{"files": []deliveryFileView{}})
		return
	}
	outcome := Outcome(r.URL.Query().Get("outcome"))
	outcomes := []Outcome{OutcomeSuccess, OutcomeFailed, OutcomeCanceled, OutcomeDegraded}
	if outcome != "" {
		if _, err := reservationStatusForOutcome(outcome); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		outcomes = []Outcome{outcome}
	}
	views := make([]deliveryFileView, 0, len(outcomes))
	for _, item := range outcomes {
		records := s.Delivery.Records(item)
		views = append(views, deliveryFileView{
			Outcome: item,
			Path:    s.Delivery.FilePath(item),
			Count:   len(records),
			Records: records,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": views})
}
