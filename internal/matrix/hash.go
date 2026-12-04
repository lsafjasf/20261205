package matrix

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
)

func writeString(b []byte, s string) []byte {
	b = strconv.AppendInt(b, int64(len(s)), 10)
	b = append(b, ':')
	b = append(b, s...)
	return b
}

// HashBytes returns a stable hex SHA-256 digest of the given bytes.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// BasisHash deterministically captures everything that can change a
// combination's mock response or expectation: template body/version, the
// input variables, language, model and the expected output itself.
func BasisHash(t Template, in InputSet, language, model, expected string) string {
	b := make([]byte, 0, 256)
	b = writeString(b, t.ID)
	b = writeString(b, t.Body)
	b = strconv.AppendInt(b, int64(t.Version), 10)
	b = append(b, '|')

	keys := make([]string, 0, len(in.Variables))
	for k := range in.Variables {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b = writeString(b, k)
		b = writeString(b, in.Variables[k])
	}
	b = append(b, '|')
	b = writeString(b, language)
	b = writeString(b, model)
	b = writeString(b, expected)
	return HashBytes(b)
}

// DocumentHash hashes a full matrix snapshot for version bookkeeping.
func DocumentHash(m *Matrix) string {
	b := make([]byte, 0, 1024)
	b = writeString(b, m.Template.ID)
	b = writeString(b, m.Template.Body)
	b = strconv.AppendInt(b, int64(m.Template.Version), 10)
	for _, in := range m.Inputs {
		b = writeString(b, in.ID)
		keys := make([]string, 0, len(in.Variables))
		for k := range in.Variables {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b = writeString(b, k)
			b = writeString(b, in.Variables[k])
		}
	}
	for _, l := range m.Languages {
		b = writeString(b, l)
	}
	for _, md := range m.Models {
		b = writeString(b, md)
	}
	for _, r := range m.Results {
		b = writeString(b, r.Combo.Key())
		b = writeString(b, r.Expected)
		b = writeString(b, r.Actual)
		b = writeString(b, r.Status)
		b = writeString(b, r.BasisHash)
		if r.Confirmed {
			b = append(b, '1')
		} else {
			b = append(b, '0')
		}
		b = writeString(b, r.ConfirmedBy)
		b = writeString(b, r.ConfirmNote)
	}
	return HashBytes(b)
}
