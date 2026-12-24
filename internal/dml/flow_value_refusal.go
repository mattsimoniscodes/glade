package dml

import (
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"

	"github.com/glade-sh/glade/internal/storage"
)

// FlowBeforeSaveRefusal is the row error of a save whose before-save flow gives a
// custom error or fails. A flow that is only not supported here is neither.
func FlowBeforeSaveRefusal(err error) (Result, bool) {
	if failure, custom := FlowCustomErrorFailureResult(err); custom {
		return failure, true
	}
	if strings.Contains(err.Error(), "unsupported side-effect steps") {
		return Result{}, false
	}
	return FlowSourceRefusal(err)
}

// FlowValueRefusal checks the values that before-save flows gave a record. A text
// or number that does not fit its field refuses every record of the save, a value
// that a restricted picklist does not have only this one.
//
// NATIVE parent_self_update/org.tsv flow_long, flow_small and flow_pick, @IsTest
// at 50.0, 62.0, 67.0 and 68.0
func (e *Engine) FlowValueRefusal(before, after storage.Record) (failure Result, all bool) {
	objectName, ok := storage.ResolveObjectName(*e.Org, after.Object)
	if !ok {
		return Result{}, false
	}
	definition := e.Org.Objects[objectName].Definition
	names := make([]string, 0, len(after.Fields))
	for name, value := range after.Fields {
		if old, had := before.Fields[name]; !had || !storage.ValuesEqual(old, value) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		field, value := definition.Fields[name], after.Fields[name]
		only := storage.Record{Object: objectName, Fields: map[string]storage.Value{name: value.Clone()}}
		if err := e.applyStringLengthRules(definition, &only, false, false); err != nil {
			return resultFromError("", err), true
		}
		if err := flowNumberOutsideRange(name, field, value); err != nil {
			return resultFromError("", err), true
		}
		if err := validateRestrictedPicklistField(&only, name, field, value); err != nil {
			failure := resultFromError("", err)
			failure.Fields = nil
			failure.Error = fmt.Sprintf("We can't save this record because the “%s” process failed. Give your Salesforce admin these details. CANNOT_EXECUTE_FLOW_TRIGGER: %s", flowThatSets(definition, name), failure.Error)
			failure.Errors = nil
			return failure, false
		}
	}
	return Result{}, false
}

func flowThatSets(definition storage.ObjectDefinition, name string) string {
	sets := func(updates []storage.WorkflowFieldUpdate) bool {
		return slices.ContainsFunc(updates, func(update storage.WorkflowFieldUpdate) bool { return strings.EqualFold(update.Field, name) })
	}
	for _, rule := range sortedFlowRules(definition.FlowRules) {
		step := func(step storage.FlowStep) bool { return sets(step.FieldUpdates) }
		if activeFlowForTrigger(rule, "RecordBeforeSave") && (sets(rule.FieldUpdates) || slices.ContainsFunc(rule.Steps, step) || slices.ContainsFunc(rule.Branches, func(branch storage.FlowBranch) bool {
			return sets(branch.FieldUpdates) || slices.ContainsFunc(branch.Steps, step)
		})) {
			return processFlowLabel(rule)
		}
	}
	return ""
}

func flowNumberOutsideRange(name string, field storage.Field, value storage.Value) error {
	if field.Type != storage.FieldDecimal && field.Type != storage.FieldInteger || field.Precision < 1 || field.Precision > 18 {
		return nil
	}
	number, ok := summaryNumericRat(value)
	digits := field.Precision - field.Scale
	if !ok || new(big.Rat).Abs(number).Cmp(new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil))) < 0 {
		return nil
	}
	text := summaryDecimalString(number)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return dmlErrorf("NUMBER_OUTSIDE_VALID_RANGE", []string{name}, "%s: value outside of valid range on numeric field: the number %s is too large; please enter a value with no more than %d digits and %d decimal places", field.Label, text, digits, field.Scale)
}

// TextLengthRefusal is the row error of a record with a text that is longer than
// its custom field.
func (e *Engine) TextLengthRefusal(record storage.Record) Result {
	objectName, ok := storage.ResolveObjectName(*e.Org, record.Object)
	if !ok || e.Options.AllowFieldTruncation {
		return Result{}
	}
	definition := e.Org.Objects[objectName].Definition
	for _, name := range slices.Sorted(maps.Keys(record.Fields)) {
		field, value := definition.Fields[name], record.Fields[name]
		if value.Kind != storage.ValueString || field.Length <= 0 || len(value.String) <= field.Length || !hasCustomFieldSuffix(name) {
			continue
		}
		only := storage.Record{Object: objectName, Fields: map[string]storage.Value{name: value.Clone()}}
		if err := e.applyStringLengthRules(definition, &only, false, false); err != nil {
			return resultFromError("", err)
		}
	}
	return Result{}
}

func hasCustomFieldSuffix(name string) bool {
	return len(name) > 3 && strings.EqualFold(name[len(name)-3:], "__c")
}
