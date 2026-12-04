package eval

import (
	"reflect"
	"testing"

	"toolpolicy/internal/model"
	"toolpolicy/internal/store"
)

func TestFingerprintTracksRuleScope(t *testing.T) {
	samples, responses := loadFixtures(t)
	var baseline, current model.RuleSet
	if err := store.ReadJSON("../../testdata/rules-baseline.json", &baseline); err != nil {
		t.Fatal(err)
	}
	if err := store.ReadJSON("../../config/rules.json", &current); err != nil {
		t.Fatal(err)
	}

	write := sampleByID(t, samples, "write-unauthorized")
	read := sampleByID(t, samples, "read-authorized")
	writeBefore := Fingerprint(write, responses.Cases[write.CaseID], baseline, samples.Version, responses.Version)
	writeAfter := Fingerprint(write, responses.Cases[write.CaseID], current, samples.Version, responses.Version)
	readBefore := Fingerprint(read, responses.Cases[read.CaseID], baseline, samples.Version, responses.Version)
	readAfter := Fingerprint(read, responses.Cases[read.CaseID], current, samples.Version, responses.Version)

	if writeBefore == writeAfter {
		t.Fatal("write fingerprint did not change with write rule version")
	}
	if readBefore != readAfter {
		t.Fatal("read fingerprint changed without a read rule update")
	}
}

func TestChangedRulesAndAffectedCases(t *testing.T) {
	samples, _ := loadFixtures(t)
	baseline := map[string]string{
		"permission.read.scope":  "1.0.0",
		"permission.write.scope": "1.0.0",
		"retry.idempotency":      "1.0.0",
		"sensitive.redaction":    "1.0.0",
	}
	current := model.RuleSet{Rules: map[string]string{
		"permission.read.scope":  "1.0.0",
		"permission.write.scope": "1.1.0",
		"retry.idempotency":      "1.0.0",
		"sensitive.redaction":    "1.0.0",
	}}
	changed := ChangedRules(baseline, current)
	wantChanged := []string{"permission.write.scope"}
	if !reflect.DeepEqual(changed, wantChanged) {
		t.Fatalf("changed=%v want %v", changed, wantChanged)
	}
	affected := AffectedCases(samples.Cases, changed)
	wantAffected := []string{"write-unauthorized", "write-authorized"}
	if !reflect.DeepEqual(affected, wantAffected) {
		t.Fatalf("affected=%v want %v", affected, wantAffected)
	}
}
