package validate

import (
	"bytes"
	"strings"
	"testing"

	"multimodal-upload/internal/config"
	"multimodal-upload/internal/model"
	"multimodal-upload/internal/rbac"
)

func testValidator(t *testing.T) (*Validator, rbac.Role, rbac.Role) {
	t.Helper()
	cfg := config.Default()
	policy := rbac.NewPolicy()
	uploader, _ := policy.Resolve("uploader")
	viewer, _ := policy.Resolve("viewer")
	return New(cfg, policy), uploader, viewer
}

func TestCheckPermissionDeniedForDocument(t *testing.T) {
	validator, uploader, viewer := testValidator(t)
	pdf := []byte("%PDF-1.7 hello world document")

	if _, err := validator.Check(uploader, "application/pdf", int64(len(pdf)), bytes.NewReader(pdf)); err == nil {
		t.Fatal("uploader 不应能上传文档，期望权限错误")
	} else {
		violation, ok := AsViolation(err)
		if !ok || violation.Code != CodePermissionDenied {
			t.Fatalf("期望 PERMISSION_DENIED，得到 %v", err)
		}
	}

	if _, err := validator.Check(viewer, "image/png", 1024, bytes.NewReader(pngHeader())); err == nil {
		t.Fatal("viewer 不应能上传任何文件")
	}
}

func TestCheckSizeAndEmpty(t *testing.T) {
	validator, uploader, _ := testValidator(t)
	png := append(pngHeader(), bytes.Repeat([]byte("x"), 100)...)

	_, err := validator.Check(uploader, "image/png", 0, bytes.NewReader(png))
	if violation, ok := AsViolation(err); !ok || violation.Code != CodeEmptyFile {
		t.Fatalf("期望 EMPTY_FILE，得到 %v", err)
	}

	huge := int64(11 * 1024 * 1024)
	_, err = validator.Check(uploader, "image/png", huge, bytes.NewReader(png))
	if violation, ok := AsViolation(err); !ok || violation.Code != CodeSizeExceeded {
		t.Fatalf("期望 SIZE_EXCEEDED，得到 %v", err)
	}
}

func TestCheckRejectsSpoofedExtension(t *testing.T) {
	validator, uploader, _ := testValidator(t)
	// Claims to be PDF but real bytes are a PNG: detection must win.
	png := pngHeader()
	info, err := validator.Check(uploader, "application/pdf", int64(len(png)), bytes.NewReader(png))
	if err != nil {
		t.Fatalf("图片本身应通过: %v", err)
	}
	if info.Kind != model.KindImage || !strings.HasPrefix(info.MediaType, "image/") {
		t.Fatalf("真实类型应识别为图片，得到 %s/%s", info.Kind, info.MediaType)
	}
}
