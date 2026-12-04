package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"attachment-shield/internal/model"
	"attachment-shield/internal/store"
)

const (
	maxUploadSize = 20 << 20
	maxReviewNote = 1000
)

func (a *App) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize+1<<20)
	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "附件超过 20 MB 限制"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法解析上传表单"})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	uploaded, header, err := r.FormFile("attachment")
	if err != nil {
		uploaded, header, err = r.FormFile("file")
	}
	if err != nil && r.MultipartForm != nil {
		for _, files := range r.MultipartForm.File {
			if len(files) == 0 {
				continue
			}
			uploaded, err = files[0].Open()
			header = files[0]
			break
		}
	}
	if err != nil || uploaded == nil || header == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 attachment 文件字段"})
		return
	}
	defer uploaded.Close()
	content, err := io.ReadAll(io.LimitReader(uploaded, maxUploadSize+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "读取上传文件失败"})
		return
	}
	if len(content) > maxUploadSize {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "附件超过 20 MB 限制"})
		return
	}

	originalName := cleanFileName(header.Filename)
	declaredMediaType := cleanDeclaredMediaType(header.Header.Get("Content-Type"))
	id, err := store.NewID()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法生成隔离记录 ID"})
		return
	}
	quarantinePath, quarantineRel, err := a.store.SaveQuarantine(id, originalName, content)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法写入隔离区"})
		return
	}
	createdAt := time.Now().UTC()
	scanResult := a.scanner.Scan(r.Context(), originalName, declaredMediaType, content)
	digest := sha256.Sum256(content)
	record := model.AttachmentRecord{
		ID:                id,
		OriginalName:      originalName,
		Extension:         strings.ToLower(filepath.Ext(originalName)),
		DeclaredMediaType: declaredMediaType,
		DetectedMediaType: scanResult.DetectedMediaType,
		SHA256:            hex.EncodeToString(digest[:]),
		Size:              int64(len(content)),
		QuarantinePath:    quarantinePath,
		QuarantineRel:     quarantineRel,
		Conclusion:        scanResult.Conclusion,
		RiskLevel:         scanResult.RiskLevel,
		ContextEligible:   scanResult.ContextEligible,
		Findings:          scanResult.Findings,
		MockAnalysis:      scanResult.MockAnalysis,
		Review:            model.ReviewState{Status: model.ReviewNotRequested},
		CreatedAt:         createdAt,
		ScanCompletedAt:   time.Now().UTC(),
	}
	if record.Findings == nil {
		record.Findings = []model.Finding{}
	}
	if record.MockAnalysis.Instructions == nil {
		record.MockAnalysis.Instructions = []model.InstructionMatch{}
	}
	if err := a.store.Add(record); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "扫描已完成，但写入 JSON 记录失败"})
		return
	}
	w.Header().Set("Location", "/attachments/"+record.ID)
	writeJSON(w, http.StatusCreated, record)
}

func (a *App) requestReviewForm(w http.ResponseWriter, r *http.Request) {
	record, status, err := a.applyReviewRequest(w, r, false)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	http.Redirect(w, r, "/attachments/"+record.ID+"?review=requested", http.StatusSeeOther)
}

func (a *App) requestReviewJSON(w http.ResponseWriter, r *http.Request) {
	record, status, err := a.applyReviewRequest(w, r, true)
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, status, record)
}

func (a *App) applyReviewRequest(w http.ResponseWriter, r *http.Request, jsonBody bool) (model.AttachmentRecord, int, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	id := r.PathValue("id")
	record, ok := a.store.Get(id)
	if !ok {
		return model.AttachmentRecord{}, http.StatusNotFound, errors.New("附件记录不存在")
	}
	if !record.IsBlocked() {
		return model.AttachmentRecord{}, http.StatusConflict, errors.New("该附件未阻断，无需人工复核")
	}
	note := ""
	if jsonBody {
		var payload struct {
			Note string `json:"note"`
		}
		if r.ContentLength > 0 {
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&payload); err != nil {
				return model.AttachmentRecord{}, http.StatusBadRequest, errors.New("复核申请 JSON 无效")
			}
			note = payload.Note
		}
	} else {
		if err := r.ParseForm(); err != nil {
			return model.AttachmentRecord{}, http.StatusBadRequest, errors.New("无法解析复核申请")
		}
		note = r.FormValue("note")
	}
	note = truncateRunes(strings.TrimSpace(note), maxReviewNote)
	if record.Review.Status == model.ReviewRequested {
		return record, http.StatusOK, nil
	}
	updated, err := a.store.UpdateReview(id, model.ReviewRequested, note, time.Now().UTC())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return model.AttachmentRecord{}, http.StatusNotFound, errors.New("附件记录不存在")
		}
		return model.AttachmentRecord{}, http.StatusInternalServerError, errors.New("写入复核申请失败")
	}
	return updated, http.StatusOK, nil
}

func cleanFileName(name string) string {
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\x00", "")))
	name = strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return -1
		}
		return char
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "attachment"
	}
	name = truncateRunes(name, 180)
	if len(name) > 180 {
		ext := filepath.Ext(name)
		if len(ext) > 16 {
			ext = ""
		}
		name = truncateRunes(name, 170) + ext
	}
	return name
}

func cleanDeclaredMediaType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if index := strings.Index(value, ";"); index >= 0 {
		value = strings.TrimSpace(value[:index])
	}
	if len(value) > 120 {
		value = value[:120]
	}
	if value == "" {
		return "application/octet-stream"
	}
	return value
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return fmt.Sprintf("%s…", string(runes[:limit-1]))
}
