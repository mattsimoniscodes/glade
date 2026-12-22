package dml

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/glade-sh/glade/internal/apexversion"
	"github.com/glade-sh/glade/internal/storage"
)

const (
	bundleConfigObject materializedDMLObject = "ApptBundleConfig"
	bundlePolicyObject materializedDMLObject = "ApptBundlePolicy"
)

// filterCriteriaUse names the filter criteria lookup of an object, the source
// objects whose criteria it accepts, and its name in the refusal.
type filterCriteriaUse struct {
	field, plural string
	sources       []string
}

var bundleFilterSources = []string{"ApptBundleAggrPolicy", "ApptBundleConfig", "ApptBundlePolicy"}

// NATIVE internal/apextest/testdata/conformance/recordset_filter_criteria/org.tsv
var filterCriteriaUses = map[materializedDMLObject]filterCriteriaUse{
	"ApptBundleAggrPolicy": {"FilterCriteriaId", "Appointment Bundle Aggregation Policies", bundleFilterSources},
	bundleConfigObject:     {"CriteriaForAutoUnbundlingId", "Appointment Bundle Configs", bundleFilterSources},
	bundlePolicyObject:     {"FilterCriteriaId", "Appointment Bundle Policies", bundleFilterSources},
	"Shift":                {"RecordsetFilterCriteriaId", "Shifts", []string{"Shift"}},
}

// validateFilterCriteriaUse refuses a filter criteria made for another object.
// Below API 52 criteria have no SourceObject; such criteria serve shifts only.
func (e *Engine) validateFilterCriteriaUse(record storage.Record) error {
	use, ok := filterCriteriaUses[materializedDMLObject(record.Object)]
	if !ok {
		return nil
	}
	id := fieldServiceReference(record, use.field)
	if id == "" {
		return nil
	}
	_, criteria, found := storage.LookupRecordByID(e.Org.Objects["RecordsetFilterCriteria"].Records, id)
	if !found {
		return nil
	}
	source := "Shift"
	if value, _ := criteria.GetField("SourceObject"); value.String != "" {
		source = value.String
	}
	if slices.ContainsFunc(use.sources, func(accepted string) bool { return strings.EqualFold(accepted, source) }) {
		return nil
	}
	return dmlErrorf("FIELD_INTEGRITY_EXCEPTION", []string{use.field}, "The filter criteria isn't available for %s. Enter a different filter criteria, or remove it.", use.plural)
}

// filterCriteriaSources maps each object filter criteria can be made for to
// the first API that lists it.
var filterCriteriaSources = map[string]int{
	"ApptBundleAggrPolicy": 52, "ApptBundleConfig": 52, "ApptBundlePolicy": 52, "MaintenanceWorkRule": 52, "Shift": 52,
	"RecordsetFltrCritMonitor": 56, "TimeSlot": 57, "ContractLineOutcome": 58,
}

// validateFilterCriteriaSource checks the source object of new filter criteria
// before any other required field.
func (e *Engine) validateFilterCriteriaSource(record storage.Record) error {
	const field = "SourceObject"
	major, known := apexversion.Major(e.Options.ApexSourceAPIVersion)
	if materializedDMLObject(record.Object) != "RecordsetFilterCriteria" || !known || major < 52 {
		return nil
	}
	value, _ := record.GetField(field)
	if value.Kind != storage.ValueString || strings.TrimSpace(value.String) == "" {
		return dmlErrorf("FIELD_INTEGRITY_EXCEPTION", []string{field}, "Something's not right with your filter criteria. The source object isn't valid, or you don't have access.")
	}
	for source, introduced := range filterCriteriaSources {
		if strings.EqualFold(source, value.String) && major >= introduced {
			return nil
		}
	}
	return labeledRestrictedPicklistValueError(field, storage.Field{Label: "Source Object"}, value.String)
}

// validateBundlePolicyNumbers checks the numeric limits of a bundle policy.
func (e *Engine) validateBundlePolicyNumbers(record storage.Record) error {
	if materializedDMLObject(record.Object) != bundlePolicyObject {
		return nil
	}
	if limit, _ := record.GetField("LimitAmountOfBundleMembers"); limit.Kind == storage.ValueInteger && limit.Integer >= 1000 {
		const message = "Limit Amount of Bundle Members: value outside of valid range on numeric field: "
		number := strconv.FormatInt(limit.Integer, 10)
		if apexversion.AtLeast(e.Options.ApexSourceAPIVersion, 65) {
			number = "the number " + number + " is too large; please enter a value with no more than 3 digits and 0 decimal places"
		}
		return dmlErrorf("NUMBER_OUTSIDE_VALID_RANGE", []string{"LimitAmountOfBundleMembers"}, "%s", message+number)
	}
	for _, rule := range []struct {
		field   string
		minimum int64
		message string
	}{
		{"LimitAmountOfBundleMembers", 2, "value outside of valid range on numeric field: "},
		{"LimitDurationOfBundle", 0, "The value must be greater than or equal to zero."},
		{"ConstantTimeValue", 0, "The value must be greater than or equal to zero."},
		{"Priority", 1, "The value must be greater than zero."},
	} {
		value, _ := record.GetField(rule.field)
		if value.Kind != storage.ValueInteger || value.Integer >= rule.minimum {
			continue
		}
		message := rule.message
		if rule.field == "LimitAmountOfBundleMembers" {
			message += strconv.FormatInt(value.Integer, 10)
		}
		return dmlErrorf("FIELD_INTEGRITY_EXCEPTION", []string{rule.field}, "%s", message)
	}
	return nil
}

// validateBundlePolicyUnique reports every value a bundle policy shares with
// a stored one. A policy's name and its priority are both unique.
func (e *Engine) validateBundlePolicyUnique(record storage.Record, currentID storage.ID) error {
	if materializedDMLObject(record.Object) != bundlePolicyObject {
		return nil
	}
	name, _ := record.GetField("Name")
	priority, _ := record.GetField("Priority")
	var sameName, samePriority storage.ID
	earlier := func(found, id storage.ID) bool { return found == "" || id.String() < found.String() }
	for id, stored := range e.Org.Objects[record.Object].Records {
		if stored.System.IsDeleted || id == currentID {
			continue
		}
		if value, _ := stored.GetField("Name"); name.String != "" && strings.EqualFold(value.String, name.String) && earlier(sameName, id) {
			sameName = id
		}
		if value, _ := stored.GetField("Priority"); priority.Kind == storage.ValueInteger && value.Kind == priority.Kind && value.Integer == priority.Integer && earlier(samePriority, id) {
			samePriority = id
		}
	}
	var shared []string
	if sameName != "" {
		shared = append(shared, fmt.Sprintf("Name duplicates value on record with id: %s", sameName))
	}
	if samePriority != "" {
		shared = append(shared, fmt.Sprintf("Priority duplicates value on record with id: %s", samePriority))
	}
	if len(shared) == 0 {
		return nil
	}
	return dmlErrorf("DUPLICATE_VALUE", nil, "duplicate value found: %s", strings.Join(shared, ", "))
}

// beginBundleConfigStatement notes whether the org already has its one
// appointment bundle config. Rows of the same statement do not see each other.
func (e *Engine) beginBundleConfigStatement(records []storage.Record) func() {
	previous := e.bundleConfigStored
	e.bundleConfigStored = false
	if slices.ContainsFunc(records, func(record storage.Record) bool { return strings.EqualFold(record.Object, string(bundleConfigObject)) }) {
		for _, stored := range e.Org.Objects[string(bundleConfigObject)].Records {
			if !stored.System.IsDeleted {
				e.bundleConfigStored = true
				break
			}
		}
	}
	return func() { e.bundleConfigStored = previous }
}

func (e *Engine) validateSingleBundleConfig(record storage.Record) error {
	if materializedDMLObject(record.Object) == bundleConfigObject && e.bundleConfigStored {
		return dmlErrorf("CANNOT_INSERT_UPDATE_ACTIVATE_ENTITY", []string{"Id"}, "We couldn’t create this appointment bundle config because you can’t have more than one.")
	}
	return nil
}
