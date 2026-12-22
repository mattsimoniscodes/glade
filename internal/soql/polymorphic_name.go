package soql

import (
	"strings"
	"sync"

	"github.com/glade-sh/glade/internal/storage"
)

// catalogNameFields caches the name field of standard objects that have no
// field called Name, by object name; queries ask once per row.
var catalogNameFields sync.Map

// polymorphicTargetField returns the field of one target that a field read
// through a polymorphic lookup stands for. Such a lookup reads Salesforce's
// Name entity, whose Name is the target's own name field: ShiftNumber on
// Shift, AbsenceNumber on ResourceAbsence.
// NATIVE L2DriftQ.values internal/apextest/testdata/conformance/standard_catalog_additions/queries.tsv
func polymorphicTargetField(relation storage.Relationship, target storage.ObjectDefinition, field string) string {
	if !relation.Polymorphic || !strings.EqualFold(field, "Name") {
		return field
	}
	if _, ok := target.Fields["Name"]; ok {
		return field
	}
	name, ok := catalogNameFields.Load(target.APIName)
	if !ok {
		found := ""
		storage.VisitStandardFields(target.APIName, func(candidate string) {
			if flagged, known := storage.StandardFieldNameFlag(target, candidate); found == "" && known && flagged {
				found = candidate
			}
		})
		name, _ = catalogNameFields.LoadOrStore(target.APIName, found)
	}
	if name := name.(string); name != "" {
		if _, ok := target.Fields[name]; ok {
			return name
		}
	}
	return field
}
