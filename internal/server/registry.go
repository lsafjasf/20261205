package server

import (
	"bytes"
	"image"
	_ "image/png"
	"net/http"
	"strings"
	"time"

	"imageannotation/internal/store"
)

type verificationCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type registryService struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Description string `json:"description"`
	VerifyWith  string `json:"verifyWith"`
	Status      string `json:"status"`
}

type registryResponse struct {
	Status         string              `json:"status"`
	GeneratedAt    time.Time           `json:"generatedAt"`
	Services       []registryService   `json:"services"`
	Checks         []verificationCheck `json:"checks"`
	Storage        store.Health        `json:"storage"`
	ActiveVersions map[string]string   `json:"activeVersions"`
}

type healthResponse struct {
	Status         string              `json:"status"`
	Time           time.Time           `json:"time"`
	Checks         []verificationCheck `json:"checks"`
	Storage        store.Health        `json:"storage"`
	ActiveVersions map[string]string   `json:"activeVersions"`
}

func (s *Server) verification() ([]verificationCheck, store.Health, map[string]string) {
	checks := make([]verificationCheck, 0, 4)

	pageOK := strings.Contains(string(s.index), `id="region-layer"`) &&
		strings.Contains(string(s.index), "/assets/app.js")
	statusText := "ok"
	detail := "标注页包含原图区域图层与逐区域交互脚本"
	if !pageOK {
		statusText = "failed"
		detail = "标注页缺少区域图层或交互脚本"
	}
	checks = append(checks, verificationCheck{Name: "annotation_page", Status: statusText, Detail: detail})

	storage := s.service.Store().Health()
	storageOK := true
	for _, file := range storage.Files {
		if !file.Exists || !file.ValidJSON {
			storageOK = false
			break
		}
	}
	if storageOK {
		checks = append(checks, verificationCheck{
			Name: "json_storage", Status: "ok",
			Detail: "reviews / invalidations / runtime 均可读取且为有效 JSON",
		})
	} else {
		checks = append(checks, verificationCheck{
			Name: "json_storage", Status: "failed", Detail: "存在缺失或损坏的 JSON 数据文件",
		})
	}

	catalog := s.service.Catalog()
	if err := catalog.Validate(); err != nil {
		checks = append(checks, verificationCheck{
			Name: "region_bounds", Status: "failed", Detail: err.Error(),
		})
	} else {
		checks = append(checks, verificationCheck{
			Name: "region_bounds", Status: "ok",
			Detail: "全部 mock 区域坐标均落在原图像素边界内",
		})
	}

	imageOK := true
	imageDetail := "原图尺寸与区域坐标空间一致"
	active := make(map[string]string, len(catalog.Images))
	for _, mockImage := range catalog.Images {
		version, err := s.service.ActiveVersion(mockImage.ID)
		if err != nil {
			imageOK = false
			imageDetail = err.Error()
			break
		}
		active[mockImage.ID] = version
		expected, err := catalog.Version(mockImage.ID, version)
		if err != nil {
			imageOK = false
			imageDetail = err.Error()
			break
		}
		data, err := s.service.ImagePNG(mockImage.ID, version)
		if err != nil {
			imageOK = false
			imageDetail = err.Error()
			break
		}
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width != expected.Width || config.Height != expected.Height {
			imageOK = false
			imageDetail = "PNG 尺寸与声明的原图坐标不一致"
			break
		}
	}
	status := "ok"
	if !imageOK {
		status = "failed"
	}
	checks = append(checks, verificationCheck{Name: "image_coordinates", Status: status, Detail: imageDetail})
	return checks, storage, active
}

func overallStatus(checks []verificationCheck) string {
	for _, check := range checks {
		if check.Status != "ok" {
			return "degraded"
		}
	}
	return "ok"
}

func (s *Server) handleServiceRegistry(w http.ResponseWriter, _ *http.Request) {
	checks, storage, active := s.verification()
	status := overallStatus(checks)
	services := []registryService{
		{ID: "annotation_page", Name: "区域标注页", Method: "GET", Path: "/",
			Description: "原图上叠加区域与说明，逐区域确认、删除或补充文字",
			VerifyWith:  "GET /api/health", Status: status},
		{ID: "workspace", Name: "工作区 JSON", Method: "GET", Path: "/api/images/{imageID}",
			Description: "返回原图像素尺寸、识别区域和人工状态", VerifyWith: "GET /api/images/harbor", Status: status},
		{ID: "recognition", Name: "重新识别", Method: "POST", Path: "/api/images/{imageID}/recognize",
			Description: "本地 mock 重跑识别，已确认区域不会被覆盖", VerifyWith: "POST /api/images/harbor/recognize", Status: status},
		{ID: "manual_region", Name: "逐区域人工操作", Method: "PATCH", Path: "/api/images/{imageID}/regions/{regionID}",
			Description: "confirm / edit / delete / restore，写入 reviews.json", VerifyWith: "GET /api/health", Status: status},
		{ID: "version_switch", Name: "图片版本切换", Method: "POST", Path: "/api/images/{imageID}/version",
			Description: "激活新版本并将旧人工引用归档到 invalidations.json", VerifyWith: "GET /api/health", Status: status},
		{ID: "original_image", Name: "原图 PNG", Method: "GET", Path: "/api/images/{imageID}/versions/{version}/image",
			Description: "由 Go 标准库生成的原始像素图片", VerifyWith: "GET /api/services", Status: status},
		{ID: "service_registry", Name: "服务清单", Method: "GET", Path: "/api/services",
			Description: "列出所有服务并返回可核验检查结果", VerifyWith: "GET /api/services", Status: status},
		{ID: "liveness", Name: "存活检查", Method: "GET", Path: "/healthz",
			Description: "纯文本存活探针", VerifyWith: "GET /healthz", Status: status},
	}
	writeJSON(w, http.StatusOK, registryResponse{
		Status: status, GeneratedAt: s.now().UTC(), Services: services,
		Checks: checks, Storage: storage, ActiveVersions: active,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	checks, storage, active := s.verification()
	status := overallStatus(checks)
	code := http.StatusOK
	if status != "ok" {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, healthResponse{
		Status: status, Time: s.now().UTC(), Checks: checks,
		Storage: storage, ActiveVersions: active,
	})
}

func (s *Server) handleLiveness(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("ok\n"))
}
