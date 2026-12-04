package lifecycle

import (
	"fmt"
	"time"

	"attachmentlifecycle/internal/model"
	"attachmentlifecycle/internal/store"
)

func quotaRecordID(action, operationID string) string {
	return action + ":" + operationID
}

func findQuota(records []model.QuotaRecord, id string) (model.QuotaRecord, bool) {
	for _, rec := range records {
		if rec.ID == id {
			return rec, true
		}
	}
	return model.QuotaRecord{}, false
}

// reserveQuota is idempotent per operation ID. A retried upload that reached
// the ledger before a process restart cannot consume quota twice.
func reserveQuota(st *store.State, rec model.QuotaRecord) error {
	q := st.Quota()
	if _, ok := findQuota(q.Records, rec.ID); ok {
		return nil
	}
	if rec.Bytes < 0 {
		return fmt.Errorf("%w: negative upload size", ErrInvalidInput)
	}
	if q.UsedBytes+rec.Bytes > q.LimitBytes {
		return fmt.Errorf("%w: need %d bytes, %d available", ErrQuotaExceeded, rec.Bytes, q.LimitBytes-q.UsedBytes)
	}
	q.UsedBytes += rec.Bytes
	rec.UsedAfter = q.UsedBytes
	q.Records = append(q.Records, rec)
	return nil
}

// commitQuota finalizes the reservation. It records the transition but never
// adds the bytes a second time.
func commitQuota(st *store.State, rec model.QuotaRecord) {
	q := st.Quota()
	if _, ok := findQuota(q.Records, rec.ID); ok {
		return
	}
	rec.UsedAfter = q.UsedBytes
	q.Records = append(q.Records, rec)
}

// releaseQuota refunds at most once. Repeated cleanup or cancel calls are
// harmless and leave a single release history record.
func releaseQuota(st *store.State, rec model.QuotaRecord) {
	q := st.Quota()
	if _, ok := findQuota(q.Records, rec.ID); ok {
		return
	}
	q.UsedBytes -= rec.Bytes
	if q.UsedBytes < 0 {
		q.UsedBytes = 0
	}
	rec.UsedAfter = q.UsedBytes
	q.Records = append(q.Records, rec)
}

func atUTC(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t.UTC()
}
