package dml

import (
	"maps"
	"math/big"
	"strings"

	"github.com/glade-sh/glade/internal/storage"
)

// A save owns its totals. Holds and trigger landing still see the same
// sequence of causes, including changes that cancel inside the save.
type summaryBatch struct {
	child   string
	fields  map[summaryFieldKey]*summaryCalculation
	pending map[summaryRowKey]map[string]storage.Value
	order   []summaryRowKey
}

type summaryFieldKey struct{ object, field string }
type summaryRowKey struct {
	object string
	id     storage.ID
}

func (e *Engine) beginSummaryBatch(records []storage.Record) *summaryBatch {
	outer := e.summaryBatch
	if outer != nil {
		e.flushSummaryBatch()
		e.summaryBatch = nil
	}
	if len(records) < 2 || e.Org == nil {
		return outer
	}
	child := records[0].Object
	if _, ok := e.Org.Objects[child]; !ok {
		child, ok = storage.ResolveObjectName(*e.Org, child)
		if !ok {
			return outer
		}
	}
	if len(e.summaryRelationsForChild(child)) == 0 {
		return outer
	}
	if _, tracked := e.Org.Objects[child].RecordsToken(); !tracked {
		return outer
	}
	for i := 1; i < len(records); i++ {
		if records[i].Object != records[0].Object {
			return outer
		}
	}
	if !e.acyclicSummaries(child, make(map[string]bool)) {
		return outer
	}
	b := &summaryBatch{child: child, fields: make(map[summaryFieldKey]*summaryCalculation)}
	if e.canStageSummaries(child) {
		b.pending = make(map[summaryRowKey]map[string]storage.Value)
	}
	e.summaryBatch = b
	return outer
}

// A repeated object can change a contribution behind the accumulator.
// Entries are false on the current path and true once all parents are safe.
func (e *Engine) acyclicSummaries(child string, done map[string]bool) bool {
	if safe, seen := done[child]; seen {
		return safe
	}
	done[child] = false
	for _, rel := range e.summaryRelationsForChild(child) {
		if !e.acyclicSummaries(rel.parentObject, done) {
			return false
		}
	}
	done[child] = true
	return true
}

// Only defer terminal summary fields. An upper roll-up can run a formula,
// query or fresh engine, so its inputs must already be in storage.
func (e *Engine) canStageSummaries(child string) bool {
	def := e.Org.Objects[child].Definition
	if e.ChangeObserver != nil || hasObjectAutomation(def) || len(def.ValidationRules) != 0 || len(def.DuplicateRules) != 0 {
		return false
	}
	for _, field := range def.Fields {
		if field.FilteredLookupInfo.Active || field.Formula != "" {
			return false
		}
	}
	for _, rel := range e.summaryRelationsForChild(child) {
		if rel.field.Type != storage.FieldSummary || len(e.summaryRelationsForChild(rel.parentObject)) != 0 {
			return false
		}
	}
	return true
}

func (e *Engine) endSummaryBatch(outer *summaryBatch) {
	e.flushSummaryBatch()
	e.summaryBatch = outer
}

// Flush before a nested save or rollback point and on return to the host.
func (e *Engine) flushSummaryBatch() {
	b := e.summaryBatch
	if b == nil {
		return
	}
	for _, key := range b.order {
		storage.EnsureMutableObjectRecords(e.Org, key.object)
		table := e.Org.Objects[key.object]
		if row, ok := table.Records[key.id]; ok {
			row = b.overlay(key, row)
			e.storeSummaryParent(&table, key.id, &row)
			// The queued trigger image must include the derived fields too.
			name := summaryUpdateKey(key.object, row.ID)
			if update, ok := e.summaryUpdates[name]; ok {
				update.After = row.Clone()
				e.summaryUpdates[name] = update
			}
			e.Org.Objects[key.object] = table
		}
	}
	b.order = nil
	clear(b.pending)
	clear(b.fields)
}

// Start from the latest row, including any lookup clears since the last child.
func (b *summaryBatch) overlay(key summaryRowKey, stored storage.Record) storage.Record {
	if stored.Fields == nil {
		stored.Fields = make(map[string]storage.Value)
	} else {
		stored.Fields = maps.Clone(stored.Fields)
	}
	maps.Copy(stored.Fields, b.pending[key])
	return stored
}

func (b *summaryBatch) stage(key summaryRowKey, name string, value storage.Value) {
	if b.pending[key] == nil {
		b.pending[key] = make(map[string]storage.Value)
		b.order = append(b.order, key)
	}
	b.pending[key][name] = value
}

func (e *Engine) changedSummaryValues(relation summaryRelation, ids map[storage.ID]bool, changes []summaryRowChange) (map[storage.ID]storage.Value, bool) {
	b := e.summaryBatch
	if b == nil || len(changes) == 0 {
		return e.evaluateSummaryFieldBatch(relation, ids)
	}
	key := summaryFieldKey{relation.parentObject, relation.parentField}
	calc := b.fields[key]
	if len(ids) == 0 {
		// A blank lookup still accounts for this write to the child table.
		if calc != nil {
			calc.advance(e.Org.Objects[calc.child], changes)
		}
		return nil, false
	}
	if calc == nil {
		var ok bool
		calc, ok = e.summaryCalculation(relation)
		if !ok {
			return nil, false
		}
		b.fields[key] = calc
		if calc.rowLocal() {
			calc.totals = make(map[storage.ID]*summaryAccumulator)
		}
	}
	return calc.evaluate(e, ids, changes)
}

// A formula may read another row whose value changed during the statement.
func (c *summaryCalculation) rowLocal() bool {
	if strings.TrimSpace(c.amount.field.Formula) != "" {
		return false
	}
	for _, filter := range c.filters {
		if filter.amount != nil && strings.TrimSpace(filter.amount.field.Formula) != "" {
			return false
		}
	}
	return true
}

func (c *summaryCalculation) advance(child storage.ObjectState, changes []summaryRowChange) {
	token, _ := child.RecordsToken()
	writes := 0
	for _, change := range changes {
		writes += change.writes
	}
	if !token.FollowsWrites(c.token, writes) {
		clear(c.totals)
		c.index = nil
	}
	c.token = token
}

func (c *summaryCalculation) belongs(e *Engine, row *storage.Record, id storage.ID) bool {
	if row == nil {
		return false
	}
	parent := idFromStorageValue(row.Fields[c.fk])
	if parent == id {
		return true
	}
	if !storage.IDsEqual(parent, id) {
		return false
	}
	if c.parent == "" {
		return true
	}
	stored, _, ok := storage.LookupRecordByID(e.Org.Objects[c.parent].Records, parent)
	return ok && stored == id
}

// A delete carries the old fields on a tombstone. An undelete contributes
// only the restored row. An update saves derived fields after validation.
func (c *summaryCalculation) change(e *Engine, child storage.ObjectState, id storage.ID, acc *summaryAccumulator, change summaryRowChange) bool {
	var old, now storage.Value
	var was, is bool
	if !change.undeleted && c.belongs(e, change.before, id) && (change.after == nil || !change.before.System.IsDeleted) {
		old, was = c.contribution(*change.before)
	}
	if change.after != nil {
		_, row, found := storage.LookupRecordByID(child.Records, change.after.ID)
		if !found {
			return false
		}
		if !row.System.IsDeleted && c.belongs(e, &row, id) {
			now, is = c.contribution(row)
		}
	}
	if was && is && (c.operation == "count" || storageValuesEqual(storage.Field{CaseSensitive: true}, old, now)) {
		return true
	}
	if was {
		switch c.operation {
		case "count":
			acc.count--
		case "sum", "":
			acc.subtract(old)
		case "min", "max":
			if acc.winners > 0 && storageValuesEqual(storage.Field{CaseSensitive: true}, old, acc.winner) {
				acc.winners--
				if acc.winners == 0 {
					return false
				}
			}
		}
	}
	if is {
		acc.add(c.operation, now)
	}
	return true
}

func (a *summaryAccumulator) subtract(value storage.Value) {
	if a.sum == nil && a.addFixed(value, true) {
		a.count--
		return
	}
	number, ok := summaryNumericRat(value)
	if !ok {
		return
	}
	if a.sum == nil {
		a.sum = big.NewRat(a.units, max(a.divisor, 1))
	}
	a.sum.Sub(a.sum, number)
	a.count--
}
