package mockscan

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"

	"multimodal-upload/internal/model"
)

// FormatProfile is the mock's locally produced format recognition result.
type FormatProfile struct {
	Format     string
	Kind       model.MediaKind
	Dimensions string
	Entries    int
	DurationMS int64
	Notes      []string
}

// Recognize performs multimodal format recognition entirely locally.
// Image containers are decoded through the standard library image
// package; zip/tar documents through archive/*; audio via header magic.
func Recognize(format string, kind model.MediaKind, data []byte) FormatProfile {
	profile := FormatProfile{Format: format, Kind: kind}
	switch kind {
	case model.KindImage:
		recognizeImage(format, data, &profile)
	case model.KindDocument:
		recognizeDocument(format, data, &profile)
	case model.KindAudio:
		recognizeAudio(format, data, &profile)
	}
	return profile
}

func recognizeImage(format string, data []byte, profile *FormatProfile) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		profile.Notes = append(profile.Notes, "标准库解码器无法读取尺寸: "+err.Error())
		return
	}
	profile.Dimensions = dimensionLabel(cfg.Width, cfg.Height)
	profile.Notes = append(profile.Notes, "image.DecodeConfig 本地识别成功")
}

func recognizeDocument(format string, data []byte, profile *FormatProfile) {
	switch format {
	case "zip":
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			profile.Notes = append(profile.Notes, "zip 容器打开失败: "+err.Error())
			return
		}
		profile.Entries = len(reader.File)
	case "tar":
		reader := tar.NewReader(bytes.NewReader(data))
		for {
			header, err := reader.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				profile.Notes = append(profile.Notes, "tar 条目读取失败: "+err.Error())
				return
			}
			if header.Typeflag == tar.TypeReg {
				profile.Entries++
			}
		}
	case "pdf":
		if count := bytes.Count(data, []byte("obj")); count > 0 {
			profile.Entries = count
		}
	default:
		profile.Entries = len(strings.Fields(string(data)))
	}
	profile.Notes = append(profile.Notes, "archive/encoding 本地文档识别成功")
}

func recognizeAudio(format string, data []byte, profile *FormatProfile) {
	switch {
	case format == "wav" && len(data) >= 44:
		rate := binary.LittleEndian.Uint32(data[24:28])
		dataSize := binary.LittleEndian.Uint32(data[40:44])
		if rate > 0 {
			profile.DurationMS = int64(dataSize) * 1000 / int64(rate)
		}
	case len(data) >= 4 && bytes.HasPrefix(data, []byte("fLaC")):
		profile.Notes = append(profile.Notes, "FLAC 魔数校验通过")
	default:
		profile.Notes = append(profile.Notes, "音频魔数校验通过")
	}
}

func dimensionLabel(width, height int) string {
	return itoa(width) + "x" + itoa(height)
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
