package scanner

import (
	"strings"
	"unicode/utf8"

	"attachment-shield/internal/model"
)

func (s *scanState) inspectInvisibleUnicode(data []byte) {
	text := string(data)
	if !utf8.ValidString(text) {
		return
	}
	var tagPayload strings.Builder
	controls := 0
	for _, char := range text {
		switch {
		case char >= 0xE0000 && char <= 0xE007F:
			if char >= 0xE0020 {
				tagPayload.WriteRune(char - 0xE0000)
			}
		case char >= 0x202A && char <= 0x202E, char >= 0x2066 && char <= 0x2069:
			controls++
		}
	}
	if tagPayload.Len() > 0 {
		s.hidden = append(s.hidden, candidateText{
			Text:     tagPayload.String(),
			Location: "unicode-tag-channel",
			Hidden:   true,
			Signal:   "unicode_tags",
		})
		s.add(model.Finding{
			Code:     "unicode_tag_smuggling",
			Title:    "检测到不可见 Unicode 指令通道",
			Severity: model.RiskHigh,
			Detail:   "文件中存在 Unicode Tag 字符，可在正常文本中夹带不可见指令；解码后的内容已交给本地 mock。",
			Location: "unicode-tag-channel",
			Blocking: true,
		})
	}
	if controls > 0 {
		s.add(model.Finding{
			Code:     "unicode_bidi_control",
			Title:    "检测到双向文本控制字符",
			Severity: model.RiskMedium,
			Detail:   "双向控制字符可用于混淆文本显示顺序，已保留为扫描告警。",
			Location: "unicode-bidi-control",
		})
	}
}

func stripInvisibleControls(value string) string {
	return strings.Map(func(char rune) rune {
		switch {
		case char >= 0x200B && char <= 0x200C:
			return -1
		case char >= 0x200E && char <= 0x200F:
			return -1
		case char >= 0x202A && char <= 0x202E:
			return -1
		case char >= 0x2060 && char <= 0x2064:
			return -1
		case char >= 0x2066 && char <= 0x2069:
			return -1
		case char == 0x00AD || char == 0xFEFF:
			return -1
		default:
			return char
		}
	}, value)
}
