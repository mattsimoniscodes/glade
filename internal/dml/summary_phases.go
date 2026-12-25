package dml

import (
	"slices"
	"strings"

	"github.com/glade-sh/glade/internal/storage"
)

// SummaryPhase is the part of a delete or undelete in which the rows of one child
// object reach their parents.
type SummaryPhase struct {
	Updates []SummaryUpdate
	engine  *Engine
	hold    *storage.SummaryHold
	landed  map[string]storage.Value
	changed map[string][]string
}

// SummaryPhases splits the parent updates of a delete or undelete by the object of
// the rows that caused them. own is the object of the statement. A delete lands
// its own rows first and then the rows that went with them, object by object, an
// undelete the other way round. It returns nil for a single object.
//
// In which order the objects come depends on the org: two new orgs with the same
// metadata differ. Here it is the order of their names.
//
// NATIVE cascade_parent_runs/org.tsv, @IsTest at 50.0, 62.0, 67.0 and 68.0, and
// rollup_random/org.tsv delA and undA cases at 62.0 and 68.0
func (e *Engine) SummaryPhases(op, own string, updates []SummaryUpdate) []*SummaryPhase {
	if op != "delete" && op != "undelete" {
		return nil
	}
	if canonical, ok := storage.ResolveObjectName(*e.Org, own); ok {
		own = canonical
	}
	updates = slices.Clone(updates)
	for i := range updates {
		if slices.Contains(updates[i].from, own) {
			// What the cascade changes in the statement's own rows reaches the
			// parents over them with these rows.
			updates[i].from = []string{own}
		}
	}
	var causes []string
	for _, update := range updates {
		for _, cause := range update.from {
			if !slices.Contains(causes, cause) {
				causes = append(causes, cause)
			}
		}
	}
	if len(causes) < 2 {
		return nil
	}
	slices.SortFunc(causes, func(a, b string) int {
		if a == own || b == own {
			return map[bool]int{true: -1, false: 1}[a == own]
		}
		return strings.Compare(a, b)
	})
	if op == "undelete" {
		slices.Reverse(causes)
	}
	phases := make([]*SummaryPhase, len(causes))
	for i := range phases {
		phases[i] = &SummaryPhase{engine: e, landed: map[string]storage.Value{}, changed: map[string][]string{}}
	}
	for _, update := range updates {
		definition := e.Org.Objects[update.Object].Definition
		row := summaryHoldKey(update.Object, update.After.ID, "")
		// before and after are the parent around each phase.
		phaseOf := map[string]int{}
		for name, field := range definition.Fields {
			if field.Type == storage.FieldSummary {
				phaseOf[name] = slices.Index(causes, e.summaryFieldCause(update, field))
			}
		}
		before := update.Before
		for i, cause := range causes {
			if !slices.Contains(update.from, cause) {
				continue
			}
			part := SummaryUpdate{Object: update.Object, Before: before.Clone(), After: before.Clone(), rows: update.rows, from: []string{cause}}
			for name, phase := range phaseOf {
				if phase == i {
					setSummaryValue(&part.After, name, update.After)
				}
			}
			before = part.After
			phases[i].Updates = append(phases[i].Updates, part)
		}
		for name, phase := range phaseOf {
			if phase < 0 {
				continue
			}
			key := row + strings.ToLower(name)
			if value, ok := e.summaryLanded[key]; ok {
				phases[phase].landed[key] = value
			}
			object := strings.ToLower(update.Object)
			if !slices.Contains(phases[phase].changed[object], name) {
				phases[phase].changed[object] = append(phases[phase].changed[object], name)
			}
			old := e.storedSummaryValue(update.Before, name, definition.Fields[name])
			if value, ok := e.summaryLanded[key]; ok {
				old = value
			} else {
				old = e.outerHeldValue(key, old)
			}
			// Until its phase the roll-up reads as before.
			for _, earlier := range phases[:phase] {
				if earlier.hold == nil {
					earlier.hold = &storage.SummaryHold{Values: map[string]storage.Value{}, Landing: true}
				}
				earlier.hold.Values[key] = old
				earlier.hold.AddField(update.Object, name)
			}
		}
	}
	for i, cause := range causes {
		sortSummaryParents(phases[i].Updates, e.summaryObjectOrder(cause))
	}
	return phases
}

// summaryObjectOrder is the order in which the parents over the rows of one
// object run.
func (e *Engine) summaryObjectOrder(object string) map[string]int {
	known := e.summaryObjects
	defer func() { e.summaryObjects = known }()
	e.summaryObjects = nil
	e.orderSummaryObjects(object)
	return e.summaryObjects
}

// summaryFieldCause is the object among the causes of an update whose rows change
// a roll-up, directly or through the roll-ups that it sums.
func (e *Engine) summaryFieldCause(update SummaryUpdate, field storage.Field) string {
	for range 10 {
		child, name := splitSummaryQualifiedField(field.SummarizedField)
		if child == "" {
			child, _ = splitSummaryQualifiedField(field.SummaryForeignKey)
		}
		canonical, ok := storage.ResolveObjectName(*e.Org, child)
		if !ok {
			return ""
		}
		if slices.Contains(update.from, canonical) {
			return canonical
		}
		definition := e.Org.Objects[canonical].Definition
		name, ok = storage.ResolveFieldName(definition, e.Org.Namespace, name)
		if field = definition.Fields[name]; !ok || field.Type != storage.FieldSummary {
			return ""
		}
	}
	return ""
}

func setSummaryValue(record *storage.Record, name string, from storage.Record) {
	value, ok := from.Fields[name]
	if !ok {
		delete(record.Fields, name)
		return
	}
	if record.Fields == nil {
		record.Fields = map[string]storage.Value{}
	}
	record.Fields[name] = value
}

// Begin hides the roll-ups of the later phases and starts the landing of this one.
// The function returned ends both.
func (p *SummaryPhase) Begin() (*SummaryLanding, func()) {
	e := p.engine
	if p.hold != nil {
		e.Org.SummaryHolds = append(e.Org.SummaryHolds, p.hold)
	}
	e.summaryLanded, e.summaryLandedFields, e.summaryChanged = p.landed, p.changed, p.changed
	landing := e.BeginSummaryLanding(p.Updates)
	return landing, func() {
		landing.Remove()
		if i := slices.Index(e.Org.SummaryHolds, p.hold); p.hold != nil && i >= 0 {
			e.Org.SummaryHolds = append(e.Org.SummaryHolds[:i:i], e.Org.SummaryHolds[i+1:]...)
		}
	}
}
