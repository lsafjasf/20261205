package validate

import (
	"errors"
	"fmt"
	"io"

	"multimodal-upload/internal/config"
	"multimodal-upload/internal/model"
	"multimodal-upload/internal/rbac"
)

// Violation codes surfaced to the upload page.
const (
	CodeEmptyFile        = "EMPTY_FILE"
	CodeTypeUnsupported  = "TYPE_UNSUPPORTED"
	CodeSizeExceeded     = "SIZE_EXCEEDED"
	CodePermissionDenied = "PERMISSION_DENIED"
)

// Violation is a validation failure with a stable machine code.
type Violation struct {
	Code    string
	Message string
}

func (v Violation) Error() string { return v.Message }

// Validator enforces real-type, size and permission rules.
type Validator struct {
	cfg    config.Config
	policy *rbac.Policy
}

// New builds a Validator from configuration and the role policy.
func New(cfg config.Config, policy *rbac.Policy) *Validator {
	return &Validator{cfg: cfg, policy: policy}
}

// Check runs every validation rule for one incoming file.
func (v *Validator) Check(role rbac.Role, declaredType string, size int64, header io.Reader) (TypeInfo, error) {
	if size <= 0 {
		return TypeInfo{}, Violation{Code: CodeEmptyFile, Message: "文件为空，无法识别真实类型"}
	}

	info, err := DetectType(header)
	if err != nil {
		return TypeInfo{}, Violation{Code: CodeTypeUnsupported, Message: fmt.Sprintf("真实类型识别失败: %v", err)}
	}
	if info.Kind == model.KindUnknown {
		return info, Violation{
			Code:    CodeTypeUnsupported,
			Message: fmt.Sprintf("不支持的真实类型: %s", info.MediaType),
		}
	}

	if !v.policy.CanUpload(role, info.Kind) {
		return info, Violation{
			Code: CodePermissionDenied,
			Message: fmt.Sprintf("角色 %s 无权上传 %s 类型文件",
				role.Name, info.Kind),
		}
	}

	limit := v.cfg.Kinds[info.Kind].MaxSize
	if size > limit {
		return info, Violation{
			Code: CodeSizeExceeded,
			Message: fmt.Sprintf("文件大小 %d 字节超过 %s 上限 %d 字节",
				size, info.Kind, limit),
		}
	}

	// The detected media type always wins; the caller stores the
	// client-declared type separately for comparison/auditing.
	_ = declaredType
	return info, nil
}

// AsViolation unwraps a Violation if present.
func AsViolation(err error) (Violation, bool) {
	var v Violation
	if errors.As(err, &v) {
		return v, true
	}
	return Violation{}, false
}
