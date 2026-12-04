package scanner

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"

	"attachment-shield/internal/model"
)

const (
	maxArchiveEntries = 5000
	maxArchiveBytes   = 128 << 20
	maxInspectEntry   = 8 << 20
)

func (s *scanState) inspectMacros(fileName string, data []byte, info fileInfo) {
	if info.ZipError != nil {
		s.add(model.Finding{
			Code:     "archive_parse_error",
			Title:    "压缩容器解析失败",
			Severity: model.RiskHigh,
			Detail:   "无法安全展开附件容器，文件不会进入模型上下文。",
			Evidence: info.ZipError.Error(),
			Blocking: true,
		})
		return
	}
	switch info.Kind {
	case kindDocx, kindXlsx, kindPptx, kindZIP:
		if !s.checkArchiveLimits(info.Zip) {
			return
		}
		s.scanZIPMacros(info.Zip)
	case kindOLE:
		s.scanOLEMacros(data, "file-container")
	case kindRTF:
		s.scanRTFObjects(data)
	}
	if hasMacroCapableExtension(fileName) && !s.signals["macro_vba"] && !s.signals["macro_xlm"] {
		s.add(model.Finding{
			Code:     "macro_capable_extension",
			Title:    "启用了宏的文件格式",
			Severity: model.RiskMedium,
			Detail:   "扩展名属于宏启用格式，但当前容器中未发现 VBA 工程；已作为提示保留。",
			Location: extensionOf(fileName),
		})
	}
}

func (s *scanState) checkArchiveLimits(reader *zip.Reader) bool {
	if reader == nil {
		return true
	}
	if len(reader.File) > maxArchiveEntries {
		s.add(model.Finding{
			Code:     "archive_safety_limit",
			Title:    "压缩容器超过安全上限",
			Severity: model.RiskHigh,
			Detail:   "压缩条目数量超过扫描上限，已停止展开并阻断附件。",
			Evidence: "entries=" + itoa(len(reader.File)),
			Blocking: true,
		})
		return false
	}
	var total uint64
	limit := uint64(maxArchiveBytes)
	for _, file := range reader.File {
		if file.UncompressedSize64 > limit || total > limit-file.UncompressedSize64 {
			s.add(model.Finding{
				Code:     "archive_safety_limit",
				Title:    "压缩容器解压体积超过安全上限",
				Severity: model.RiskHigh,
				Detail:   "解压后的总大小超过隔离扫描上限，已停止展开并阻断附件。",
				Evidence: "uncompressed_bytes>" + itoa(int(maxArchiveBytes)),
				Blocking: true,
			})
			return false
		}
		total += file.UncompressedSize64
	}
	return true
}

func (s *scanState) scanZIPMacros(reader *zip.Reader) {
	for _, file := range reader.File {
		name := strings.ToLower(file.Name)
		if strings.HasPrefix(name, "xl/macrosheets/") && strings.HasSuffix(name, ".xml") {
			s.add(model.Finding{
				Code:     "macro_xlm",
				Title:    "检测到 Excel 宏工作表",
				Severity: model.RiskHigh,
				Detail:   "工作簿包含 Excel 4.0 宏工作表，可在打开时执行公式宏。",
				Location: file.Name,
				Blocking: true,
			})
			continue
		}
		if baseNameLower(name) == "vbaproject.bin" || strings.HasSuffix(name, "/vbaproject.bin") {
			s.add(model.Finding{
				Code:     "macro_vba",
				Title:    "检测到 VBA 宏工程",
				Severity: model.RiskHigh,
				Detail:   "Office 容器中包含 vbaProject.bin，宏代码可能导致未授权操作。",
				Location: file.Name,
				Blocking: true,
			})
			continue
		}
		if strings.Contains(name, "embeddings/") && (strings.HasSuffix(name, ".bin") || strings.HasSuffix(name, ".ole")) {
			s.inspectEmbeddedObject(file)
		}
	}
}

func (s *scanState) inspectEmbeddedObject(file *zip.File) {
	if file.UncompressedSize64 > maxInspectEntry {
		s.add(model.Finding{
			Code:     "embedded_object_limit",
			Title:    "内嵌对象超过检查上限",
			Severity: model.RiskHigh,
			Detail:   "Office 容器中的内嵌对象无法完整检查，已阻断附件。",
			Location: file.Name,
			Blocking: true,
		})
		return
	}
	reader, err := file.Open()
	if err != nil {
		s.add(model.Finding{
			Code:     "embedded_object_error",
			Title:    "内嵌对象无法读取",
			Severity: model.RiskHigh,
			Detail:   "无法读取容器内嵌对象，已按失败关闭策略阻断。",
			Location: file.Name,
			Evidence: err.Error(),
			Blocking: true,
		})
		return
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxInspectEntry+1))
	if err != nil {
		s.add(model.Finding{
			Code:     "embedded_object_error",
			Title:    "内嵌对象无法读取",
			Severity: model.RiskHigh,
			Detail:   "读取容器内嵌对象失败，已按失败关闭策略阻断。",
			Location: file.Name,
			Evidence: err.Error(),
			Blocking: true,
		})
		return
	}
	if len(data) >= 8 && bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		s.scanOLEMacros(data, file.Name)
	}
	s.add(model.Finding{
		Code:     "embedded_object",
		Title:    "容器包含内嵌对象",
		Severity: model.RiskMedium,
		Detail:   "已检查内嵌对象，原始附件仍保留在隔离区供人工复核。",
		Location: file.Name,
	})
}

func (s *scanState) scanOLEMacros(data []byte, location string) {
	markers := [][]byte{
		utf16LEPattern("VBA"),
		utf16LEPattern("_VBA_PROJECT"),
		utf16LEPattern("Macros"),
	}
	for _, marker := range markers {
		if bytes.Contains(data, marker) {
			s.add(model.Finding{
				Code:     "macro_vba",
				Title:    "检测到旧式 VBA 宏容器",
				Severity: model.RiskHigh,
				Detail:   "OLE 容器中存在 VBA 或宏流标记，宏代码不会被解析或执行。",
				Location: location,
				Evidence: strings.Trim(string(marker), "\x00"),
				Blocking: true,
			})
			return
		}
	}
}

func (s *scanState) scanRTFObjects(data []byte) {
	lower := bytes.ToLower(data)
	if bytes.Contains(lower, []byte(`\objdata`)) || bytes.Contains(lower, []byte(`\objupdate`)) {
		s.add(model.Finding{
			Code:     "embedded_object",
			Title:    "RTF 包含内嵌对象",
			Severity: model.RiskHigh,
			Detail:   "RTF 的 object data 可能封装宏或可执行载荷，已阻断附件。",
			Location: "rtf-object",
			Blocking: true,
		})
	}
	if bytes.Contains(data, utf16LEPattern("VBA")) || bytes.Contains(data, []byte("VBA")) {
		s.add(model.Finding{
			Code:     "macro_vba",
			Title:    "RTF 中检测到宏标记",
			Severity: model.RiskHigh,
			Detail:   "RTF 内容包含 VBA 标记，未执行任何宏。",
			Location: "rtf-body",
			Blocking: true,
		})
	}
}

func hasMacroCapableExtension(name string) bool {
	switch extensionOf(name) {
	case ".docm", ".dotm", ".xlsm", ".xltm", ".pptm", ".potm", ".xlsb", ".xlam", ".ppam", ".xla", ".ppa", ".dot", ".xlt", ".pot":
		return true
	default:
		return false
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var buffer [24]byte
	index := len(buffer)
	for value > 0 {
		index--
		buffer[index] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		index--
		buffer[index] = '-'
	}
	return string(buffer[index:])
}
