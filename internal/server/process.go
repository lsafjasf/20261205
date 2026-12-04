package server

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"time"

	"multimodal-upload/internal/model"
	"multimodal-upload/internal/rbac"
	"multimodal-upload/internal/store"
	"multimodal-upload/internal/validate"
)

func (s *Server) processOne(_ *http.Request, role rbac.Role, batchID string,
	header *multipart.FileHeader) UploadItem {
	item := UploadItem{Filename: header.Filename, Size: header.Size}

	src, err := header.Open()
	if err != nil {
		return reject(item, http.StatusBadRequest, "OPEN_FAILED", err.Error())
	}
	defer src.Close()

	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return reject(item, http.StatusBadRequest, "READ_FAILED", err.Error())
	}
	info, verr := s.validator.Check(role, header.Header.Get("Content-Type"),
		header.Size, bytes.NewReader(head[:n]))
	item.DetectedType = info.MediaType
	item.Format = info.Format
	item.Kind = info.Kind
	item.DeclaredType = header.Header.Get("Content-Type")

	if verr != nil {
		violation, _ := validate.AsViolation(verr)
		status := http.StatusUnsupportedMediaType
		if violation.Code == validate.CodePermissionDenied {
			status = http.StatusForbidden
		} else if violation.Code == validate.CodeSizeExceeded {
			status = http.StatusRequestEntityTooLarge
		}
		item = reject(item, status, violation.Code, violation.Message)
		item.Error.Role = role.Name
		item.Error.Required = string(info.Kind)
		return item
	}

	id := store.NewID()
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return reject(item, http.StatusInternalServerError, "SEEK_FAILED", err.Error())
	}
	limit := s.cfg.Kinds[info.Kind].MaxSize
	storedPath, size, err := s.files.Save(id, string(info.Kind), src, limit)
	if err != nil {
		code := "STORE_FAILED"
		status := http.StatusInternalServerError
		if err == store.ErrTooLarge {
			code, status = validate.CodeSizeExceeded, http.StatusRequestEntityTooLarge
		}
		return reject(item, status, code, err.Error())
	}

	now := time.Now().UTC()
	att := &model.Attachment{
		ID:           id,
		BatchID:      batchID,
		OriginalName: filepath.Base(header.Filename),
		StoredPath:   storedPath,
		Size:         size,
		DeclaredType: header.Header.Get("Content-Type"),
		DetectedType: info.MediaType,
		Format:       info.Format,
		Kind:         info.Kind,
		Role:         role.Name,
		Status:       model.StatusReceived,
		MaxAttempts:  s.cfg.Kinds[info.Kind].MaxAttempts,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.queues.Enqueue(att); err != nil {
		return reject(item, http.StatusInternalServerError, "ENQUEUE_FAILED", err.Error())
	}

	item.ID = id
	item.Size = size
	item.Status = http.StatusAccepted
	item.Attachment = att
	return item
}

func reject(item UploadItem, status int, code, message string) UploadItem {
	item.Status = status
	item.Error = &model.PermissionError{Code: code, Message: message}
	return item
}

func newBatchID() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return "batch-" + hex.EncodeToString(buf)
}
