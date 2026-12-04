package scanner

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"strings"

	"attachment-shield/internal/model"
)

const maxXMLPart = 12 << 20

type xmlBudget struct {
	parts int
	chars int
}

func (s *scanState) inspectOOXML(reader *zip.Reader, kind fileKind) {
	hiddenSheets := hiddenWorksheetPaths(reader)
	budget := &xmlBudget{}
	for _, file := range reader.File {
		lowerName := strings.ToLower(file.Name)
		if !strings.HasSuffix(lowerName, ".xml") || strings.HasPrefix(lowerName, "xl/worksheets/") && !isWorksheetXML(lowerName) {
			continue
		}
		defaultHidden := ooxmlPartHidden(lowerName, kind)
		if hiddenSheets[strings.TrimPrefix(lowerName, "/")] {
			defaultHidden = true
		}
		if file.UncompressedSize64 > maxXMLPart {
			s.add(model.Finding{
				Code:     "xml_part_limit",
				Title:    "XML 部件超过扫描上限",
				Severity: model.RiskHigh,
				Detail:   "XML 部件过大，无法在隔离区内完整检查，已阻断附件。",
				Location: file.Name,
				Blocking: true,
			})
			continue
		}
		content, err := readZipFile(file, maxXMLPart)
		if err != nil {
			s.add(model.Finding{
				Code:     "xml_read_error",
				Title:    "XML 部件读取失败",
				Severity: model.RiskHigh,
				Detail:   "无法读取 Office XML 部件，已按失败关闭策略阻断。",
				Location: file.Name,
				Evidence: err.Error(),
				Blocking: true,
			})
			continue
		}
		if err := s.collectXMLText(content, file.Name, defaultHidden, budget); err != nil {
			s.add(model.Finding{
				Code:     "xml_parse_error",
				Title:    "XML 部件解析失败",
				Severity: model.RiskHigh,
				Detail:   "Office XML 结构无法安全解析，附件不会进入模型上下文。",
				Location: file.Name,
				Evidence: err.Error(),
				Blocking: true,
			})
		}
	}
}

func ooxmlPartHidden(name string, kind fileKind) bool {
	switch kind {
	case kindDocx:
		return name != "word/document.xml"
	case kindPptx:
		return !strings.HasPrefix(name, "ppt/slides/slide") || strings.Contains(name, "/_rels/")
	case kindXlsx:
		return !isWorksheetXML(name) && name != "xl/workbook.xml" && name != "xl/sharedstrings.xml"
	default:
		return true
	}
}

func isWorksheetXML(name string) bool {
	return strings.HasPrefix(name, "xl/worksheets/") &&
		strings.HasSuffix(name, ".xml") &&
		!strings.Contains(name, "/_rels/")
}

func (s *scanState) collectXMLText(content []byte, part string, defaultHidden bool, budget *xmlBudget) error {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	decoder.Strict = true
	hiddenRun := false
	deleted := 0
	partHidden := defaultHidden
	textDepth := 0
	var textBuffer strings.Builder
	lastLocation := part

	addCandidate := func(value string, hidden bool, reason string) {
		value = strings.TrimSpace(value)
		if value == "" || budget.chars >= 2<<20 {
			return
		}
		budget.chars += len([]rune(value))
		candidate := candidateText{Text: value, Location: lastLocation, Hidden: hidden, Signal: reason}
		if hidden {
			s.hidden = append(s.hidden, candidate)
			s.signals["hidden_text"] = true
			return
		}
		s.visible = append(s.visible, candidate)
	}

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case xml.StartElement:
			local := strings.ToLower(value.Name.Local)
			lastLocation = part + ":" + local
			switch local {
			case "vanish":
				hiddenRun = true
				if attr := xmlAttr(value, "val"); attr == "false" || attr == "0" {
					hiddenRun = false
				}
			case "color":
				color := strings.ToLower(xmlAttr(value, "val"))
				if color == "ffffff" || color == "white" {
					hiddenRun = true
				}
			case "sz":
				size := xmlAttr(value, "val")
				if size == "1" || size == "2" || size == "3" || size == "4" {
					hiddenRun = true
				}
			case "del":
				deleted++
			case "sld":
				if show := xmlAttr(value, "show"); show == "0" || show == "false" {
					partHidden = true
				}
			case "hidden":
				if attr := strings.ToLower(xmlAttr(value, "val")); attr == "" || attr == "1" || attr == "true" {
					hiddenRun = true
				}
			case "r":
				hiddenRun = false
			case "t", "text":
				if textDepth == 0 {
					textBuffer.Reset()
				}
				textDepth++
			case "sheet":
				if state := strings.ToLower(xmlAttr(value, "state")); state == "hidden" || state == "veryhidden" {
					addCandidate(xmlAttr(value, "name"), true, "hidden_sheet_name")
				}
			}
			if partHidden {
				for _, attr := range value.Attr {
					if len(attr.Value) > 8 && !strings.Contains(attr.Value, "://") {
						addCandidate(attr.Value, true, "hidden_metadata")
					}
				}
			}
		case xml.CharData:
			if textDepth > 0 {
				textBuffer.Write(value)
				continue
			}
			if partHidden || budget.parts < 50 {
				text := strings.TrimSpace(string(value))
				if text != "" {
					addCandidate(text, partHidden || deleted > 0, "hidden_metadata")
					budget.parts++
				}
			}
		case xml.Comment:
			addCandidate(string(value), true, "xml_comment")
		case xml.EndElement:
			local := strings.ToLower(value.Name.Local)
			switch local {
			case "t", "text":
				if textDepth > 0 {
					textDepth--
				}
				if textDepth == 0 {
					addCandidate(textBuffer.String(), partHidden || hiddenRun || deleted > 0, "hidden_text")
					textBuffer.Reset()
				}
			case "r":
				hiddenRun = false
			case "del":
				if deleted > 0 {
					deleted--
				}
			}
		}
	}
	return nil
}

func xmlAttr(element xml.StartElement, local string) string {
	local = strings.ToLower(local)
	for _, attr := range element.Attr {
		if strings.ToLower(attr.Name.Local) == local {
			return attr.Value
		}
	}
	return ""
}

func readZipFile(file *zip.File, limit int64) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(io.LimitReader(reader, limit))
}

func hiddenWorksheetPaths(reader *zip.Reader) map[string]bool {
	result := map[string]bool{}
	workbookFile := findZipFile(reader, "xl/workbook.xml")
	relsFile := findZipFile(reader, "xl/_rels/workbook.xml.rels")
	if workbookFile == nil || relsFile == nil {
		return result
	}
	workbook, err := readZipFile(workbookFile, maxXMLPart)
	if err != nil {
		return result
	}
	rels, err := readZipFile(relsFile, maxXMLPart)
	if err != nil {
		return result
	}
	relationships := map[string]string{}
	decoder := xml.NewDecoder(bytes.NewReader(rels))
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		if start, ok := token.(xml.StartElement); ok && strings.EqualFold(start.Name.Local, "Relationship") {
			id := xmlAttr(start, "Id")
			target := xmlAttr(start, "Target")
			if id != "" && target != "" {
				target = strings.ReplaceAll(target, `\`, "/")
				if strings.HasPrefix(target, "/") || strings.HasPrefix(strings.ToLower(target), "xl/") {
					target = strings.TrimPrefix(target, "/")
					relationships[id] = path.Clean(target)
				} else {
					relationships[id] = path.Clean(path.Join("xl", target))
				}
			}
		}
	}
	decoder = xml.NewDecoder(bytes.NewReader(workbook))
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		start, ok := token.(xml.StartElement)
		if !ok || !strings.EqualFold(start.Name.Local, "sheet") {
			continue
		}
		state := strings.ToLower(xmlAttr(start, "state"))
		if state != "hidden" && state != "veryhidden" {
			continue
		}
		relID := ""
		for _, attr := range start.Attr {
			if strings.EqualFold(attr.Name.Local, "id") {
				relID = attr.Value
				break
			}
		}
		if target := relationships[relID]; target != "" {
			result[strings.ToLower(target)] = true
		}
	}
	return result
}

func findZipFile(reader *zip.Reader, name string) *zip.File {
	name = strings.ToLower(name)
	for _, file := range reader.File {
		if strings.ToLower(strings.TrimPrefix(file.Name, "/")) == name {
			return file
		}
	}
	return nil
}
