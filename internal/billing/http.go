package billing

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type API struct {
	Service *Service
	Mock    *MockRegistry
	now     func() time.Time
	handler http.Handler
}

func NewAPI(service *Service, mock *MockRegistry) *API {
	api := &API{
		Service: service,
		Mock:    mock,
		now:     func() time.Time { return time.Now().UTC() },
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", api.handleHome)
	mux.HandleFunc("/healthz", api.handleHealth)
	mux.HandleFunc("/mock/v1/invoke", api.handleMockInvoke)
	mux.HandleFunc("/api/calls", api.handleCalls)
	mux.HandleFunc("/api/adjustments", api.handleAdjustments)
	mux.HandleFunc("/api/price-rules", api.handlePriceRules)
	mux.HandleFunc("/api/bills", api.handleBillJSON)
	mux.HandleFunc("/bills", api.handleBillPage)
	mux.HandleFunc("/price-rules", api.handlePriceRulesPage)
	api.handler = mux
	return api
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.handler.ServeHTTP(w, r)
}

func (a *API) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/bills?account_id=acct-demo", http.StatusFound)
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) handleMockInvoke(w http.ResponseWriter, r *http.Request) {
	ServeMockInvoke(a.Mock, w, r)
}

func (a *API) handleCalls(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var input RecordCallInput
		if err := decodeRequest(w, r, &input); err != nil {
			return
		}
		record, err := a.Service.RecordCall(r.Context(), input)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		status := http.StatusCreated
		if record.Replayed {
			status = http.StatusOK
		}
		writeJSON(w, status, record)
	case http.MethodGet:
		accountID := strings.TrimSpace(r.URL.Query().Get("account_id"))
		limit := 100
		if raw := r.URL.Query().Get("limit"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > 1000 {
				writeError(w, http.StatusBadRequest, "limit must be between 1 and 1000")
				return
			}
			limit = parsed
		}
		calls, err := a.Service.ListCalls(accountID, limit)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, calls)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *API) handleAdjustments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input AdjustmentInput
	if err := decodeRequest(w, r, &input); err != nil {
		return
	}
	adjustment, err := a.Service.AddAdjustment(input)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, adjustment)
}

func (a *API) handlePriceRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rules, err := a.Service.ListPriceRules()
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rules)
	case http.MethodPost:
		var rule PriceRule
		if err := decodeRequest(w, r, &rule); err != nil {
			return
		}
		created, err := a.Service.AddPriceRule(rule)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *API) handleBillJSON(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	query, err := parseBillQuery(r.URL.Query())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if query.AccountID == "" {
		writeError(w, http.StatusBadRequest, "account_id is required")
		return
	}
	bill, err := a.Service.Bill(query)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bill)
}

func (a *API) handleBillPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query, err := parseBillQuery(r.URL.Query())
	data := billPageData{
		AccountID:   query.AccountID,
		FromInput:   strings.TrimSpace(r.URL.Query().Get("from")),
		ToInput:     strings.TrimSpace(r.URL.Query().Get("to")),
		ToolKind:    string(query.ToolKind),
		ToolVersion: query.ToolVersion,
		Result:      string(query.Result),
	}
	if err == nil && query.AccountID != "" {
		data.Bill, err = a.Service.Bill(query)
	}
	if err != nil {
		data.Error = err.Error()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
	} else {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	renderTemplate(w, billTemplate, data)
}

func (a *API) handlePriceRulesPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rules, err := a.Service.ListPriceRules()
	data := priceRulesPageData{Now: a.now(), Rules: rules}
	if err != nil {
		data.Error = err.Error()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
	} else {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	renderTemplate(w, priceRulesTemplate, data)
}

func parseBillQuery(values url.Values) (BillQuery, error) {
	query := BillQuery{
		AccountID:   strings.TrimSpace(values.Get("account_id")),
		ToolKind:    ToolKind(strings.TrimSpace(values.Get("tool_kind"))),
		ToolVersion: strings.TrimSpace(values.Get("tool_version")),
		Result:      CallResult(strings.TrimSpace(values.Get("result"))),
	}
	var err error
	if raw := strings.TrimSpace(values.Get("from")); raw != "" {
		query.From, err = parseTimeParam(raw, false)
		if err != nil {
			return BillQuery{}, invalidf("invalid from: %v", err)
		}
	}
	if raw := strings.TrimSpace(values.Get("to")); raw != "" {
		query.To, err = parseTimeParam(raw, true)
		if err != nil {
			return BillQuery{}, invalidf("invalid to: %v", err)
		}
	}
	return query, nil
}

func parseTimeParam(raw string, endOfDay bool) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed.UTC(), nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, errors.New("use YYYY-MM-DD or RFC3339")
	}
	parsed = parsed.UTC()
	if endOfDay {
		parsed = parsed.Add(24 * time.Hour)
	}
	return parsed, nil
}

func decodeRequest(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request body must contain exactly one JSON object")
		return errors.New("trailing JSON data")
	}
	return nil
}

func writeServiceError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case isValidationError(err):
		status = http.StatusBadRequest
	case errors.Is(err, ErrNoPriceRule):
		status = http.StatusUnprocessableEntity
	}
	writeError(w, status, err.Error())
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
