package validate

import (
	"bytes"
	"io"
	"net/http"

	"multimodal-upload/internal/model"
)

// sniffSize is the header size required by net/http detection plus our
// extra magic-number checks (FLAC header is 4 bytes, OGG also 4).
const sniffSize = 512

// TypeInfo is the result of identifying one file's real type.
type TypeInfo struct {
	MediaType string
	Format    string
	Kind      model.MediaKind
	Header    []byte
}

// DetectType identifies a file from its real bytes using only the Go
// standard library (net/http.DetectContentType plus explicit magic
// numbers for containers that the generic sniffer reports as octet-stream).
func DetectType(r io.Reader) (TypeInfo, error) {
	header := make([]byte, sniffSize)
	n, err := io.ReadFull(r, header)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return TypeInfo{}, err
	}
	header = header[:n]

	mediaType := http.DetectContentType(header)
	format, kind := classify(header, mediaType)
	return TypeInfo{
		MediaType: mediaType,
		Format:    format,
		Kind:      kind,
		Header:    bytes.Clone(header),
	}, nil
}

func classify(header []byte, mediaType string) (string, model.MediaKind) {
	switch {
	case hasPrefix(header, "fLaC"):
		return "flac", model.KindAudio
	case hasPrefix(header, "OggS"):
		return "ogg", model.KindAudio
	case hasPrefix(header, "RIFF") && len(header) >= 12 && bytes.HasPrefix(header[8:], []byte("WAVE")):
		return "wav", model.KindAudio
	case hasPrefix(header, "ID3"), hasPrefix(header, []byte{0xFF, 0xFB}), hasPrefix(header, []byte{0xFF, 0xF3}), hasPrefix(header, []byte{0xFF, 0xF2}):
		return "mp3", model.KindAudio
	case hasPrefix(header, "MThd"):
		return "midi", model.KindAudio
	}

	switch mediaType {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
		return mediaType[6:], model.KindImage
	case "audio/mpeg":
		return "mp3", model.KindAudio
	case "audio/aiff", "audio/x-aiff":
		return "aiff", model.KindAudio
	case "audio/wave", "audio/x-wav":
		return "wav", model.KindAudio
	case "video/mp4", "audio/mp4":
		return "mp4", model.KindAudio
	case "application/zip":
		if hasPrefix(header, "PK\x03\x04") {
			return "zip", model.KindDocument
		}
	case "application/pdf":
		return "pdf", model.KindDocument
	case "text/plain; charset=utf-8", "text/plain; charset=us-ascii":
		return "text", model.KindDocument
	case "text/csv; charset=utf-8":
		return "csv", model.KindDocument
	case "text/html; charset=utf-8":
		return "html", model.KindDocument
	case "application/rtf":
		return "rtf", model.KindDocument
	case "application/x-tar":
		return "tar", model.KindDocument
	}

	if len(header) >= 4 && bytes.Equal(header[:4], []byte("%PDF")) {
		return "pdf", model.KindDocument
	}
	return "unknown", model.KindUnknown
}

func hasPrefix(header []byte, prefix any) bool {
	switch p := prefix.(type) {
	case string:
		return bytes.HasPrefix(header, []byte(p))
	case []byte:
		return bytes.HasPrefix(header, p)
	}
	return false
}
