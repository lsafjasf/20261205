package server

import (
	"fmt"
	"net/http"

	"multimodal-upload/internal/model"
)

// UploadItem is one per-file result inside a batch response.
type UploadItem struct {
	ID           string                 `json:"id,omitempty"`
	Filename     string                 `json:"filename"`
	Size         int64                  `json:"size"`
	DeclaredType string                 `json:"declaredType,omitempty"`
	DetectedType string                 `json:"detectedType,omitempty"`
	Format       string                 `json:"format,omitempty"`
	Kind         model.MediaKind        `json:"kind,omitempty"`
	Status       int                    `json:"status"`
	Attachment   *model.Attachment      `json:"attachment,omitempty"`
	Error        *model.PermissionError `json:"error,omitempty"`
}

// UploadResponse is the permission-shaped batch response.
type UploadResponse struct {
	BatchID  string       `json:"batchId"`
	Role     string       `json:"role"`
	Accepted int          `json:"accepted"`
	Rejected int          `json:"rejected"`
	Items    []UploadItem `json:"items"`
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	role := roleFromRequest(s.policy, r)
	if len(role.Allowed) == 0 {
		writeError(w, http.StatusForbidden, "PERMISSION_DENIED",
			"角色 "+role.Name+" 无任何上传权限")
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE",
			"请求体超过上限或格式错误: "+err.Error())
		return
	}
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, "NO_FILES", "字段 files 中没有附件")
		return
	}
	if len(files) > role.MaxBatch {
		writeError(w, http.StatusForbidden, "BATCH_LIMIT_DENIED",
			fmt.Sprintf("角色 %s 单批最多 %d 个文件", role.Name, role.MaxBatch))
		return
	}

	batchID := newBatchID()
	resp := UploadResponse{BatchID: batchID, Role: role.Name, Items: []UploadItem{}}
	anyAccepted := false

	for _, header := range files {
		item := s.processOne(r, role, batchID, header)
		if item.Attachment != nil {
			anyAccepted = true
			resp.Accepted++
		} else {
			resp.Rejected++
		}
		resp.Items = append(resp.Items, item)
	}

	status := http.StatusMultiStatus
	if resp.Rejected == 0 {
		status = http.StatusCreated
	} else if !anyAccepted {
		status = http.StatusForbidden
	}
	writeJSON(w, status, resp)
}
