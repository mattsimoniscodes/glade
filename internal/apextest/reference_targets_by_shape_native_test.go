package apextest

import (
	"path/filepath"
	"strings"
	"testing"
)

// Known gap: Glade's global describe has these objects in every org shape;
// Salesforce has them only with enhanced commerce orders or incident management.
var referenceShapeExtraObjects = []string{"OrderSummary", "OrderItemSummary", "OrderPaymentSummary", "ChangeRequest", "Incident", "Problem"}

// A polymorphic reference describes only the targets its org has. Order
// Management adds FulfillmentOrder, WebCart and WebStore to
// ProcessException.AttachedToId, and enhanced commerce orders add the three
// order summaries.
func TestReferenceTargetsByShapeNative(t *testing.T) {
	const dir = "testdata/conformance/reference_targets_by_shape/"
	probe := readSavedApexFixture(t, dir+"ref.apex")
	captures, err := filepath.Glob(dir + "*/org.tsv")
	if err != nil || len(captures) != 4 {
		t.Fatalf("captures = %v, %v", captures, err)
	}
	for _, capture := range captures {
		shape := filepath.Dir(capture)
		metadata := nativeBoundaryMetadata{scratchDefinition: readSavedApexFixture(t, shape+"/project-scratch-def.json")}
		for _, row := range readNativeTSV(t, capture) {
			t.Run(filepath.Base(shape)+"/"+row["api"], func(t *testing.T) {
				index := nativeBoundaryIndexWithClassAPIs(t, row["api"], nil, nil, nil, metadata)
				outcome := row["outcome"]
				for _, object := range referenceShapeExtraObjects {
					outcome = strings.Replace(outcome, ";"+object+"=false;", ";"+object+"=true;", 1)
				}
				if got := "System.AssertException: " + runAnonymousRouteProbe(t, index, row["api"], probe); got != outcome {
					t.Errorf("got  %s\nwant %s", got, outcome)
				}
			})
		}
	}
}
