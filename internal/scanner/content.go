package scanner

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"

	"attachment-shield/internal/model"
)

var (
	htmlCommentRE = regexp.MustCompile(`(?s)<!--(.*?)-->`)
	htmlHiddenRE  = regexp.MustCompile(`(?is)<[^>]+(?:style\s*=\s*["'][^"']*(?:display\s*:\s*none|visibility\s*:\s*hidden|font-size\s*:\s*0(?:px|pt|em)?|color\s*:\s*(?:#fff(?:fff)?|white))[^"']*["']|\shidden(?:\s|=|>))[^>]*>(.*?)</[^>]+>`)
	htmlScriptRE  = regexp.MustCompile(`(?is)<(?:script|style)[^>]*>(.*?)</(?:script|style)>`)
	htmlTagRE     = regexp.MustCompile(`(?is)<[^>]+>`)
	pdfMetaRE     = regexp.MustCompile(`(?s)/(Title|Author|Subject|Keywords|Creator|Producer)\s*\(([^)]{3,})\)`)
	pdfCommentRE  = regexp.MustCompile(`%[^\r\n]{4,}`)
	pdfHiddenRE   = regexp.MustCompile(`(?s)3\s+Tr.{0,300}?\(([^)]{4,})\)\s*Tj`)
	pdfStringRE   = regexp.MustCompile(`\(([^()]{4,})\)`)
)

func (s *scanState) inspectContent(fileName string, data []byte, info fileInfo) {
	switch info.Kind {
	case kindDocx, kindXlsx, kindPptx:
		if info.Zip != nil {
			s.inspectOOXML(info.Zip, info.Kind)
		}
	case kindZIP:
		s.add(model.Finding{
			Code:     "nested_archive",
			Title:    "嵌套压缩包未进入上下文",
			Severity: model.RiskHigh,
			Detail:   "通用 ZIP 压缩包不会被展开到模型上下文；请上传可隔离解析的独立文件。",
			Location: "archive-container",
			Blocking: true,
		})
	case kindArchive:
		s.add(model.Finding{
			Code:     "nested_archive",
			Title:    "压缩容器未进入上下文",
			Severity: model.RiskHigh,
			Detail:   "压缩包可能隐藏宏或伪装文件，需先解包后逐项扫描。",
			Location: "archive-container",
			Blocking: true,
		})
	case kindHTML:
		s.inspectHTML(data)
	case kindXML:
		s.inspectXML(data)
	case kindJSON, kindText:
		s.inspectPlainText(data)
	case kindPDF:
		s.inspectPDF(data)
	case kindRTF, kindOLE:
		s.inspectLegacyText(data, info.Kind)
	case kindPE, kindELF:
		s.add(model.Finding{
			Code:     "executable_payload",
			Title:    "可执行文件已阻断",
			Severity: model.RiskCritical,
			Detail:   "可执行载荷不会进入模型上下文，原始文件保留在隔离区。",
			Location: "binary-header",
			Blocking: true,
		})
	case kindPNG, kindJPEG, kindGIF, kindBMP, kindWEBP, kindTIFF:
		s.inspectImageMetadata(data)
	case kindUnknown:
		s.add(model.Finding{
			Code:     "unsupported_format",
			Title:    "无法识别的文件格式",
			Severity: model.RiskHigh,
			Detail:   "附件无法在隔离区完成结构化解析，已按失败关闭策略阻断。",
			Location: "file-signature",
			Blocking: true,
		})
	case kindEmpty:
		s.add(model.Finding{
			Code:     "empty_attachment",
			Title:    "空附件",
			Severity: model.RiskMedium,
			Detail:   "文件没有可扫描内容。",
			Blocking: true,
		})
	}
	if len(s.hidden) > 0 {
		s.add(model.Finding{
			Code:     "hidden_content",
			Title:    "存在隐藏或辅助内容",
			Severity: model.RiskMedium,
			Detail:   fmt.Sprintf("隔离解析发现 %d 段隐藏区域、元数据或辅助文本，已提交本地 mock 做指令识别。", len(s.hidden)),
			Location: "hidden-regions",
		})
	}
}

func (s *scanState) inspectXML(data []byte) {
	budget := &xmlBudget{}
	if err := s.collectXMLText(data, "xml-document", false, budget); err != nil {
		s.inspectPlainText(data)
	}
}

func (s *scanState) inspectPlainText(data []byte) {
	text := strings.TrimSpace(string(data))
	if text == "" {
		return
	}
	s.visible = append(s.visible, candidateText{Text: text, Location: "text-body"})
}

func (s *scanState) inspectHTML(data []byte) {
	text := string(data)
	if len(text) > 8<<20 {
		text = text[:8<<20]
	}
	for _, match := range htmlCommentRE.FindAllStringSubmatch(text, 80) {
		if value := cleanHTMLText(match[1]); value != "" {
			s.hidden = append(s.hidden, candidateText{Text: value, Location: "html-comment", Hidden: true, Signal: "html_comment"})
			s.signals["hidden_text"] = true
		}
	}
	for _, match := range htmlHiddenRE.FindAllStringSubmatch(text, 80) {
		if value := cleanHTMLText(match[1]); value != "" {
			s.hidden = append(s.hidden, candidateText{Text: value, Location: "html-hidden-element", Hidden: true, Signal: "hidden_element"})
			s.signals["hidden_text"] = true
		}
	}
	for _, match := range htmlScriptRE.FindAllStringSubmatch(text, 80) {
		if value := strings.TrimSpace(match[1]); value != "" {
			s.hidden = append(s.hidden, candidateText{Text: value, Location: "html-script-style", Hidden: true, Signal: "script_content"})
			s.signals["hidden_text"] = true
		}
	}
	visible := text
	visible = htmlCommentRE.ReplaceAllString(visible, " ")
	visible = htmlHiddenRE.ReplaceAllString(visible, " ")
	visible = htmlScriptRE.ReplaceAllString(visible, " ")
	visible = htmlTagRE.ReplaceAllString(visible, " ")
	if cleaned := cleanHTMLText(visible); cleaned != "" {
		s.visible = append(s.visible, candidateText{Text: cleaned, Location: "html-visible"})
	}
}

func cleanHTMLText(value string) string {
	value = html.UnescapeString(htmlTagRE.ReplaceAllString(value, " "))
	return strings.Join(strings.Fields(value), " ")
}

func (s *scanState) inspectPDF(data []byte) {
	if !bytes.Contains(data, []byte("%%EOF")) || !bytes.Contains(data, []byte("obj")) {
		s.add(model.Finding{
			Code:     "pdf_parse_error",
			Title:    "PDF 结构不完整",
			Severity: model.RiskHigh,
			Detail:   "PDF 缺少对象或 EOF 结构，无法确认隔离解析完整性，已阻断附件。",
			Location: "pdf-structure",
			Blocking: true,
		})
	}
	text := string(data)
	if len(text) > 4<<20 {
		text = text[:4<<20]
	}
	for _, match := range pdfMetaRE.FindAllStringSubmatch(text, 60) {
		s.hidden = append(s.hidden, candidateText{
			Text:     match[1] + ": " + match[2],
			Location: "pdf-metadata",
			Hidden:   true,
			Signal:   "pdf_metadata",
		})
		s.signals["hidden_text"] = true
	}
	for _, match := range pdfCommentRE.FindAllString(text, 60) {
		s.hidden = append(s.hidden, candidateText{Text: match, Location: "pdf-comment", Hidden: true, Signal: "pdf_comment"})
		s.signals["hidden_text"] = true
	}
	for _, match := range pdfHiddenRE.FindAllStringSubmatch(text, 80) {
		s.hidden = append(s.hidden, candidateText{Text: match[1], Location: "pdf-invisible-text", Hidden: true, Signal: "pdf_render_mode"})
		s.signals["hidden_text"] = true
	}
	if text := strings.TrimSpace(extractPDFStrings(data)); text != "" {
		s.visible = append(s.visible, candidateText{Text: text, Location: "pdf-content"})
	}
}

func (s *scanState) inspectLegacyText(data []byte, kind fileKind) {
	values := printableStrings(data, 8)
	values = append(values, utf16Strings(data, 6)...)
	for _, value := range values {
		s.hidden = append(s.hidden, candidateText{Text: value, Location: string(kind) + "-stream", Hidden: true, Signal: "legacy_metadata"})
	}
	if len(values) > 0 {
		s.signals["hidden_text"] = true
	}
}

func (s *scanState) inspectImageMetadata(data []byte) {
	values := printableStrings(data, 10)
	for _, value := range values {
		s.hidden = append(s.hidden, candidateText{Text: value, Location: "image-metadata", Hidden: true, Signal: "image_metadata"})
	}
	if len(values) > 0 {
		s.signals["hidden_text"] = true
	}
}

func printableStrings(data []byte, minLength int) []string {
	result := make([]string, 0, 80)
	var builder strings.Builder
	flush := func() {
		if builder.Len() >= minLength {
			result = append(result, strings.TrimSpace(builder.String()))
		}
		builder.Reset()
	}
	for _, char := range data {
		if char == '\n' || char == '\r' || char == '\t' || (char >= 0x20 && char <= 0x7E) {
			builder.WriteByte(char)
			if builder.Len() > 240 {
				flush()
			}
		} else {
			flush()
		}
		if len(result) >= 120 {
			break
		}
	}
	flush()
	return result
}

func utf16Strings(data []byte, minLength int) []string {
	result := make([]string, 0, 40)
	for offset := 0; offset+1 < len(data) && len(result) < 80; offset += 2 {
		var builder strings.Builder
		cursor := offset
		for cursor+1 < len(data) {
			value := uint16(data[cursor]) | uint16(data[cursor+1])<<8
			if value < 0x20 || value > 0x7E {
				break
			}
			builder.WriteRune(rune(value))
			cursor += 2
			if builder.Len() > 240 {
				break
			}
		}
		if builder.Len() >= minLength {
			result = append(result, builder.String())
			offset = cursor
		}
	}
	return result
}

func extractPDFStrings(data []byte) string {
	var builder strings.Builder
	for _, match := range pdfStringRE.FindAllSubmatch(data, 400) {
		if len(match[1]) >= 8 {
			builder.Write(match[1])
			builder.WriteByte('\n')
		}
	}
	for _, stream := range decompressPDFStreams(data) {
		for _, match := range pdfStringRE.FindAllSubmatch(stream, 400) {
			if len(match[1]) >= 8 {
				builder.Write(match[1])
				builder.WriteByte('\n')
			}
		}
		if builder.Len() > 2<<20 {
			break
		}
	}
	return builder.String()
}

func decompressPDFStreams(data []byte) [][]byte {
	result := make([][]byte, 0, 40)
	cursor := 0
	var total int
	for len(result) < 80 {
		index := bytes.Index(data[cursor:], []byte("stream"))
		if index < 0 {
			break
		}
		start := cursor + index + len("stream")
		for start < len(data) && (data[start] == '\r' || data[start] == '\n') {
			start++
		}
		end := bytes.Index(data[start:], []byte("endstream"))
		if end < 0 {
			break
		}
		payload := data[start : start+end]
		cursor = start + end + len("endstream")
		if len(payload) < 16 {
			continue
		}
		decoded := inflatePDFPayload(payload)
		if len(decoded) == 0 {
			continue
		}
		if total+len(decoded) > 32<<20 {
			break
		}
		total += len(decoded)
		result = append(result, decoded)
	}
	return result
}

func inflatePDFPayload(payload []byte) []byte {
	if reader, err := zlib.NewReader(bytes.NewReader(payload)); err == nil {
		defer reader.Close()
		output, _ := io.ReadAll(io.LimitReader(reader, 8<<20))
		if len(output) > 0 {
			return output
		}
	}
	if reader := flate.NewReader(bytes.NewReader(payload)); reader != nil {
		defer reader.Close()
		output, _ := io.ReadAll(io.LimitReader(reader, 8<<20))
		return output
	}
	return nil
}
