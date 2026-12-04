package service

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// Handler returns the local HTTP surface used by the demo server.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/features", s.handleFeatures)
	mux.HandleFunc("GET /api/features/{featureID}/explanation", s.handleExplanation)
	mux.HandleFunc("GET /api/features/{featureID}/explanation/page", s.handleExplanationPage)
	mux.HandleFunc("POST /api/features/{featureID}/tutorial/view", s.handleTutorialView)
	mux.HandleFunc("POST /api/features/{featureID}/tutorial/complete", s.handleTutorialComplete)
	mux.HandleFunc("POST /api/features/{featureID}/tutorial/defer", s.handleTutorialDefer)
	mux.HandleFunc("GET /api/authorizations", s.handleListGrants)
	mux.HandleFunc("POST /api/authorizations/{targetID}/grant", s.handleGrant)
	mux.HandleFunc("POST /api/authorizations/{targetID}/revoke", s.handleRevoke)
	mux.HandleFunc("POST /api/invoke/{targetID}", s.handleInvoke)

	return withJSONErrors(mux)
}

func (s *Service) handleFeatures(w http.ResponseWriter, r *http.Request) {
	type item struct {
		ID        string   `json:"id"`
		Name      string   `json:"name"`
		Summary   string   `json:"summary"`
		TargetIDs []string `json:"targetIds"`
	}
	items := make([]item, 0)
	for feature := range s.Catalog.Features() {
		items = append(items, item{
			ID:        feature.ID,
			Name:      feature.Name,
			Summary:   feature.Summary,
			TargetIDs: feature.TargetIDs,
		})
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Service) handleExplanation(w http.ResponseWriter, r *http.Request) {
	explanation, err := s.ExplainFeature(r.PathValue("featureID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, explanation)
}

func (s *Service) handleExplanationPage(w http.ResponseWriter, r *http.Request) {
	explanation, err := s.ExplainFeature(r.PathValue("featureID"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	format := r.URL.Query().Get("format")
	if format == "markdown" || format == "md" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write(RenderMarkdown(explanation))
		return
	}
	page, err := RenderHTML(explanation)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

type tutorialViewRequest struct {
	PageID string `json:"pageId"`
}

func (s *Service) handleTutorialView(w http.ResponseWriter, r *http.Request) {
	var req tutorialViewRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.RecordTutorialView(r.PathValue("featureID"), req.PageID); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "recorded",
		"note":   "仅记录教程阅读，不产生任何授权",
	})
}

func (s *Service) handleTutorialComplete(w http.ResponseWriter, r *http.Request) {
	if err := s.CompleteTutorial(r.PathValue("featureID")); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tutorialCompleted": true,
		"consentChanged":    false,
		"note":              "教程完成与真实授权分开保存，阅读不等于同意",
	})
}

func (s *Service) handleTutorialDefer(w http.ResponseWriter, r *http.Request) {
	if err := s.DeferTutorial(r.PathValue("featureID")); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deferred":       true,
		"consentChanged": false,
	})
}

func (s *Service) handleListGrants(w http.ResponseWriter, r *http.Request) {
	grants := make([]map[string]any, 0)
	for grant := range s.Consent.Grants() {
		grants = append(grants, map[string]any{
			"targetId":  grant.TargetID,
			"granted":   grant.Granted,
			"reason":    grant.Reason,
			"updatedAt": grant.UpdatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": grants})
}

type grantRequest struct {
	Reason string `json:"reason"`
}

func (s *Service) handleGrant(w http.ResponseWriter, r *http.Request) {
	var req grantRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.GrantTarget(r.PathValue("targetID"), req.Reason); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"targetId": r.PathValue("targetID"),
		"granted":  true,
		"effect":   "立即作用于后续新请求",
	})
}

func (s *Service) handleRevoke(w http.ResponseWriter, r *http.Request) {
	var req grantRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.RevokeTarget(r.PathValue("targetID"), req.Reason); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"targetId": r.PathValue("targetID"),
		"granted":  false,
		"effect":   "撤销立即生效，下一次请求即被拦截",
	})
}

type invokeRequest struct {
	Input string `json:"input"`
}

func (s *Service) handleInvoke(w http.ResponseWriter, r *http.Request) {
	var req invokeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	targetID := r.PathValue("targetID")
	target, ok := s.Catalog.Target(targetID)
	if !ok {
		writeServiceError(w, unknownTarget(targetID))
		return
	}

	var result any
	var err error
	switch target.Kind {
	case "data":
		result, err = s.ReadData(targetID)
	case "model":
		result, err = s.RunModel(targetID, req.Input)
	case "action":
		result, err = s.RunAction(targetID)
	default:
		writeServiceError(w, unknownTarget(targetID))
		return
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeJSON(r *http.Request, v any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return errors.New("invalid JSON body: " + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeServiceError(w http.ResponseWriter, err error) {
	var denied *DeniedError
	if errors.As(err, &denied) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":        denied.Error(),
			"targetId":     denied.TargetID,
			"tutorialDone": denied.TutorialDone,
			"hint":         "教程完成不会授权；请调用 grant 接口进行真实授权",
		})
		return
	}
	var validation *ValidationError
	if errors.As(err, &validation) {
		writeError(w, http.StatusNotFound, validation.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func withJSONErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		next.ServeHTTP(w, r)
	})
}
