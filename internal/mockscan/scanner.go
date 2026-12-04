package mockscan

import (
	"context"
	"fmt"

	"multimodal-upload/internal/model"
)

// ScanOutcome is the local integrity-scan result for one attachment.
type ScanOutcome struct {
	OK         bool
	Permanent  bool
	ErrorCode  string
	Message    string
	ErrorAt    *model.ErrorLocation
	Recognized FormatProfile
}

// Scan runs the local mock integrity scan and format recognition.
// Corruption and truncation are permanent failures (the original file
// stays on disk); scan-fail markers are retryable.
func Scan(ctx context.Context, format string, kind model.MediaKind, data []byte) ScanOutcome {
	profile := Recognize(format, kind, data)
	out := ScanOutcome{Recognized: profile}

	for _, hit := range findMarkers(data) {
		loc := &model.ErrorLocation{
			Offset: hit.Offset,
			Length: len(hit.Marker),
			Marker: markerName(hit.Marker),
		}
		switch {
		case string(hit.Marker) == string(CorruptionMarker):
			out.Permanent = true
			out.ErrorCode = "FILE_CORRUPT"
			out.Message = fmt.Sprintf("文件在偏移 %d 处损坏", hit.Offset)
			loc.Section = "integrity"
			loc.Detail = "检测到损坏标记，内容无法恢复"
			out.ErrorAt = loc
			return out
		case string(hit.Marker) == string(TruncatedMarker):
			out.Permanent = true
			out.ErrorCode = "FILE_TRUNCATED"
			out.Message = fmt.Sprintf("文件在偏移 %d 处被截断，缺少尾部", hit.Offset)
			loc.Section = "container"
			loc.Detail = "容器尾部缺失"
			out.ErrorAt = loc
			return out
		case string(hit.Marker) == string(ScanFailMarker):
			out.ErrorCode = "SCAN_FAILED"
			out.Message = fmt.Sprintf("安全扫描在偏移 %d 处失败，可重试", hit.Offset)
			loc.Section = "scanner"
			loc.Detail = "模拟扫描器瞬时故障"
			out.ErrorAt = loc
			return out
		}
	}

	if err := ctx.Err(); err != nil {
		out.ErrorCode = "SCAN_TIMEOUT"
		out.Message = "扫描超时: " + err.Error()
		out.ErrorAt = &model.ErrorLocation{Section: "scanner", Detail: err.Error()}
		return out
	}

	out.OK = true
	return out
}
