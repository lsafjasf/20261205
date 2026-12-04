package mockscan

import (
	"bytes"
	"fmt"

	"multimodal-upload/internal/model"
)

// ParseOutcome is the local mock multimodal parsing result.
type ParseOutcome struct {
	OK        bool
	ErrorCode string
	Message   string
	ErrorAt   *model.ErrorLocation
	Result    map[string]string
}

// Parse simulates multimodal extraction. A MOCK_PARSE_RETRY file fails
// on the first attempts and succeeds once the retry counter reaches
// ParseRetrySucceedAttempt, exercising single-attachment retries.
func Parse(att *model.Attachment, data []byte) ParseOutcome {
	att.Attempts++

	if offset := int64(bytes.Index(data, ParseRetryMarker)); offset >= 0 &&
		att.Attempts < ParseRetrySucceedAttempt {
		return ParseOutcome{
			OK:        false,
			ErrorCode: "PARSE_RETRYABLE",
			Message: fmt.Sprintf("多模态解析失败（第 %d 次），可单独重试",
				att.Attempts),
			ErrorAt: &model.ErrorLocation{
				Offset:  offset,
				Length:  len(ParseRetryMarker),
				Marker:  string(ParseRetryMarker),
				Section: "parser",
				Detail:  "模拟解析器瞬时失败",
			},
		}
	}

	return ParseOutcome{
		OK:     true,
		Result: buildResult(att),
	}
}

func buildResult(att *model.Attachment) map[string]string {
	result := map[string]string{
		"kind":   string(att.Kind),
		"format": att.Format,
		"source": "local-mock",
	}
	if att.ErrorAt != nil {
		result["recoveredAfter"] = fmt.Sprintf("%d attempts", att.Attempts)
	}
	return result
}
