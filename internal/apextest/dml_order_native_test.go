package apextest

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestDMLRowOrderMatchesNative updates, deletes and undeletes lists that are not
// in the order of their Ids: one object type and two, more than 200 rows, rows
// that a trigger, a rule or a text that is too long refuses, all or none and
// partial.
//
// NATIVE dml_row_order/org.tsv, @IsTest at 50.0, 62.0, 67.0 and 68.0.
func TestDMLRowOrderMatchesNative(t *testing.T) {
	replayCapturedMethods(t, "testdata/conformance/dml_row_order", rowOrderGaps)
}

// rowOrderGaps still differ:
//   - An all-or-none statement with a refused row ends there, native lets the
//     other rows run to the end before it undoes everything (refuse, many, and the
//     row without an Id in odd).
//   - A list made as List<SObject> is deleted in one run also above 200 rows
//     (account205, custom205, many).
//   - A list of two object types runs its triggers once for each type, native for
//     each run of one type (types).
var rowOrderGaps = []string{
	"account205", "custom205", "many", "odd", "refuse_after", "refuse_before", "refuse_rule", "refuse_text", "types",
	"typed_many", "typed_odd", "typed_refuse_after", "typed_refuse_before", "typed_refuse_rule", "typed_refuse_text",
}

// TestDMLRowOrderPartialMatchesNative compares the partial saves of the same
// methods alone, which only the chunks of List<SObject> and the runs of two object
// types leave different.
func TestDMLRowOrderPartialMatchesNative(t *testing.T) {
	replayCapturedMethods(t, "testdata/conformance/dml_row_order", []string{"account205", "custom205", "many", "types"}, func(text string) string {
		return strings.Join(slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return !strings.Contains(line, " part: ") }), "\n")
	})
}

// TestDMLTriggerChunksMatchesNative counts the rows of each trigger run for lists
// of 199 to 401 rows. A delete takes a list that was made as List<SObject> 200 rows
// at a time, any other list, a list of Ids or a query in one run. An undelete is
// always one run, an insert, update and upsert never. The untyped deletes still
// run at once here.
//
// NATIVE dml_trigger_chunks/org.tsv, @IsTest at 50.0, 62.0, 67.0 and 68.0.
func TestDMLTriggerChunksMatchesNative(t *testing.T) {
	replayCapturedMethods(t, "testdata/conformance/dml_trigger_chunks", []string{"Account_201_untyped", "L2ChAll_201_untyped", "L2ChAll_401_untyped"})
}

// selfUpdateGaps still differ: a flow that puts a text that is no Id in a lookup
// (native refuses every row, here the lookup stays empty), a formula with a date
// that does not exist (blank natively, the next month here), and a child that moves
// from or to a parent in its before update trigger while a new child of that parent
// is pending: the total over both parents counts the pending row in the refused run.
var selfUpdateGaps = []string{"flow_ref", "flow_date", "other1", "rollup1"}

// TestParentSelfUpdateMatchesNative saves child rows in the before update trigger
// of their own parent, and gives a parent values that do not fit in a before-save
// flow.
//
// NATIVE parent_self_update/org.tsv, @IsTest at 50.0, 62.0, 67.0 and 68.0.
func TestParentSelfUpdateMatchesNative(t *testing.T) {
	replayCapturedMethods(t, "testdata/conformance/parent_self_update", selfUpdateGaps)
}

var cascadeParentRun = regexp.MustCompile(`[PO]\[[^\]]*\]`)

// TestCascadeParentRunsMatchesNative deletes and undeletes parents with four kinds
// of children: the parents of each kind run on their own. The kinds come in no
// fixed order, so each step is compared without it.
//
// NATIVE cascade_parent_runs/org.tsv, @IsTest at 50.0, 62.0, 67.0 and 68.0.
func TestCascadeParentRunsMatchesNative(t *testing.T) {
	replayCapturedMethods(t, "testdata/conformance/cascade_parent_runs", nil, func(text string) string {
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			if name, runs, ok := strings.Cut(line, ": "); ok {
				found := cascadeParentRun.FindAllString(runs, -1)
				slices.Sort(found)
				lines[i] = name + ": " + strings.Join(found, " ")
			}
		}
		return strings.Join(lines, "\n")
	})
}
