package service

import (
	"sort"

	"imageannotation/internal/domain"
)

// mergeRegions is the protection boundary for re-recognition. A confirmed
// manual snapshot wins over any detected region with the same id, and manual
// regions missing from the new detection are kept rather than dropped.
func mergeRegions(detected []domain.Region, records []domain.ManualRecord) ([]domain.Region, int) {
	manual := make(map[string]domain.ManualRecord, len(records))
	for _, record := range records {
		manual[record.RegionID] = record
	}

	regions := make([]domain.Region, 0, len(detected)+len(records))
	seen := make(map[string]bool, len(detected))
	preserved := 0
	for _, region := range detected {
		seen[region.ID] = true
		if record, ok := manual[region.ID]; ok {
			region = applyManual(region, record)
		}
		if region.Status == domain.StatusConfirmed {
			preserved++
		}
		regions = append(regions, region)
	}

	extras := make([]domain.ManualRecord, 0, len(records))
	for _, record := range records {
		if !seen[record.RegionID] {
			extras = append(extras, record)
		}
	}
	sort.Slice(extras, func(i, j int) bool {
		if extras[i].Region.BBox.Y != extras[j].Region.BBox.Y {
			return extras[i].Region.BBox.Y < extras[j].Region.BBox.Y
		}
		if extras[i].Region.BBox.X != extras[j].Region.BBox.X {
			return extras[i].Region.BBox.X < extras[j].Region.BBox.X
		}
		return extras[i].RegionID < extras[j].RegionID
	})
	for _, record := range extras {
		region := snapshot(record)
		if region.Status == domain.StatusConfirmed {
			preserved++
		}
		regions = append(regions, region)
	}
	return regions, preserved
}

func applyManual(detected domain.Region, record domain.ManualRecord) domain.Region {
	switch {
	case record.Deleted:
		return snapshot(record)
	case record.Confirmed:
		return snapshot(record)
	default:
		region := detected
		if record.TextOverride != nil {
			region.Text = *record.TextOverride
			region.TextSupplemented = true
		}
		region.Status = domain.StatusPending
		return region
	}
}

func snapshot(record domain.ManualRecord) domain.Region {
	region := record.Region
	region.Status = domain.StatusPending
	if record.Deleted {
		region.Status = domain.StatusDeleted
	}
	if record.Confirmed {
		region.Status = domain.StatusConfirmed
	}
	if record.TextOverride != nil {
		region.Text = *record.TextOverride
		region.TextSupplemented = true
	}
	return region
}
