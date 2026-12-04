package ledger

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync/atomic"
	"time"
)

var idSequence atomic.Uint64

func defaultID(prefix string) string {
	var random [8]byte
	_, _ = rand.Read(random[:])
	sequence := idSequence.Add(1)
	return fmt.Sprintf("%s_%d_%s_%d", prefix, time.Now().UnixNano(), hex.EncodeToString(random[:]), sequence)
}

func deterministicID(prefix string, sequence uint64) string {
	return fmt.Sprintf("%s_%06d", prefix, sequence)
}
