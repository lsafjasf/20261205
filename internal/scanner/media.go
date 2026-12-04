package scanner

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"attachment-shield/internal/model"
)

type fileKind string

const (
	kindUnknown fileKind = "unknown"
	kindEmpty   fileKind = "empty"
	kindPDF     fileKind = "pdf"
	kindZIP     fileKind = "zip"
	kindDocx    fileKind = "docx"
	kindXlsx    fileKind = "xlsx"
	kindPptx    fileKind = "pptx"
	kindOLE     fileKind = "ole"
	kindRTF     fileKind = "rtf"
	kindHTML    fileKind = "html"
	kindText    fileKind = "text"
	kindJSON    fileKind = "json"
	kindXML     fileKind = "xml"
	kindPNG     fileKind = "png"
	kindJPEG    fileKind = "jpeg"
	kindGIF     fileKind = "gif"
	kindBMP     fileKind = "bmp"
	kindWEBP    fileKind = "webp"
	kindTIFF    fileKind = "tiff"
	kindPE      fileKind = "pe"
	kindELF     fileKind = "elf"
	kindArchive fileKind = "archive"
)

type fileInfo struct {
	Kind      fileKind
	MediaType string
	Zip       *zip.Reader
	ZipError  error
}

func detectFile(name string, data []byte) fileInfo {
	if len(data) == 0 {
		return fileInfo{Kind: kindEmpty, MediaType: "application/x-empty"}
	}
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return fileInfo{Kind: kindPDF, MediaType: "application/pdf"}
	case isZIP(data):
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		info := fileInfo{Kind: kindZIP, MediaType: "application/zip", Zip: reader, ZipError: err}
		if err == nil {
			kind, mediaType := classifyZIP(reader)
			info.Kind = kind
			info.MediaType = mediaType
		}
		return info
	case bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}):
		return fileInfo{Kind: kindOLE, MediaType: "application/x-ole-storage"}
	case bytes.HasPrefix(data, []byte(`{\rtf`)):
		return fileInfo{Kind: kindRTF, MediaType: "application/rtf"}
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return fileInfo{Kind: kindPNG, MediaType: "image/png"}
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return fileInfo{Kind: kindJPEG, MediaType: "image/jpeg"}
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		return fileInfo{Kind: kindGIF, MediaType: "image/gif"}
	case bytes.HasPrefix(data, []byte("BM")):
		return fileInfo{Kind: kindBMP, MediaType: "image/bmp"}
	case bytes.HasPrefix(data, []byte("RIFF")) && len(data) > 12 && string(data[8:12]) == "WEBP":
		return fileInfo{Kind: kindWEBP, MediaType: "image/webp"}
	case bytes.HasPrefix(data, []byte{'I', 'I', '*', 0}) || bytes.HasPrefix(data, []byte{'M', 'M', 0, '*'}):
		return fileInfo{Kind: kindTIFF, MediaType: "image/tiff"}
	case bytes.HasPrefix(data, []byte("MZ")):
		return fileInfo{Kind: kindPE, MediaType: "application/vnd.microsoft.portable-executable"}
	case bytes.HasPrefix(data, []byte{0x7F, 'E', 'L', 'F'}):
		return fileInfo{Kind: kindELF, MediaType: "application/x-elf"}
	case bytes.HasPrefix(data, []byte{0x1F, 0x8B}) || bytes.HasPrefix(data, []byte("7z\xBC\xAF\x27\x1C")) || bytes.HasPrefix(data, []byte("Rar!\x1A\x07")):
		return fileInfo{Kind: kindArchive, MediaType: "application/x-compressed"}
	}

	text := bytes.TrimSpace(data)
	if len(text) > 0 && json.Valid(text) {
		return fileInfo{Kind: kindJSON, MediaType: "application/json"}
	}
	lower := strings.ToLower(string(text))
	if strings.Contains(lower, "<html") || strings.HasPrefix(lower, "<!doctype html") || strings.Contains(lower, "<body") {
		return fileInfo{Kind: kindHTML, MediaType: "text/html"}
	}
	if strings.HasPrefix(lower, "<?xml") || (strings.HasPrefix(lower, "<") && strings.Contains(lower, "</")) {
		return fileInfo{Kind: kindXML, MediaType: "application/xml"}
	}
	if isLikelyText(data) {
		return fileInfo{Kind: kindText, MediaType: "text/plain"}
	}
	return fileInfo{Kind: kindUnknown, MediaType: cleanMediaType(http.DetectContentType(data))}
}

func isZIP(data []byte) bool {
	return bytes.HasPrefix(data, []byte("PK\x03\x04")) ||
		bytes.HasPrefix(data, []byte("PK\x05\x06")) ||
		bytes.HasPrefix(data, []byte("PK\x07\x08"))
}

func classifyZIP(reader *zip.Reader) (fileKind, string) {
	names := make(map[string]bool, len(reader.File))
	for _, file := range reader.File {
		names[strings.ToLower(file.Name)] = true
	}
	switch {
	case names["word/document.xml"]:
		return kindDocx, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case names["xl/workbook.xml"]:
		return kindXlsx, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case names["ppt/presentation.xml"]:
		return kindPptx, "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	default:
		return kindZIP, "application/zip"
	}
}

func cleanMediaType(value string) string {
	if index := strings.Index(value, ";"); index >= 0 {
		return value[:index]
	}
	return value
}

func isLikelyText(data []byte) bool {
	sample := data
	if len(sample) > 4096 {
		sample = sample[:4096]
	}
	if !utf8.Valid(sample) {
		return false
	}
	control := 0
	for _, char := range sample {
		if char < 0x20 && char != '\n' && char != '\r' && char != '\t' {
			control++
		}
	}
	return control < len(sample)/20
}

func (s *scanState) checkDisguise(name string, info fileInfo) {
	ext := extensionOf(name)
	if ext == "" || info.Kind == kindEmpty {
		return
	}
	expected := expectedKinds(ext)
	if len(expected) == 0 {
		return
	}
	if !containsKind(expected, info.Kind) {
		s.add(model.Finding{
			Code:     "file_type_mismatch",
			Title:    "伪装文件或扩展名不一致",
			Severity: model.RiskHigh,
			Detail:   fmt.Sprintf("文件扩展名为 %s，但内容识别为 %s，附件未进入模型上下文。", ext, info.MediaType),
			Location: "file-signature",
			Blocking: true,
		})
	}
}

func expectedKinds(ext string) []fileKind {
	switch ext {
	case ".pdf":
		return []fileKind{kindPDF}
	case ".docx", ".docm", ".dotx", ".dotm":
		return []fileKind{kindDocx}
	case ".xlsx", ".xlsm", ".xltx", ".xltm":
		return []fileKind{kindXlsx}
	case ".pptx", ".pptm", ".potx", ".potm":
		return []fileKind{kindPptx}
	case ".doc", ".xls", ".ppt", ".msg":
		return []fileKind{kindOLE}
	case ".zip":
		return []fileKind{kindZIP}
	case ".rtf":
		return []fileKind{kindRTF}
	case ".html", ".htm":
		return []fileKind{kindHTML}
	case ".txt", ".md", ".log", ".csv", ".tsv", ".yaml", ".yml":
		return []fileKind{kindText}
	case ".json":
		return []fileKind{kindJSON, kindText}
	case ".xml", ".svg":
		return []fileKind{kindXML, kindText}
	case ".png":
		return []fileKind{kindPNG}
	case ".jpg", ".jpeg":
		return []fileKind{kindJPEG}
	case ".gif":
		return []fileKind{kindGIF}
	case ".bmp":
		return []fileKind{kindBMP}
	case ".webp":
		return []fileKind{kindWEBP}
	case ".tif", ".tiff":
		return []fileKind{kindTIFF}
	case ".exe", ".dll", ".sys":
		return []fileKind{kindPE}
	case ".gz", ".tgz", ".7z", ".rar":
		return []fileKind{kindArchive}
	default:
		return nil
	}
}

func containsKind(kinds []fileKind, target fileKind) bool {
	for _, kind := range kinds {
		if kind == target {
			return true
		}
	}
	return false
}

func utf16LEPattern(value string) []byte {
	raw := []byte(value)
	result := make([]byte, len(raw)*2)
	for index, char := range raw {
		binary.LittleEndian.PutUint16(result[index*2:], uint16(char))
	}
	return result
}

func baseNameLower(name string) string {
	return strings.ToLower(filepath.Base(name))
}
