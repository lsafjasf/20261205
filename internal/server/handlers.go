package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"imageannotation/internal/mock"
	"imageannotation/internal/service"
)

type catalogResponse struct {
	Images         []mock.Image      `json:"images"`
	ActiveVersions map[string]string `json:"activeVersions"`
}

func (s *Server) handleCatalog(w http.ResponseWriter, _ *http.Request) {
	catalog := s.service.Catalog()
	active := make(map[string]string, len(catalog.Images))
	for _, image := range catalog.Images {
		version, err := s.service.ActiveVersion(image.ID)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "catalog_error", err.Error(), "")
			return
		}
		active[image.ID] = version
	}
	writeJSON(w, http.StatusOK, catalogResponse{Images: catalog.Images, ActiveVersions: active})
}

func (s *Server) handleWorkspace(w http.ResponseWriter, r *http.Request) {
	imageID := r.PathValue("imageID")
	if _, err := s.service.Catalog().Image(imageID); err != nil {
		writeAPIError(w, http.StatusNotFound, "image_not_found", err.Error(), "")
		return
	}
	workspace, err := s.service.Workspace(imageID, r.URL.Query().Get("version"))
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, workspace)
}

func (s *Server) handleRecognize(w http.ResponseWriter, r *http.Request) {
	imageID := r.PathValue("imageID")
	if _, err := s.service.Catalog().Image(imageID); err != nil {
		writeAPIError(w, http.StatusNotFound, "image_not_found", err.Error(), "")
		return
	}
	var request struct {
		BaseVersion string `json:"baseVersion"`
	}
	if err := decodeBody(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", err.Error(), "")
		return
	}
	result, err := s.service.Recognize(imageID, request.BaseVersion)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleRegionMutation(w http.ResponseWriter, r *http.Request) {
	imageID := r.PathValue("imageID")
	regionID := r.PathValue("regionID")
	if _, err := s.service.Catalog().Image(imageID); err != nil {
		writeAPIError(w, http.StatusNotFound, "image_not_found", err.Error(), "")
		return
	}
	var mutation service.Mutation
	if err := decodeBody(w, r, &mutation); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", err.Error(), "")
		return
	}
	result, err := s.service.MutateRegion(imageID, regionID, mutation)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleActivateVersion(w http.ResponseWriter, r *http.Request) {
	imageID := r.PathValue("imageID")
	if _, err := s.service.Catalog().Image(imageID); err != nil {
		writeAPIError(w, http.StatusNotFound, "image_not_found", err.Error(), "")
		return
	}
	var request struct {
		BaseVersion string `json:"baseVersion"`
		Version     string `json:"version"`
	}
	if err := decodeBody(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_json", err.Error(), "")
		return
	}
	result, err := s.service.ActivateVersion(imageID, request.BaseVersion, request.Version)
	if err != nil {
		s.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	imageID := r.PathValue("imageID")
	version := r.PathValue("version")
	if _, err := s.service.Catalog().Version(imageID, version); err != nil {
		writeAPIError(w, http.StatusNotFound, "image_version_not_found", err.Error(), "")
		return
	}
	data, err := s.service.ImagePNG(imageID, version)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "image_render_error", err.Error(), "")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	w.Header().Set("ETag", fmt.Sprintf(`"%s-%s"`, imageID, version))
	_, _ = w.Write(data)
}

func (s *Server) writeServiceError(w http.ResponseWriter, err error) {
	var stale *service.StaleVersionError
	var validation *service.ValidationError
	switch {
	case errors.As(err, &stale):
		writeAPIError(w, http.StatusConflict, "stale_region_reference", stale.Error(), stale.Current)
	case errors.As(err, &validation):
		writeAPIError(w, http.StatusBadRequest, "validation_error", validation.Message, "")
	case errors.Is(err, service.ErrRegionNotFound):
		writeAPIError(w, http.StatusNotFound, "region_not_found", err.Error(), "")
	case errors.Is(err, service.ErrInvalidAction):
		writeAPIError(w, http.StatusConflict, "invalid_region_state", err.Error(), "")
	default:
		s.logger.Printf("request failed: %v", err)
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "服务内部错误", "")
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("请求体不能为空")
		}
		return fmt.Errorf("请求 JSON 无效: %w", err)
	}
	return nil
}
