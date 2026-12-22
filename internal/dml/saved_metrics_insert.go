package dml

import "github.com/glade-sh/glade/internal/storage"

const orgMetricObject materializedDMLObject = "OrgMetric"
const orgMetricScanSummaryObject materializedDMLObject = "OrgMetricScanSummary"

// SavedLoadedInsertCaptured reports the source APIs of the captured saved
// metric insert rows.
func SavedLoadedInsertCaptured(api string) bool {
	switch api {
	case "62.0", "67.0", "68.0":
		return true
	}
	return false
}

func (e *Engine) validateSavedMetricReferenceInsert(record storage.Record) error {
	if !SavedLoadedInsertCaptured(e.Options.SavedLoadedInsertAPI) {
		return nil
	}
	// Both captured records had no inputs. Preserve normal reference and
	// required-field validation for supplied values, including explicit nulls.
	if record.ID != "" || len(record.Fields) != 0 || len(record.ExplicitNulls) != 0 {
		return nil
	}
	switch materializedDMLObject(record.Object) {
	case orgMetricObject, orgMetricScanSummaryObject:
		return dmlErrorf("INSUFFICIENT_ACCESS_ON_CROSS_REFERENCE_ENTITY", nil, "insufficient access rights on cross-reference id")
	}
	return nil
}
