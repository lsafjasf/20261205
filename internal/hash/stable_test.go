package hash

import (
	"testing"

	"experiment-split/internal/experiment"
)

func TestBucketIsDeterministic(t *testing.T) {
	first, basis, err := Bucket("exp:x:v1", "user-42")
	if err != nil {
		t.Fatalf("bucket: %v", err)
	}
	second, _, err := Bucket("exp:x:v1", "user-42")
	if err != nil {
		t.Fatalf("bucket second: %v", err)
	}
	if first != second {
		t.Fatalf("stable hash changed: %d vs %d", first, second)
	}
	if basis.HashInput != "exp:x:v1:user-42" || basis.Buckets != 100 {
		t.Fatalf("unexpected basis: %+v", basis)
	}
	if first < 0 || first >= 100 {
		t.Fatalf("bucket out of range: %d", first)
	}
}

func TestBucketRejectsEmptyIdentity(t *testing.T) {
	if _, _, err := Bucket("salt", ""); err == nil {
		t.Fatal("expected error for empty identity key")
	}
}

func TestPickGroupFollowsRolloutRanges(t *testing.T) {
	groups := []experiment.Group{
		{Name: "control", Rollout: 80},
		{Name: "treatment", Rollout: 20},
	}
	name, err := PickGroup(groups, 79)
	if err != nil || name != "control" {
		t.Fatalf("bucket 79 => %q, %v", name, err)
	}
	name, err = PickGroup(groups, 80)
	if err != nil || name != "treatment" {
		t.Fatalf("bucket 80 => %q, %v", name, err)
	}
}

func TestPickGroupRejectsBadRolloutSum(t *testing.T) {
	groups := []experiment.Group{{Name: "a", Rollout: 50}}
	if _, err := PickGroup(groups, 1); err == nil {
		t.Fatal("expected rollout sum validation error")
	}
}

func TestBucketsSpreadAcrossUsers(t *testing.T) {
	seen := map[int]bool{}
	for i := range 500 {
		bucket, _, err := Bucket("salt", "user-"+itoa(i))
		if err != nil {
			t.Fatalf("bucket user %d: %v", i, err)
		}
		seen[bucket] = true
	}
	if len(seen) < 50 {
		t.Fatalf("hash distribution looks degenerate: only %d distinct buckets", len(seen))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
