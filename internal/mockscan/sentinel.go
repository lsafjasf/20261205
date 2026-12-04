package mockscan

import "bytes"

// Sentinel markers are byte patterns injected by fixture files to drive
// the fully local mock pipeline without any external service.
var (
	// CorruptionMarker marks permanent damage at a concrete offset.
	CorruptionMarker = []byte("MOCK_CORRUPT:")
	// ScanFailMarker makes the integrity scan fail in a retryable way.
	ScanFailMarker = []byte("MOCK_SCAN_FAIL")
	// ParseRetryMarker makes parsing fail until the attempt counter
	// reaches ParseRetrySucceedAttempt.
	ParseRetryMarker = []byte("MOCK_PARSE_RETRY")
	// TruncatedMarker simulates a truncated container (missing tail).
	TruncatedMarker = []byte("MOCK_TRUNCATED")
)

// ParseRetrySucceedAttempt is the 1-based attempt on which a
// MOCK_PARSE_RETRY file finally parses successfully.
const ParseRetrySucceedAttempt = 2

// MarkerHit describes one marker found inside a file.
type MarkerHit struct {
	Marker []byte
	Offset int64
}

func findMarkers(data []byte) []MarkerHit {
	markers := [][]byte{CorruptionMarker, ScanFailMarker, ParseRetryMarker, TruncatedMarker}
	var hits []MarkerHit
	for _, marker := range markers {
		if offset := bytes.Index(data, marker); offset >= 0 {
			hits = append(hits, MarkerHit{Marker: marker, Offset: int64(offset)})
		}
	}
	return hits
}

func markerName(marker []byte) string { return string(marker) }
