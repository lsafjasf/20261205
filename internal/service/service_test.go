package service

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"imageannotation/internal/domain"
	"imageannotation/internal/mock"
	"imageannotation/internal/store"
)

func newTestService(t *testing.T) (*Service, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return New(st, mock.NewCatalog()), st, dir
}

func regionByID(t *testing.T, regions []domain.Region, id string) domain.Region {
	t.Helper()
	for _, region := range regions {
		if region.ID == id {
			return region
		}
	}
	t.Fatalf("region %q not found", id)
	return domain.Region{}
}

func pointer(value string) *string {
	return &value
}

func TestConfirmedRegionSurvivesRerecognition(t *testing.T) {
	svc, _, _ := newTestService(t)
	workspace, err := svc.Workspace("harbor", "")
	if err != nil {
		t.Fatalf("workspace: %v", err)
	}
	sun := regionByID(t, workspace.Regions, "sun")
	manualText := "人工确认：右上方的落日清晰可见。"
	result, err := svc.MutateRegion("harbor", "sun", Mutation{
		BaseVersion: "v1",
		Action:      ActionConfirm,
		Text:        pointer(manualText),
	})
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	confirmed := regionByID(t, result.Workspace.Regions, "sun")
	if confirmed.Status != domain.StatusConfirmed {
		t.Fatalf("status = %q, want confirmed", confirmed.Status)
	}
	if confirmed.Text != manualText {
		t.Fatalf("text = %q, want manual text", confirmed.Text)
	}

	result, err = svc.Recognize("harbor", "v1")
	if err != nil {
		t.Fatalf("recognize: %v", err)
	}
	if result.Workspace.Recognition.Run != 2 {
		t.Fatalf("run = %d, want 2", result.Workspace.Recognition.Run)
	}
	preserved := regionByID(t, result.Workspace.Regions, "sun")
	if preserved.Status != domain.StatusConfirmed || preserved.Text != manualText {
		t.Fatalf("confirmed region overwritten: %#v", preserved)
	}
	if preserved.BBox != sun.BBox {
		t.Fatalf("confirmed bbox changed: got %#v want %#v", preserved.BBox, sun.BBox)
	}
	boat := regionByID(t, result.Workspace.Regions, "sailboat")
	if boat.Text == "" || boat.Text == "水面中央的白色帆船，船身朝向右方。" {
		t.Fatalf("unconfirmed region did not receive recognition drift: %q", boat.Text)
	}
	if _, ok := findRegion(result.Workspace.Regions, "birds"); !ok {
		t.Fatal("second recognition run should add the bird region")
	}
}

func TestVersionSwitchArchivesAndInvalidatesReferences(t *testing.T) {
	svc, st, dir := newTestService(t)
	if _, err := svc.MutateRegion("harbor", "sun", Mutation{
		BaseVersion: "v1", Action: ActionConfirm, Text: pointer("人工确认落日"),
	}); err != nil {
		t.Fatalf("confirm sun: %v", err)
	}
	if _, err := svc.MutateRegion("harbor", "sailboat", Mutation{
		BaseVersion: "v1", Action: ActionEdit, Text: pointer("补充：帆船在画面中央"),
	}); err != nil {
		t.Fatalf("edit boat: %v", err)
	}

	result, err := svc.ActivateVersion("harbor", "v1", "v2")
	if err != nil {
		t.Fatalf("activate v2: %v", err)
	}
	if result.Workspace.Image.Version != "v2" {
		t.Fatalf("active version = %q", result.Workspace.Image.Version)
	}
	archived, ok := st.LastInvalidation("harbor")
	if !ok {
		t.Fatal("missing invalidation record")
	}
	if archived.OldVersion != "v1" || archived.NewVersion != "v2" {
		t.Fatalf("unexpected invalidation: %#v", archived)
	}
	if len(archived.References) != 2 {
		t.Fatalf("archived %d references, want 2", len(archived.References))
	}
	if records := st.ManualRecords("harbor", "v1"); len(records) != 0 {
		t.Fatalf("old manual records still active: %#v", records)
	}
	if records := st.ManualRecords("harbor", "v2"); len(records) != 0 {
		t.Fatalf("v1 manual records leaked into v2: %#v", records)
	}
	_, err = svc.MutateRegion("harbor", "sun", Mutation{
		BaseVersion: "v1", Action: ActionConfirm, Text: pointer("旧页面提交"),
	})
	var stale *StaleVersionError
	if !errors.As(err, &stale) || stale.Current != "v2" {
		t.Fatalf("expected stale version error, got %v", err)
	}

	var invalidationFile domain.InvalidationsFile
	readJSON(t, filepath.Join(dir, "invalidations.json"), &invalidationFile)
	if len(invalidationFile.Records) != 1 || len(invalidationFile.Records[0].References) != 2 {
		t.Fatalf("invalidations JSON not maintained: %#v", invalidationFile)
	}
	var reviewsFile domain.ReviewsFile
	readJSON(t, filepath.Join(dir, "reviews.json"), &reviewsFile)
	if len(reviewsFile.Records) != 0 {
		t.Fatalf("old references remain in reviews JSON: %#v", reviewsFile.Records)
	}
}

func TestDeletedRegionIsNotRevivedByRecognition(t *testing.T) {
	svc, _, _ := newTestService(t)
	if _, err := svc.MutateRegion("harbor", "lighthouse", Mutation{
		BaseVersion: "v1", Action: ActionDelete,
	}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	result, err := svc.Recognize("harbor", "v1")
	if err != nil {
		t.Fatalf("recognize: %v", err)
	}
	lighthouse := regionByID(t, result.Workspace.Regions, "lighthouse")
	if lighthouse.Status != domain.StatusDeleted {
		t.Fatalf("deleted region status = %q", lighthouse.Status)
	}
	if result.Workspace.Stats.Deleted != 1 {
		t.Fatalf("deleted stats = %#v", result.Workspace.Stats)
	}
	if _, err := svc.MutateRegion("harbor", "lighthouse", Mutation{
		BaseVersion: "v1", Action: ActionRestore,
	}); err != nil {
		t.Fatalf("restore: %v", err)
	}
}

func TestEditedTextSurvivesRecognitionWithoutOverwritingSnapshot(t *testing.T) {
	svc, _, _ := newTestService(t)
	manualText := "人工补充：帆面上有一处高光。"
	if _, err := svc.MutateRegion("harbor", "sailboat", Mutation{
		BaseVersion: "v1", Action: ActionEdit, Text: pointer(manualText),
	}); err != nil {
		t.Fatalf("edit: %v", err)
	}
	result, err := svc.Recognize("harbor", "v1")
	if err != nil {
		t.Fatalf("recognize: %v", err)
	}
	boat := regionByID(t, result.Workspace.Regions, "sailboat")
	if boat.Text != manualText || !boat.TextSupplemented {
		t.Fatalf("edited text lost after recognition: %#v", boat)
	}
	if boat.Status != domain.StatusPending {
		t.Fatalf("unconfirmed edit became %q", boat.Status)
	}
}

func TestManualRecordsPersistAcrossReopen(t *testing.T) {
	svc, _, dir := newTestService(t)
	if _, err := svc.MutateRegion("harbor", "mountains", Mutation{
		BaseVersion: "v1", Action: ActionEdit, Text: pointer("补充：山脊向左侧延伸"),
	}); err != nil {
		t.Fatalf("edit: %v", err)
	}
	var reviews domain.ReviewsFile
	readJSON(t, filepath.Join(dir, "reviews.json"), &reviews)
	if len(reviews.Records) != 1 || reviews.Records[0].TextOverride == nil {
		t.Fatalf("manual record not written to JSON: %#v", reviews)
	}

	reopened, err := store.Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	workspace, err := New(reopened, mock.NewCatalog()).Workspace("harbor", "")
	if err != nil {
		t.Fatalf("reopened workspace: %v", err)
	}
	mountain := regionByID(t, workspace.Regions, "mountains")
	if mountain.Text != "补充：山脊向左侧延伸" || !mountain.TextSupplemented {
		t.Fatalf("manual text lost after reopen: %#v", mountain)
	}
}

func TestImageRendersAtOriginalCoordinateSpace(t *testing.T) {
	svc, _, _ := newTestService(t)
	for _, version := range []string{"v1", "v2"} {
		data, err := svc.ImagePNG("harbor", version)
		if err != nil {
			t.Fatalf("render %s: %v", version, err)
		}
		if len(data) == 0 {
			t.Fatalf("empty png for %s", version)
		}
		info, err := svc.catalog.Version("harbor", version)
		if err != nil {
			t.Fatalf("version: %v", err)
		}
		if info.Width != 1600 || info.Height != 1000 {
			t.Fatalf("coordinate space = %d×%d", info.Width, info.Height)
		}
	}
}

func readJSON(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}
