package validate

import (
	"bytes"
	"testing"

	"multimodal-upload/internal/model"
)

func TestDetectTypeRealSignatures(t *testing.T) {
	cases := []struct {
		name   string
		header []byte
		kind   model.MediaKind
		format string
	}{
		{"png", pngHeader(), model.KindImage, "png"},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 16, 'J', 'F', 'I', 'F'}, model.KindImage, "jpeg"},
		{"flac", []byte("fLaC" + "extra-bytes"), model.KindAudio, "flac"},
		{"ogg", []byte("OggS" + "extra-bytes"), model.KindAudio, "ogg"},
		{"pdf", []byte("%PDF-1.7 rest of header"), model.KindDocument, "pdf"},
		{"zip", []byte("PK\x03\x04" + "rest"), model.KindDocument, "zip"},
		{"text", []byte("plain text document without magic"), model.KindDocument, "text"},
		{"unknown", []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05}, model.KindUnknown, "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info, err := DetectType(bytes.NewReader(tc.header))
			if err != nil {
				t.Fatalf("DetectType error: %v", err)
			}
			if info.Kind != tc.kind || info.Format != tc.format {
				t.Fatalf("got kind=%s format=%s, want %s/%s",
					info.Kind, info.Format, tc.kind, tc.format)
			}
		})
	}
}

func pngHeader() []byte {
	return []byte{
		0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A,
		0, 0, 0, 13, 'I', 'H', 'D', 'R',
	}
}
